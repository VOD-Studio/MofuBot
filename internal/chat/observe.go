package chat

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/store"
)

const (
	keepLooks    = 30
	observeLimit = 60
)

// Look 是旁听时的一次考虑：开不开口，为什么。只保存在内存里，重启后清空。
type Look struct {
	At      time.Time                  `json:"at"`
	Spoke   bool                       `json:"spoke"`
	Why     string                     `json:"why"`
	Source  string                     `json:"source,omitempty"`
	Reasons []assistant.DecisionReason `json:"reasons,omitempty"`
}

// RoomLook 带上公开聊天室标识，用于站点级诊断汇总（绝不含私聊房间）。
type RoomLook struct {
	RoomID   string `json:"room_id"`
	RoomName string `json:"room_name,omitempty"`
	Look
}

func (l *live) look(v Look) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.looks = append(l.looks, v)
	l.looks = slices.Clone(l.looks[max(len(l.looks)-keepLooks, 0):])
}

// Heard 是后台看到的一条消息。
type Heard struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Self 表示是 MofuBot 说的，Automated 表示来自其他自动账号。
	Self      bool   `json:"self"`
	Automated bool   `json:"automated"`
	Text      string `json:"text"`
	// Images 是对图片内容的描述。
	Images string `json:"images"`
	// Files 是对文件内容的描述。
	Files string    `json:"files,omitempty"`
	At    time.Time `json:"at"`
}

// Observation 是一个聊天室最近的情况。
type Observation struct {
	Messages []Heard `json:"messages"`
	Looks    []Look  `json:"looks"`
	// Thinking 表示正在考虑或组织回复。
	Thinking bool `json:"thinking"`
	// Private 表示这是私聊，不给管理员看内容。
	Private bool `json:"private"`
}

// Observe 让管理员查看一个群聊最近的对话和 MofuBot 的判断，消息从旧到新。私聊只属于对方，不返回内容。
func (s *Service) Observe(ctx context.Context, siteID, roomID string) (*Observation, error) {
	room, err := s.room(ctx, siteID, roomID)
	if err != nil {
		return nil, err
	}
	out := &Observation{Messages: []Heard{}, Looks: []Look{}, Private: room.Direct}
	if room.Direct {
		return out, nil
	}
	list, err := store.Query(ctx, s.DB.Read, func(r *sql.Rows) (v Heard, err error) {
		var sent int64
		err = r.Scan(&v.ID, &v.Name, &v.Self, &v.Automated, &v.Text, &v.Images, &v.Files, &sent)
		v.At = time.Unix(sent, 0).UTC()
		return v, err
	}, `SELECT id, sender_name, self, automated, text, images, files, sent_at FROM chat_messages WHERE site_id = ? AND room_id = ? ORDER BY seq DESC LIMIT ?`, siteID, roomID, observeLimit)
	if err != nil {
		return nil, err
	}
	slices.Reverse(list)
	out.Messages = append(out.Messages, list...)
	l := s.live(siteID, roomID)
	l.mu.Lock()
	defer l.mu.Unlock()
	out.Looks, out.Thinking = append(out.Looks, l.looks...), l.busy
	return out, nil
}

// RecentLooks 返回站点下公开群聊最近的行为决策记录（新到旧），严格排除私聊房间。
func (s *Service) RecentLooks(ctx context.Context, siteID string, limit int) ([]RoomLook, error) {
	if limit <= 0 {
		limit = 20
	}
	type pubRoom struct{ id, name string }
	rooms, err := store.Query(ctx, s.DB.Read, func(r *sql.Rows) (v pubRoom, err error) {
		err = r.Scan(&v.id, &v.name)
		return v, err
	}, `SELECT id, name FROM chat_rooms WHERE site_id = ? AND direct = 0`, siteID)
	if err != nil {
		return nil, err
	}
	out := []RoomLook{}
	for _, rm := range rooms {
		s.mu.Lock()
		l := s.rooms[siteID+"|"+rm.id]
		s.mu.Unlock()
		if l == nil {
			continue
		}
		l.mu.Lock()
		for _, lk := range l.looks {
			out = append(out, RoomLook{RoomID: rm.id, RoomName: rm.name, Look: lk})
		}
		l.mu.Unlock()
	}
	slices.SortFunc(out, func(a, b RoomLook) int {
		return cmp.Compare(b.At.UnixNano(), a.At.UnixNano())
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// DirectRoomIDs 返回站点下全部私聊房间的 ID 集合，供诊断接口脱敏使用。
func (s *Service) DirectRoomIDs(ctx context.Context, siteID string) (map[string]bool, error) {
	ids, err := store.Query(ctx, s.DB.Read, func(r *sql.Rows) (id string, err error) {
		err = r.Scan(&id)
		return id, err
	}, `SELECT id FROM chat_rooms WHERE site_id = ? AND direct = 1`, siteID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// IsDirectRoom 判断某个房间是否为私聊，供跨站点插件诊断脱敏使用。
func (s *Service) IsDirectRoom(ctx context.Context, siteID, roomID string) bool {
	if siteID == "" || roomID == "" {
		return false
	}
	var direct bool
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT direct FROM chat_rooms WHERE site_id = ? AND id = ?`, siteID, roomID).Scan(&direct); err != nil {
		return false
	}
	return direct
}
