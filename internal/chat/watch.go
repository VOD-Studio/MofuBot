package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

// Watcher 在 MofuBot 理会消息之前先看到它们，由插件实现。
type Watcher interface {
	// Watching 表示这个聊天室里有要看的插件，没有时不去准备内容。
	Watching(s assistant.Scope) bool
	// Watch 返回真时消息已经处理好，不再执行命令，也不接话。
	Watch(ctx context.Context, s assistant.Scope, m plugin.ChatMessage) bool
}

const (
	maxHistory     = 200
	defaultHistory = 50
)

// details 是和消息一起保存、网站协议里没有的内容。
type details struct {
	Text        string              `json:"text,omitempty"`
	Username    string              `json:"username,omitempty"`
	Manage      bool                `json:"manage,omitempty"`
	GroupID     string              `json:"group_id,omitempty"`
	Album       string              `json:"album,omitempty"`
	Forward     *plugin.ChatForward `json:"forward,omitempty"`
	Quote       string              `json:"quote,omitempty"`
	Links       []string            `json:"links,omitempty"`
	Via         string              `json:"via,omitempty"`
	Attachments []plugin.Attachment `json:"attachments,omitempty"`
}

func detailsOf(full *plugin.ChatMessage) string {
	if full == nil {
		return ""
	}
	raw, err := json.Marshal(details{Text: full.Text, Username: full.Sender.Username, Manage: full.Sender.Manage, GroupID: full.GroupID, Album: full.Album,
		Forward: full.Forward, Quote: full.Quote, Links: full.Links, Via: full.Via, Attachments: full.Attachments})
	if err != nil {
		return "" // 都是普通的字段，不会出错
	}
	return string(raw)
}

// plainMessage 用网站协议里有的内容写出消息，附件取不到，只说明有什么。
func plainMessage(in protocol.ChatIncoming) plugin.ChatMessage {
	m := in.Message
	out := plugin.ChatMessage{ID: m.ID, RoomName: in.Room.Name, Direct: in.Room.Direct, GroupID: in.Room.ID, Text: m.Text, SentAt: m.SentAt.Unix(), ReplyTo: m.ReplyTo,
		Sender: plugin.ChatPerson{ID: m.Sender.ID, Name: m.Sender.Name, Automated: m.Sender.Automated, Self: m.Sender.Self, Manage: m.Sender.Admin}}
	images, files := m.Images, m.Files
	if len(m.Forward) > 0 {
		out.Forward = &plugin.ChatForward{Name: m.Forward[0].Name}
		parts := append(make([]string, 0, 1+len(m.Forward)), m.Text)
		for _, v := range m.Forward {
			parts, images, files = append(parts, v.Text), append(images, v.Images...), append(files, v.Files...)
		}
		out.Text = strings.TrimSpace(strings.Join(parts, "\n"))
	}
	for range images {
		out.Attachments = append(out.Attachments, plugin.Attachment{Kind: plugin.AttachImage})
	}
	for _, f := range files {
		out.Attachments = append(out.Attachments, plugin.Attachment{Kind: plugin.AttachFile, Name: protocol.CleanFileName(f.Name)})
	}
	if m.Voice != "" {
		out.Attachments = append(out.Attachments, plugin.Attachment{Kind: plugin.AttachVoice})
	}
	return out
}

// watch 把消息交给插件先看，返回真时到此为止。full 会补上发言的人能不能管理这个群。
func (s *Service) watch(ctx context.Context, current *site.Site, scope assistant.Scope, full *plugin.ChatMessage) bool {
	if s.Watcher == nil || scope.Comments || full.Sender.Self || !s.Watcher.Watching(scope) {
		return false
	}
	if s.Outlet != nil && !full.Direct && !full.Sender.Manage && strings.HasPrefix(scope.RoomID, ExternalPrefix) {
		if full.Sender.Manage = s.Outlet.Manages(ctx, scope.RoomID, full.Sender.ID); full.Sender.Manage {
			if _, err := s.DB.Write.ExecContext(ctx, `UPDATE chat_messages SET details = ? WHERE site_id = ? AND room_id = ? AND id = ?`, detailsOf(full), current.ID, scope.RoomID, full.ID); err != nil {
				slog.Warn("记下发言的是管理员失败", "error", err)
			}
		}
	}
	return s.Watcher.Watch(ctx, scope, *full)
}

// History 从旧到新列出聊天室里聊过的话，见 plugin.ChatMessagesParams。
func (s *Service) History(ctx context.Context, p plugin.ChatMessagesParams) ([]plugin.ChatMessage, error) {
	limit := p.Limit
	if limit <= 0 {
		limit = defaultHistory
	}
	query := `SELECT m.id, m.sender_id, m.sender_name, m.automated, m.self, m.admin, m.text, m.reply_to, m.sent_at, m.details, r.name, r.direct
		FROM chat_messages m JOIN chat_rooms r ON r.site_id = m.site_id AND r.id = m.room_id WHERE m.site_id = ? AND m.room_id = ?`
	args := []any{p.Room.SiteID, p.Room.RoomID}
	and := func(condition string, value any) {
		query += " AND " + condition
		args = append(args, value)
	}
	if len(p.IDs) > 0 {
		raw, err := json.Marshal(p.IDs)
		if err != nil {
			return nil, err
		}
		and(`m.id IN (SELECT value FROM json_each(?))`, string(raw))
	}
	if p.ReplyTo != "" {
		and(`m.reply_to = ?`, p.ReplyTo)
	}
	if p.Album != "" {
		and(`m.details <> '' AND json_extract(m.details, '$.album') = ?`, p.Album)
	}
	if p.Sender != "" {
		and(`m.sender_id = ?`, p.Sender)
	}
	if p.From > 0 {
		and(`m.sent_at >= ?`, p.From)
	}
	if p.To > 0 {
		and(`m.sent_at <= ?`, p.To)
	}
	if p.Before != "" {
		query += ` AND m.seq < (SELECT seq FROM chat_messages WHERE site_id = ? AND room_id = ? AND id = ?)`
		args = append(args, p.Room.SiteID, p.Room.RoomID, p.Before)
	}
	query += ` ORDER BY m.seq DESC LIMIT ?`
	args = append(args, min(limit, maxHistory))
	list, err := store.Query(ctx, s.DB.Read, func(r *sql.Rows) (v plugin.ChatMessage, err error) {
		var extra string
		v.Room, v.GroupID = p.Room, p.Room.RoomID
		if err = r.Scan(&v.ID, &v.Sender.ID, &v.Sender.Name, &v.Sender.Automated, &v.Sender.Self, &v.Sender.Manage, &v.Text, &v.ReplyTo, &v.SentAt, &extra, &v.RoomName, &v.Direct); err != nil || extra == "" {
			return v, err
		}
		var d details
		if err = json.Unmarshal([]byte(extra), &d); err != nil {
			return v, err
		}
		v.Text, v.Sender.Username, v.Sender.Manage = d.Text, d.Username, d.Manage || v.Sender.Manage
		if d.GroupID != "" {
			v.GroupID = d.GroupID
		}
		v.Album, v.Forward, v.Quote, v.Links, v.Via, v.Attachments = d.Album, d.Forward, d.Quote, d.Links, d.Via, d.Attachments
		return v, nil
	}, query, args...)
	slices.Reverse(list)
	return list, err
}

// Remove 删掉聊天室里的几条消息，由它们得出的记忆也一起删掉。平台上的由调用方删。
func (s *Service) Remove(ctx context.Context, siteID, roomID string, ids []string) error {
	for _, id := range ids {
		if err := s.remove(ctx, siteID, roomID, id); err != nil {
			return err
		}
	}
	s.drop(siteID, roomID, ids)
	return nil
}

// drop 去掉内存里还等着看的图片、语音和点名，免得删掉的内容还会被看到。
func (s *Service) drop(siteID, roomID string, ids []string) {
	l := s.live(siteID, roomID)
	l.mu.Lock()
	defer l.mu.Unlock()
	gone := func(id string) bool { return slices.Contains(ids, id) }
	l.pictures = slices.DeleteFunc(slices.Clone(l.pictures), func(v pictured) bool { return gone(v.id) })
	l.voices = slices.DeleteFunc(slices.Clone(l.voices), func(v voiced) bool { return gone(v.id) })
	l.files = slices.DeleteFunc(slices.Clone(l.files), func(v filed) bool { return gone(v.id) })
	l.calls = slices.DeleteFunc(slices.Clone(l.calls), func(v call) bool { return gone(v.id) })
}

// Forget 删掉一个人在聊天室里说过的话，用在平台把它们一起删掉的时候。
func (s *Service) Forget(ctx context.Context, siteID, roomID, person string) error {
	ids, err := store.Query(ctx, s.DB.Read, func(r *sql.Rows) (id string, err error) { return id, r.Scan(&id) },
		`SELECT id FROM chat_messages WHERE site_id = ? AND room_id = ? AND sender_id = ?`, siteID, roomID, person)
	if err != nil {
		return err
	}
	return s.Remove(ctx, siteID, roomID, ids)
}

// Correct 换掉 MofuBot 自己说过的一句话。
func (s *Service) Correct(ctx context.Context, siteID, roomID, id, text string) error {
	_, err := s.DB.Write.ExecContext(ctx, `UPDATE chat_messages SET text = ? WHERE site_id = ? AND room_id = ? AND id = ? AND self = 1`, text, siteID, roomID, id)
	return err
}

// Own 判断几条消息是不是都是 MofuBot 自己发的。
func (s *Service) Own(ctx context.Context, siteID, roomID string, ids []string) (bool, error) {
	raw, err := json.Marshal(ids)
	if err != nil {
		return false, err
	}
	var others int
	err = s.DB.Read.QueryRowContext(ctx, `SELECT count(*) FROM json_each(?) v WHERE NOT EXISTS (SELECT 1 FROM chat_messages m WHERE m.site_id = ? AND m.room_id = ? AND m.id = v.value AND m.self = 1)`, string(raw), siteID, roomID).Scan(&others)
	return err == nil && others == 0, err
}

// Senders 列出这几条消息是谁说的，不含 MofuBot 自己和没有记录的。rooms 是同一个群的几个聊天室。
func (s *Service) Senders(ctx context.Context, siteID string, rooms, ids []string) ([]string, error) {
	where, err := json.Marshal(rooms)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	return store.Query(ctx, s.DB.Read, func(r *sql.Rows) (id string, err error) { return id, r.Scan(&id) },
		`SELECT DISTINCT sender_id FROM chat_messages WHERE site_id = ? AND self = 0 AND room_id IN (SELECT value FROM json_each(?)) AND id IN (SELECT value FROM json_each(?))`, siteID, string(where), string(raw))
}
