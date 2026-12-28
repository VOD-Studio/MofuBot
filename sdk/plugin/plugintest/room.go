package plugintest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

// Room 是假的群，把 Room.Host 填进 Options.Host，插件就能在里面查消息、发言和管群。
//
// 字段要在运行插件之前填好，结果用方法读取。
type Room struct {
	plugin.RoomRef
	Name string
	// Managers 是群主和管理员，处罚他们会被拒绝。
	Managers []plugin.ChatPerson
	// Files 是附件的内容，键是 Attachment.Ref。
	Files map[string][]byte
	// Fail 返回不为空的错误时，这个请求就失败，用来模仿平台拒绝。
	Fail func(method string) error
	// Next 处理其他的请求，例如 host/generate。
	Next func(ctx context.Context, method string, params json.RawMessage) (any, error)

	mu       sync.Mutex
	messages []plugin.ChatMessage
	posts    []Post
	actions  []plugin.ChatModerateParams
	dir      string
	next     int
}

// Post 是插件发出的一条消息，改过的是最新的样子。
type Post struct {
	plugin.ChatSendParams
	MessageID string
	Deleted   bool
}

// NewRoom 创建一个空的群。
func NewRoom(t testing.TB) *Room {
	return &Room{RoomRef: plugin.RoomRef{SiteID: "site", RoomID: "platform:pf_test:-1001"}, Name: "测试群", dir: t.TempDir(), next: 1000}
}

// Refused 是平台拒绝时插件收到的错误，能用 plugin.ErrRefused 认出来。
func Refused(message string) error { return &rpc.Error{Code: plugin.CodeRefused, Message: message} }

// Put 放进一条聊过的话，并补上聊天室。
func (r *Room) Put(m plugin.ChatMessage) plugin.ChatMessage {
	r.mu.Lock()
	defer r.mu.Unlock()
	m.Room, m.GroupID, m.RoomName = r.RoomRef, r.RoomID, r.Name
	if i := slices.IndexFunc(r.messages, func(v plugin.ChatMessage) bool { return v.ID == m.ID }); i >= 0 {
		r.messages[i] = m
	} else {
		r.messages = append(r.messages, m)
	}
	return m
}

// Posts 是插件发出的消息，Actions 是它管群的动作，都按先后排列。
func (r *Room) Posts() []Post {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.posts)
}

// Actions 见 Posts。
func (r *Room) Actions() []plugin.ChatModerateParams {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.actions)
}

// Host 处理插件的请求。
func (r *Room) Host(ctx context.Context, method string, raw json.RawMessage) (any, error) {
	if r.Fail != nil {
		if err := r.Fail(method); err != nil {
			return nil, err
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch method {
	case plugin.MethodHostChatRooms:
		return []plugin.ChatRoom{{RoomRef: r.RoomRef, GroupID: r.RoomID, Name: r.Name, Platform: "Telegram", Online: true, Buttons: true, Moderation: true, Rights: &plugin.ChatRights{Delete: true, Restrict: true}}}, nil
	case plugin.MethodHostChatPeople:
		var in plugin.ChatPeopleParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, err
		}
		if in.ID == "" {
			return append([]plugin.ChatPerson{}, r.Managers...), nil
		}
		if i := slices.IndexFunc(r.Managers, func(p plugin.ChatPerson) bool { return p.ID == in.ID }); i >= 0 {
			return r.Managers[i : i+1], nil
		}
		return []plugin.ChatPerson{{ID: in.ID}}, nil
	case plugin.MethodHostChatMessages:
		var in plugin.ChatMessagesParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, err
		}
		return r.find(in), nil
	case plugin.MethodHostChatMedia:
		var in plugin.ChatMediaParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, err
		}
		data, ok := r.Files[in.Ref]
		if !ok {
			return nil, Refused("没有这个附件")
		}
		r.next++
		out := plugin.Upload{ID: "file_" + strconv.Itoa(r.next), Name: in.Name, Size: int64(len(data))}
		out.Path = filepath.Join(r.dir, out.ID)
		return out, os.WriteFile(out.Path, data, 0o600)
	case plugin.MethodHostChatSend:
		var in plugin.ChatSendParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, err
		}
		if err := checkButtons(in.Buttons); err != nil {
			return nil, err
		}
		r.next++
		out := plugin.ChatSent{Room: in.Room, MessageID: strconv.Itoa(r.next)}
		if in.Person != "" {
			out.Room.RoomID = "platform:pf_test:" + in.Person
		}
		r.posts = append(r.posts, Post{ChatSendParams: in, MessageID: out.MessageID})
		return out, nil
	case plugin.MethodHostChatEdit:
		var in plugin.ChatEditParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, err
		}
		i := slices.IndexFunc(r.posts, func(p Post) bool { return p.MessageID == in.MessageID && !p.Deleted })
		if i < 0 {
			return nil, Refused("没有这条消息")
		}
		r.posts[i].Text, r.posts[i].Buttons = in.Text, in.Buttons
		return struct{}{}, checkButtons(in.Buttons)
	case plugin.MethodHostChatDelete:
		var in plugin.ChatDeleteParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, err
		}
		for i := range r.posts {
			r.posts[i].Deleted = r.posts[i].Deleted || slices.Contains(in.MessageIDs, r.posts[i].MessageID)
		}
		return struct{}{}, nil
	case plugin.MethodHostChatModerate:
		var in plugin.ChatModerateParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, err
		}
		if in.Action != plugin.ModerateDelete && slices.ContainsFunc(r.Managers, func(p plugin.ChatPerson) bool { return p.ID == in.Person }) {
			return nil, Refused("不能处罚群主、管理员和机器人自己")
		}
		r.actions = append(r.actions, in)
		r.messages = slices.DeleteFunc(r.messages, func(m plugin.ChatMessage) bool {
			return in.Action == plugin.ModerateDelete && slices.Contains(in.MessageIDs, m.ID) || in.Action == plugin.ModerateBan && m.Sender.ID == in.Person
		})
		return struct{}{}, nil
	}
	if r.Next == nil {
		return nil, errors.New("测试没有提供 " + method)
	}
	return r.Next(ctx, method, raw)
}

func checkButtons(rows [][]plugin.ChatButton) error {
	for _, row := range rows {
		for _, b := range row {
			if b.Text == "" || (b.Data == "") == (b.URL == "") || len(b.Data) > plugin.MaxButtonData {
				return fmt.Errorf("按钮不对：%+v", b)
			}
		}
	}
	return nil
}

func (r *Room) find(in plugin.ChatMessagesParams) []plugin.ChatMessage {
	list := r.messages
	if i := slices.IndexFunc(list, func(m plugin.ChatMessage) bool { return in.Before != "" && m.ID == in.Before }); i >= 0 {
		list = list[:i]
	}
	out := []plugin.ChatMessage{}
	for _, m := range list {
		if (len(in.IDs) == 0 || slices.Contains(in.IDs, m.ID)) && (in.ReplyTo == "" || m.ReplyTo == in.ReplyTo) && (in.Album == "" || m.Album == in.Album) &&
			(in.Sender == "" || m.Sender.ID == in.Sender) && (in.From == 0 || m.SentAt >= in.From) && (in.To == 0 || m.SentAt <= in.To) {
			out = append(out, m)
		}
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 50
	}
	return out[max(len(out)-min(limit, 200), 0):]
}

// Message 让插件先看一条群里的消息，内容同时放进 Room。
func (s *Session) Message(ctx context.Context, r *Room, m plugin.ChatMessage) (out plugin.MessageResult, err error) {
	m = r.Put(m)
	who := r.scope(m.Sender)
	who.Text, who.Message = m.Text, &m
	defer s.begin(&who)()
	err = s.conn.Call(ctx, plugin.MethodMessage, plugin.MessageParams{Scope: who, Message: m}, &out)
	return out, err
}

// Member 告诉插件群成员有变化。
func (s *Session) Member(ctx context.Context, r *Room, p plugin.MemberParams) error {
	who := r.scope(p.Person)
	defer s.begin(&who)()
	p.Scope, p.Room, p.RoomName = who, r.RoomRef, r.Name
	return s.conn.Call(ctx, plugin.MethodMember, p, nil)
}

// Press 以 person 的身份点一下插件发出的按钮。
func (s *Session) Press(ctx context.Context, r *Room, messageID string, person plugin.ChatPerson, data string) (out plugin.PressResult, err error) {
	who := r.scope(person)
	defer s.begin(&who)()
	err = s.conn.Call(ctx, plugin.MethodPress, plugin.PressParams{Scope: who, Room: r.RoomRef, GroupID: r.RoomID, MessageID: messageID, Person: person, Data: data}, &out)
	return out, err
}

func (r *Room) scope(p plugin.ChatPerson) plugin.Scope {
	return plugin.Scope{SiteID: r.SiteID, Owner: "room:" + r.RoomID, Room: true, RoomID: r.RoomID, Speaker: p.ID, UserName: p.Name}
}

// Say 以 m 的发言者身份在群里执行命令。
func (s *Session) Say(ctx context.Context, r *Room, m plugin.ChatMessage, name, args string) (plugin.Result, error) {
	m = r.Put(m)
	who := r.scope(m.Sender)
	who.Text, who.Message = m.Text, &m
	return s.Command(ctx, who, name, args)
}
