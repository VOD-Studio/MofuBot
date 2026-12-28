package chat

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/protocol"
)

// quotedWord 是模型用来指代对方引用的那条消息的写法，它可能早于看得到的聊天记录。
const quotedWord = "quote"

// maxParameters 是一条消息附带的功能里参数说明的总长度，它们会整份交给模型。
const maxParameters = 64 << 10

// keepOffers 与排队等回应的人数相当，更早的消息不会再回应。
const keepOffers = 8

// offer 是网站随一条消息提供的站点、功能和限制。
type offer struct {
	messageID string
	sender    string
	peer      string
	functions []protocol.Function
	notes     string
}

func (l *live) offered(messageID, sender string) offer {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, o := range l.offers {
		if o.messageID == messageID && o.sender == sender {
			return o
		}
	}
	return offer{}
}

func limitFunctionNotes(text string) string {
	text = strings.TrimSpace(text)
	left := 2000
	for i := range text {
		if left == 0 {
			return text[:i] + "…"
		}
		left--
	}
	return text
}

func checkFunctions(functions []protocol.Function) error {
	if len(functions) > protocol.MaxChatFunctions {
		return fmt.Errorf("%w: 一条消息最多附带 %d 项功能", ErrInvalid, protocol.MaxChatFunctions)
	}
	names, size := map[string]bool{}, 0
	for _, f := range functions {
		if err := f.ValidateChat(); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		if names[f.Name] {
			return fmt.Errorf("%w: 功能 %s 重复", ErrInvalid, f.Name)
		}
		names[f.Name] = true
		size += len(f.Description) + len(f.Parameters)
	}
	if size > maxParameters {
		return fmt.Errorf("%w: 附带的功能说明太长", ErrInvalid)
	}
	return nil
}

type property struct {
	Type   string    `json:"type"`
	Format string    `json:"format"`
	Items  *property `json:"items"`
}

func (p property) isMessage() bool {
	return p.Type == "string" && p.Format == protocol.FormatChatMessage
}

// messageParameters 返回表示聊天消息的参数，多条消息的值为 true。
func messageParameters(f protocol.Function) map[string]bool {
	var schema struct {
		Properties map[string]property `json:"properties"`
	}
	if json.Unmarshal(f.Parameters, &schema) != nil {
		return nil
	}
	out := map[string]bool{}
	for name, p := range schema.Properties {
		switch {
		case p.isMessage():
			out[name] = false
		case p.Type == "array" && p.Items != nil && p.Items.isMessage():
			out[name] = true
		}
	}
	return out
}

// numbered 告诉模型表示消息的参数该怎么填，其余的说明不变。
func numbered(functions []protocol.Function) []protocol.Function {
	out := make([]protocol.Function, len(functions))
	for i, f := range functions {
		out[i] = f
		names := messageParameters(f)
		if len(names) == 0 {
			continue
		}
		var schema map[string]any
		if json.Unmarshal(f.Parameters, &schema) != nil {
			continue
		}
		properties, _ := schema["properties"].(map[string]any)
		for name, many := range names {
			p, _ := properties[name].(map[string]any)
			if many {
				p, _ = p["items"].(map[string]any)
			}
			delete(p, "format")
			about, _ := p["description"].(string)
			p["description"] = strings.TrimSpace(about + " 填聊天记录里的序号，对方引用的那条填 " + quotedWord)
		}
		if raw, err := json.Marshal(schema); err == nil {
			out[i].Parameters = raw
		}
	}
	return out
}

// resolver 把参数里的消息序号换成消息 ID。functions 是网站给的原样，target 是正在回应的消息的序号。
func resolver(functions []protocol.Function, messages []Message, target int) func(protocol.Function, json.RawMessage) (json.RawMessage, error) {
	resolve := func(raw json.RawMessage) (string, error) {
		text := strings.Trim(string(raw), "\" []")
		if text == quotedWord {
			if id := messages[target-1].ReplyTo; id != "" {
				return id, nil
			}
			return "", &assistant.ToolError{Status: "error", Message: "对方没有引用消息，请填聊天记录里的序号"}
		}
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 || n > len(messages) {
			return "", &assistant.ToolError{Status: "error", Message: "消息要填聊天记录里的序号，没有第 " + clip(text, 20) + " 条"}
		}
		return messages[n-1].ID, nil
	}
	parameters := map[string]map[string]bool{}
	for _, f := range functions {
		parameters[f.Name] = messageParameters(f)
	}
	return func(f protocol.Function, args json.RawMessage) (json.RawMessage, error) {
		names := parameters[f.Name]
		if len(names) == 0 {
			return args, nil
		}
		var in map[string]json.RawMessage
		if json.Unmarshal(args, &in) != nil {
			return nil, &assistant.ToolError{Status: "error", Message: "参数不正确"}
		}
		for name, many := range names {
			raw, ok := in[name]
			if !ok || string(raw) == "null" {
				continue
			}
			var value any
			if many {
				var list []json.RawMessage
				if json.Unmarshal(raw, &list) != nil {
					list = []json.RawMessage{raw}
				}
				ids := make([]string, len(list))
				for i, item := range list {
					id, err := resolve(item)
					if err != nil {
						return nil, err
					}
					ids[i] = id
				}
				value = ids
			} else {
				id, err := resolve(raw)
				if err != nil {
					return nil, err
				}
				value = id
			}
			raw, err := json.Marshal(value)
			if err != nil {
				return nil, err
			}
			in[name] = raw
		}
		return json.Marshal(in)
	}
}

func (o offer) forAsker(chat settings.Chat, admin bool) ([]protocol.Function, string) {
	adminsOnly, override := chat.PeerAdminsOnly[o.peer]
	override = override && o.peer != ""
	if !override {
		adminsOnly = chat.AdminsOnly
	}
	var b strings.Builder
	if adminsOnly && !admin {
		o.functions = nil
		if override {
			b.WriteString("\n当前对端的指挥设置只允许机器人接入网站的管理员调用聊天室专用功能；当前发话人不是该网站管理员。")
		} else {
			b.WriteString("\n默认指挥设置只允许机器人接入网站的管理员调用聊天室专用功能；当前发话人不是该网站管理员。")
		}
	} else if len(o.functions) == 0 {
		b.WriteString("\n当前发话没有可用的聊天室专用功能。")
	} else {
		b.WriteString("\n网站随当前发话提供的聊天室专用功能：")
		for _, f := range o.functions {
			b.WriteString("「")
			b.WriteString(f.Title)
			b.WriteString("」")
		}
		b.WriteString("。")
	}
	if o.notes != "" {
		b.WriteString("\n网站提供的功能限制：")
		b.WriteString(strconv.Quote(o.notes))
	}
	return o.functions, b.String()
}
