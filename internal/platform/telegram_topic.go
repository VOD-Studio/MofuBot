package platform

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

type tgTopicEvent struct {
	Name string `json:"name"`
}

type tgTopicTitle struct {
	Name    string `json:"name"`
	Message int64  `json:"message"`
}

func (m *tgMessage) topicThread() int64 {
	// 普通超级群的回复或频道讨论也会带 message_thread_id，只有话题标记才能区分。
	if m.Chat.Type != "supergroup" || !m.InTopic && !m.Chat.Forum {
		return 0
	}
	if (m.InTopic || m.TopicCreated != nil || m.TopicEdited != nil) && m.Thread > 1 {
		return m.Thread
	}
	if m.TopicCreated != nil {
		return m.ID
	}
	// General 可以没有话题标记或 thread ID，发送时也不能传 message_thread_id=1。
	return 0
}

func (m *tgMessage) hasReply() bool {
	r := m.Reply
	if r == nil || r.ID == 0 || m.External != nil || r.inaccessible || r.Chat.ID != 0 && r.Chat.ID != m.Chat.ID {
		return false
	}
	thread := m.topicThread()
	// Telegram 自动把当前话题根附为回复。另一个话题的详情不能触发点名，也不能读进这里的引用。
	return (thread == 0 || r.ID != thread) && (r.Chat.ID == 0 && !r.InTopic || r.topicThread() == thread)
}

func (m *tgMessage) topicRoot(thread int64) *tgMessage {
	r := m.Reply
	if thread > 1 && r != nil && r.ID == thread && r.TopicCreated != nil && m.External == nil && (r.Chat.ID == 0 || r.Chat.ID == m.Chat.ID) {
		return r
	}
	return nil
}

func (t *telegram) topicName(m *tgMessage, thread int64) string {
	if thread == 0 && (m.Chat.Type != "supergroup" || !m.Chat.Forum && !m.InTopic) {
		return m.Chat.Title
	}
	t.mu.Lock()
	title := t.state.Topics[place(m.Chat, thread)].Name
	t.mu.Unlock()
	if title == "" && thread > 1 {
		if root := m.topicRoot(thread); root != nil {
			title = root.TopicCreated.Name
		}
		if title == "" {
			title = "#" + strconv.FormatInt(thread, 10)
		}
	}
	return telegramTopicName(m.Chat.Title, title)
}

func telegramTopicName(group, topic string) string {
	if topic == "" {
		return group
	}
	if group == "" {
		return topic
	}
	// 把空间留给话题名，不让很长的群名把话题都截成一样。
	return clip(group, 36) + " · " + clip(topic, 39)
}

func (t *telegram) topicEvent(ctx context.Context, h host, m *tgMessage) error {
	if m.Chat.Type != "supergroup" || !m.Chat.Forum && !m.InTopic {
		return nil
	}
	event := m.TopicCreated
	if m.TopicEdited != nil {
		event = m.TopicEdited
	}
	return t.rememberTopic(ctx, h, m.Chat, m.topicThread(), m.ID, event.Name)
}

func (t *telegram) rememberTopic(ctx context.Context, h host, chat tgChat, thread, message int64, name string) error {
	if strings.TrimSpace(name) == "" {
		return nil // 只改图标时，Telegram 不给名字。
	}
	room := place(chat, thread)
	t.mu.Lock()
	previous := t.state.Topics[room]
	t.mu.Unlock()
	if previous.Message >= message {
		return nil
	}
	if err := h.renameRoom(ctx, room, telegramTopicName(chat.Title, name)); err != nil {
		return err
	}
	t.save(h, func(v *tgState) {
		if v.Topics == nil {
			v.Topics = make(map[string]tgTopicTitle)
		}
		v.Topics[room] = tgTopicTitle{Name: name, Message: message}
	})
	return nil
}

// Telegram 的文件编号由同一个机器人在多个话题中共用。只有已在当前聊天室收到过的附件或缩略图可取。
func (s *Service) telegramMediaOwner(ctx context.Context, room plugin.RoomRef, ref string) error {
	var found bool
	err := s.DB.Read.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM chat_messages m, json_each(NULLIF(m.details, ''), '$.attachments') a
		WHERE m.site_id = ? AND m.room_id = ? AND (a.value ->> 'ref' = ?3 OR a.value ->> 'thumb_ref' = ?3)
	)`, room.SiteID, room.RoomID, ref).Scan(&found)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("%w：这个附件不属于当前聊天室", ErrRefused)
	}
	return nil
}

// 同一 Telegram 群内的消息编号唯一。没有收录的消息仍然可以由 Telegram 验证。
func (s *Service) telegramReplyOwner(ctx context.Context, room plugin.RoomRef, id string) error {
	group, _, _ := strings.Cut(room.RoomID, "/")
	var elsewhere bool
	err := s.DB.Read.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM chat_messages
		WHERE site_id = ? AND id = ? AND room_id <> ? AND (room_id = ?4 OR substr(room_id, 1, length(?4)+1) = ?4 || '/')
	)`, room.SiteID, id, room.RoomID, group).Scan(&elsewhere)
	if err != nil {
		return err
	}
	if elsewhere {
		return fmt.Errorf("%w：不能回复另一个话题里的消息", ErrRefused)
	}
	return nil
}
