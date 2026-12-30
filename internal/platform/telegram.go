package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"

	"github.com/VOD-Studio/mofubot/protocol"

	"github.com/VOD-Studio/mofubot/internal/outbound"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

// telegram 用 Bot API 的长轮询收消息，不需要公网地址。
type telegram struct {
	base, token string
	paused      atomic.Bool
	notify      func(context.Context, Alert)

	// poke 提醒 tend 马上看一遍。
	poke chan struct{}

	mu sync.Mutex
	me tgUser
	// bot 是后台看到的资料，show 把它交给后台，连上之前为空。
	bot  Bot
	show func(Bot)
	// state 在 run 与 tend 之间共用。
	state tgState
	// managers 是各个群的管理员，见 manages。
	managers map[string]tgManagers
}

func newTelegram(config map[string]string) *telegram {
	base := strings.TrimRight(config["base_url"], "/")
	if base == "" {
		base = "https://api.telegram.org"
	}
	return &telegram{base: base, token: config["token"], poke: make(chan struct{}, 1)}
}

func (t *telegram) abilities() abilities {
	return abilities{Pictures: true, Voice: true, Files: true, Groups: true, Buttons: true}
}
func (t *telegram) reachable(string) bool { return true }

func (t *telegram) open(payload string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.me.Username == "" {
		return ""
	}
	return "https://t.me/" + t.me.Username + "?start=" + url.QueryEscape(payload)
}

type tgUser struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
	// ReadsAll 为假表示开着隐私模式，群里只能收到 @ 它和回复它的消息。
	ReadsAll bool `json:"can_read_all_group_messages"`
	// Manages 表示可以代建别的机器人。
	Manages bool `json:"can_manage_bots"`
}

func (u tgUser) name() string { return strings.TrimSpace(u.FirstName + " " + u.LastName) }

type tgEntity struct {
	Type   string  `json:"type"`
	Offset int     `json:"offset"`
	Length int     `json:"length"`
	User   *tgUser `json:"user,omitempty"`
	URL    string  `json:"url,omitempty"`
}

type tgFile struct {
	ID     string `json:"file_id"`
	Size   int64  `json:"file_size"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type tgMessage struct {
	ID       int64   `json:"message_id"`
	Thread   int64   `json:"message_thread_id"`
	InTopic  bool    `json:"is_topic_message"`
	From     *tgUser `json:"from"`
	Sender   *tgChat `json:"sender_chat"`
	Chat     tgChat  `json:"chat"`
	Date     int64   `json:"date"`
	Text     string  `json:"text"`
	Caption  string  `json:"caption"`
	Entities []tgEntity
	Reply    *tgMessage `json:"reply_to_message"`
	// Forward 说明转发自谁，按来源只有其中一项。
	Forward *struct {
		User   *tgUser `json:"sender_user"`
		Hidden string  `json:"sender_user_name"`
		Sender *tgChat `json:"sender_chat"`
		Chat   *tgChat `json:"chat"`
	} `json:"forward_origin"`
	Photo     []tgFile   `json:"photo"`
	Voice     *tgMedia   `json:"voice"`
	Document  *tgMedia   `json:"document"`
	Video     *tgMedia   `json:"video"`
	VideoNote *tgMedia   `json:"video_note"`
	Animation *tgMedia   `json:"animation"`
	Audio     *tgMedia   `json:"audio"`
	Sticker   *tgSticker `json:"sticker"`
	Contact   *struct {
		First string `json:"first_name"`
		Last  string `json:"last_name"`
		Phone string `json:"phone_number"`
	} `json:"contact"`
	Poll *struct {
		Question string `json:"question"`
		Options  []struct {
			Text string `json:"text"`
		} `json:"options"`
	} `json:"poll"`
	Story *struct {
		Chat tgChat `json:"chat"`
	} `json:"story"`
	// Album 相同的几条是一起发的，Via 是借哪个机器人发的。
	Album string  `json:"media_group_id"`
	Via   *tgUser `json:"via_bot"`
	// AutoForward 表示是群绑定的频道自动转来的。
	AutoForward bool `json:"is_automatic_forward"`
	// Quoted 是引用的那一段，External 不为空表示引用的是别的聊天里的话。
	Quoted *struct {
		Text string `json:"text"`
	} `json:"quote"`
	External *struct{} `json:"external_reply"`
	// Markup 是借别的机器人发出的消息带着的按钮。
	Markup *struct {
		Rows [][]struct {
			URL string `json:"url"`
		} `json:"inline_keyboard"`
	} `json:"reply_markup"`
	// Joined 不为空时，这条消息说的是他们加入了群。
	Joined       []tgUser      `json:"new_chat_members"`
	TopicCreated *tgTopicEvent `json:"forum_topic_created"`
	TopicEdited  *tgTopicEvent `json:"forum_topic_edited"`
	inaccessible bool
}

type tgChat struct {
	ID       int64  `json:"id"`
	Type     string `json:"type"`
	Title    string `json:"title"`
	Username string `json:"username"`
	Forum    bool   `json:"is_forum"`
}

// UnmarshalJSON 把图片说明的格式标记并入 Entities，两者不会同时出现。
func (m *tgMessage) UnmarshalJSON(raw []byte) error {
	type plain tgMessage
	var v struct {
		plain
		Date            *int64     `json:"date"`
		Entities        []tgEntity `json:"entities"`
		CaptionEntities []tgEntity `json:"caption_entities"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	*m = tgMessage(v.plain)
	if v.Date != nil {
		m.Date, m.inaccessible = *v.Date, *v.Date == 0
	}
	m.Entities = append(v.Entities, v.CaptionEntities...)
	return nil
}

type tgUpdate struct {
	ID      int64      `json:"update_id"`
	Message *tgMessage `json:"message"`
	Edited  *tgMessage `json:"edited_message"`
	// Managed 是它代建的机器人建好或换了令牌。
	Managed *struct {
		Bot tgUser `json:"bot"`
	} `json:"managed_bot"`
	// Press 是有人点了消息下面的按钮。
	Press *struct {
		ID      string     `json:"id"`
		From    tgUser     `json:"from"`
		Data    string     `json:"data"`
		Message *tgMessage `json:"message"`
	} `json:"callback_query"`
	// Moved 是群成员有变化，机器人是群管理员时才有。
	Moved    *tgMove `json:"chat_member"`
	BotMoved *tgMove `json:"my_chat_member"`
}

// tgState 是保存下来的位置，Next 是下一条没有处理的更新。
type tgState struct {
	Next   int64                   `json:"next"`
	Topics map[string]tgTopicTitle `json:"topics,omitempty"`
	// Avatar 是换到 Telegram 上的头像的摘要，没有换过时为空。
	Avatar string `json:"avatar,omitempty"`
}

type tgResponse struct {
	OK          bool            `json:"ok"`
	Code        int             `json:"error_code"`
	Result      json.RawMessage `json:"result"`
	Description string          `json:"description"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

// call 调用一个方法，被限流时等待后重试一次。
func (t *telegram) call(ctx context.Context, method string, in, out any) error {
	return t.callAPI(ctx, method, in, out, false)
}

// 解禁和移出群可能是同一个 API，不能只看方法名放行。
func (t *telegram) callAPI(ctx context.Context, method string, in, out any, release bool) error {
	return t.retry(ctx, method, release, func() (*http.Request, error) {
		raw, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.base+"/bot"+t.token+"/"+method, bytes.NewReader(raw))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, err
	}, out)
}

// member 实现 roster。私聊的编号就是对方的编号。
func (t *telegram) member(ctx context.Context, room, person string) (in, manage bool, err error) {
	chat, _, _ := strings.Cut(room, "/")
	if chat == person {
		return true, true, nil
	}
	var out tgMember
	if err := t.call(ctx, "getChatMember", map[string]string{"chat_id": chat, "user_id": person}, &out); err != nil {
		return false, false, err
	}
	return out.in(), out.manages(), nil
}

// upload 调用一个带附件的方法。
func (t *telegram) upload(ctx context.Context, method, field, name string, data []byte, values map[string]string) (id string, err error) {
	var sent tgMessage
	err = t.post(ctx, method, field, name, data, values, &sent)
	return strconv.FormatInt(sent.ID, 10), err
}

func (t *telegram) post(ctx context.Context, method, field, name string, data []byte, values map[string]string, out any) error {
	return t.retry(ctx, method, false, func() (*http.Request, error) {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		for k, v := range values {
			if err := form.WriteField(k, v); err != nil {
				return nil, err
			}
		}
		part, err := form.CreatePart(textproto.MIMEHeader{
			"Content-Disposition": {multipart.FileContentDisposition(field, name)},
			"Content-Type":        {telegramPartType(name, data)},
		})
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(data); err != nil {
			return nil, err
		}
		if err := form.Close(); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.base+"/bot"+t.token+"/"+method, &body)
		if err == nil {
			req.Header.Set("Content-Type", form.FormDataContentType())
		}
		return req, err
	}, out)
}

func (t *telegram) retry(ctx context.Context, method string, release bool, build func() (*http.Request, error), out any) error {
	for attempt := 0; ; attempt++ {
		if !release && t.blocked(method) {
			return errPaused
		}
		req, err := build()
		if err != nil {
			t.alert(ctx, method, 0, "Invalid endpoint")
			return errors.New("接口地址无效")
		}
		resp, err := outbound.Do(client, req)
		if err != nil {
			t.alert(ctx, method, 0, "Connection failed")
			return err
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		_ = resp.Body.Close()
		if err != nil {
			t.alert(ctx, method, 0, "Incomplete response")
			return err
		}
		code := resp.StatusCode
		var v tgResponse
		if json.Unmarshal(raw, &v) != nil || (!v.OK && v.Description == "" && v.Code == 0) ||
			(v.OK && (code/100 != 2 || json.Unmarshal(v.Result, out) != nil)) {
			t.alert(ctx, method, code, "Invalid Bot API response")
			return fmt.Errorf("无法识别 Telegram 接口响应（状态 %d）", code)
		}
		if v.OK {
			return nil
		}
		if v.Code != 0 {
			code = v.Code
		}
		reason := tgReason(code, v.Description)
		if reason != "message is not modified" && reason != "message to delete not found" {
			t.alert(ctx, method, code, reason)
		}
		switch {
		case code == http.StatusUnauthorized:
			return permanent("Telegram 不认识这个令牌，请重新从 @BotFather 复制")
		case code == http.StatusNotFound:
			return permanent("Telegram 接口不存在，请检查接口地址和令牌")
		case code == http.StatusTooManyRequests && attempt == 0 && v.Parameters.RetryAfter <= 30:
			if !wait(ctx, time.Duration(v.Parameters.RetryAfter)*time.Second) {
				return ctx.Err()
			}
		default:
			return tgRefusal{reason}
		}
	}
}

func (t *telegram) run(ctx context.Context, h host) error {
	var me tgUser
	if err := t.call(ctx, "getMe", struct{}{}, &me); err != nil {
		return err
	}
	t.mu.Lock()
	t.me = me
	t.mu.Unlock()
	// 设置过 webhook 的机器人不能长轮询。
	var done bool
	if err := t.call(ctx, "deleteWebhook", struct{}{}, &done); err != nil {
		return err
	}
	if len(h.state) > 0 {
		_ = json.Unmarshal(h.state, &t.state)
	} else {
		// 第一次接入时不处理之前积压的消息。
		var old []tgUpdate
		if err := t.call(ctx, "getUpdates", map[string]any{"offset": -1, "timeout": 0}, &old); err != nil {
			return err
		}
		next := int64(0)
		if len(old) > 0 {
			next = old[len(old)-1].ID + 1
		}
		t.save(h, func(v *tgState) { v.Next = next })
	}
	// 先划清积压消息的边界，不能跳过显示在线后才收到的第一条消息。
	h.ready("@"+me.Username, "")
	tending, stop := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { t.tend(tending, h) })
	defer wg.Wait()
	defer stop()
	for ctx.Err() == nil {
		var updates []tgUpdate
		if err := t.call(ctx, "getUpdates", map[string]any{"offset": t.next(), "timeout": 50, "allowed_updates": []string{"message", "edited_message", "managed_bot", "callback_query", "chat_member", "my_chat_member"}}, &updates); err != nil {
			return err
		}
		for _, u := range updates {
			switch {
			case u.BotMoved != nil:
				t.membership(ctx, u.BotMoved)
			case t.paused.Load() && u.Press != nil:
				var answered bool
				_ = t.call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": u.Press.ID, "text": "机器人已紧急暂停", "show_alert": true}, &answered)
			case !t.paused.Load() || u.Moved != nil || u.Managed != nil:
				if err := t.take(ctx, h, u); err != nil {
					return err
				}
			}
			t.save(h, func(v *tgState) { v.Next = u.ID + 1 })
		}
	}
	return ctx.Err()
}

// save 修改并保存位置和头像的摘要。
func (t *telegram) save(h host, change func(*tgState)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	change(&t.state)
	h.save(t.state)
}

func (t *telegram) next() int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state.Next
}

func (t *telegram) take(ctx context.Context, h host, u tgUpdate) error {
	if u.Managed != nil {
		h.managed(u.Managed.Bot.ID, u.Managed.Bot.Username)
		return nil
	}
	if u.Moved != nil {
		t.moved(ctx, h, u.Moved)
		return nil
	}
	if p := u.Press; p != nil {
		if strings.HasPrefix(p.Data, tapMark) && p.Message != nil && !p.Message.inaccessible {
			go t.tapped(ctx, h, p.ID, p.From, p.Message.Chat, p.Message.ID, p.Message.topicThread(), p.Data)
			return nil
		}
		var done bool
		// 先让按钮停止转圈，再去掉按钮，免得重复点。都不影响结果。
		_ = t.call(ctx, "answerCallbackQuery", map[string]string{"callback_query_id": p.ID}, &done)
		if p.Message == nil || p.Message.inaccessible || p.Message.Chat.Type != "private" {
			return nil
		}
		var edited json.RawMessage
		if err := t.call(ctx, "editMessageReplyMarkup", map[string]any{"chat_id": p.Message.Chat.ID, "message_id": p.Message.ID}, &edited); err != nil {
			slog.Warn("没有去掉 Telegram 消息下面的按钮", "error", err)
		}
		return h.press(ctx, strconv.FormatInt(p.Message.Chat.ID, 10), strconv.FormatInt(p.From.ID, 10), p.From.Username, p.Data)
	}
	m := u.Message
	if m == nil {
		m = u.Edited
	}
	if m == nil || (m.Chat.Type != "private" && m.Chat.Type != "group" && m.Chat.Type != "supergroup") {
		return nil
	}
	if u.Edited == nil && len(m.Joined) > 0 {
		t.announced(ctx, h, m)
		return nil
	}
	if m.TopicCreated != nil || m.TopicEdited != nil {
		return t.topicEvent(ctx, h, m)
	}
	if root := m.topicRoot(m.topicThread()); root != nil {
		if err := t.rememberTopic(ctx, h, m.Chat, root.ID, root.ID, root.TopicCreated.Name); err != nil {
			return err
		}
	}
	in, ok := t.incoming(ctx, m, u.Edited == nil)
	if !ok {
		return nil
	}
	return h.receive(ctx, in, t.full(m, m.speaker(), u.Edited != nil))
}

// incoming 转换一条消息，没有可以理解的内容时 ok 为假。修改过的消息不再下载附件。
func (t *telegram) incoming(ctx context.Context, m *tgMessage, fresh bool) (in protocol.ChatIncoming, ok bool) {
	t.mu.Lock()
	me := t.me
	t.mu.Unlock()
	thread := m.topicThread()
	in.Room = protocol.ChatRoom{ID: place(m.Chat, thread), Name: t.topicName(m, thread), Direct: m.Chat.Type == "private"}
	in.Message = protocol.ChatMessage{ID: strconv.FormatInt(m.ID, 10), Text: m.Text + m.Caption, SentAt: time.Unix(m.Date, 0)}
	switch {
	case m.Sender != nil && m.Sender.ID != 0:
		// 以频道或群的身份匿名发言，此时 from 是一个占位账号。
		in.Message.Sender = protocol.ChatSender{ID: strconv.FormatInt(m.Sender.ID, 10), Name: m.Sender.Title}
	case m.From != nil:
		in.Message.Sender = protocol.ChatSender{ID: strconv.FormatInt(m.From.ID, 10), Name: m.From.name(), Automated: m.From.IsBot}
	default:
		return in, false
	}
	if in.Room.Direct {
		in.Room.Name = in.Message.Sender.Name
	}
	if m.hasReply() {
		in.Message.ReplyTo = strconv.FormatInt(m.Reply.ID, 10)
		person := m.Reply.speaker()
		in.Message.Mentioned = me.ID != 0 && person.ID == strconv.FormatInt(me.ID, 10)
		text := m.Reply.Text + m.Reply.Caption
		if m.Quoted != nil {
			text = m.Quoted.Text
		} else if text == "" {
			text = mark(m.Reply.attachments(), true)
		}
		if person.ID != "" {
			in.Message.Quote = &protocol.ChatQuote{Name: person.Name, Text: text, Self: in.Message.Mentioned}
		}
	}
	units := utf16.Encode([]rune(in.Message.Text))
	for _, e := range m.Entities {
		if e.Offset < 0 || e.Length < 0 || e.Offset+e.Length > len(units) {
			continue
		}
		text := string(utf16.Decode(units[e.Offset : e.Offset+e.Length]))
		switch e.Type {
		case "mention":
			in.Message.Mentioned = in.Message.Mentioned || strings.EqualFold(text, "@"+me.Username)
		case "text_mention":
			in.Message.Mentioned = in.Message.Mentioned || (e.User != nil && e.User.ID == me.ID)
		case "bot_command":
			// 群里从菜单点命令，发出来的是 /draw@机器人，去掉后半截才认得出。
			if name, to, named := strings.Cut(text, "@"); named && strings.EqualFold(to, me.Username) {
				in.Message.Mentioned = true
				in.Message.Text = strings.Replace(in.Message.Text, text, name, 1)
			}
		}
	}
	if fresh {
		t.attach(ctx, m, &in.Message)
	}
	in.Message.Text += mark(m.attachments(), !fresh)
	if m.Forward != nil {
		name, _, _ := m.origin()
		// 转发的话不是这个人说的，里面 @ 了谁也不算。
		in.Message.Forward = []protocol.ForwardedMessage{{Name: name, Text: in.Message.Text, Images: in.Message.Images, Files: in.Message.Files}}
		in.Message.Text, in.Message.Images, in.Message.Files, in.Message.Mentioned = "", nil, nil, false
	}
	return in, len(in.Message.Forward) > 0 || strings.TrimSpace(in.Message.Text) != "" || len(in.Message.Images) > 0 || len(in.Message.Files) > 0 || in.Message.Voice != ""
}

func (t *telegram) file(ctx context.Context, f tgFile) ([]byte, error) {
	if f.Size > maxMedia {
		return nil, ErrTooLarge
	}
	var info struct {
		Path string `json:"file_path"`
		Size int64  `json:"file_size"`
	}
	if err := t.call(ctx, "getFile", map[string]string{"file_id": f.ID}, &info); err != nil {
		return nil, err
	}
	if info.Size > maxMedia {
		return nil, ErrTooLarge
	}
	if info.Path == "" {
		return nil, ErrUnsupported
	}
	return download(ctx, t.base+"/file/bot"+t.token+"/"+info.Path)
}

func (t *telegram) send(ctx context.Context, out outgoing) (string, error) {
	chat, thread, _ := strings.Cut(out.RoomID, "/")
	values := map[string]string{"chat_id": chat}
	if thread != "" && thread != "1" {
		values["message_thread_id"] = thread
	}
	if out.Typing {
		var done bool
		return "", t.call(ctx, "sendChatAction", merge(values, "action", "typing"), &done)
	}
	text, entities := out.entities()
	if out.File != nil || out.Voice != "" || out.Sticker != "" || out.Image != "" {
		return t.sendMedia(ctx, out, text, entities, values)
	}
	return t.sendText(ctx, text, entities, values, out.ReplyTo, out.buttons, out.noPreview)
}

func merge(m map[string]string, key, value string) map[string]string {
	out := map[string]string{key: value}
	for k, v := range m {
		out[k] = v
	}
	return out
}

// entities 把 @ 写成名字并标出位置，没有用户名的人也能收到提醒。位置按 UTF-16 计算。
func (o outgoing) entities() (string, []tgEntity) {
	var b strings.Builder
	list := []tgEntity{}
	lines := o.lines()
	offset := 0
	for i := 0; i < len(lines); {
		if i > 0 {
			b.WriteByte('\n')
			offset++
		}
		quote := lines[i].quote
		blockIdx := -1
		blockStart := offset
		if quote != "" {
			blockIdx = len(list)
			list = append(list, tgEntity{Type: quote, Offset: blockStart})
		}
		end := i + 1
		if quote != "" {
			for end < len(lines) && lines[end].quote == quote {
				end++
			}
		}
		for j := i; j < end; j++ {
			if j > i {
				b.WriteByte('\n')
				offset++
			}
			for _, p := range o.pieces(lines[j].text) {
				n := units(p.text)
				e := tgEntity{Type: p.kind, Offset: offset, Length: n}
				switch p.kind {
				case "text_mention":
					if id, err := strconv.ParseInt(p.value, 10, 64); err == nil && id > 0 {
						e.User = &tgUser{ID: id, FirstName: strings.TrimPrefix(p.text, "@")}
						list = append(list, e)
					}
				case "text_link":
					e.URL = p.value
					list = append(list, e)
				case "bold", "code":
					if n > 0 {
						list = append(list, e)
					}
				}
				b.WriteString(p.text)
				offset += n
			}
		}
		if blockIdx >= 0 {
			if offset > blockStart {
				list[blockIdx].Length = offset - blockStart
			} else {
				list = append(list[:blockIdx], list[blockIdx+1:]...)
			}
		}
		i = end
	}
	return b.String(), list
}

func units(s string) int { return len(utf16.Encode([]rune(s))) }

// cut 取出标记的那一段文字，位置不对时为空。
func cut(text string, e tgEntity) string {
	list := utf16.Encode([]rune(text))
	if e.Offset < 0 || e.Length < 0 || e.Offset+e.Length > len(list) {
		return ""
	}
	return string(utf16.Decode(list[e.Offset : e.Offset+e.Length]))
}

// speaker 是发言的人。以频道或群的身份匿名发言时，from 是一个占位账号。
func (m *tgMessage) speaker() plugin.ChatPerson {
	if m.Sender != nil && m.Sender.ID != 0 {
		return plugin.ChatPerson{ID: strconv.FormatInt(m.Sender.ID, 10), Name: m.Sender.Title, Username: m.Sender.Username, Manage: m.Sender.ID == m.Chat.ID || m.AutoForward}
	}
	if m.From == nil {
		return plugin.ChatPerson{}
	}
	return m.From.person()
}
