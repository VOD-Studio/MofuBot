// Package overview 汇总后台首页要看的事：各处今天说了多少、刚才做了什么、有什么等着处理。
package overview

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/chat"
	"github.com/VOD-Studio/mofubot/internal/store"
)

const (
	// maxRecent 是“刚才”显示的条数。
	maxRecent = 6
	maxText   = 80
)

// Event 是做过的一件事。
type Event struct {
	// Kind 是 said、called，或文章的种类 diary、moment。
	Kind string `json:"kind"`
	// Place 是网站或平台账号的编号。
	Place string `json:"place"`
	// Room 是聊天室的名字，私聊为空。
	Room string `json:"room"`
	// Text 是说的话、功能的名称或文章开头，私聊不给出内容。
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

// Overview 的键都是网站或平台账号的编号，没有的不列出。
type Overview struct {
	// Said 是从 since 起在各处说过的话。
	Said map[string]int `json:"said"`
	// Pending 是各网站新学到、还没有看过的说法。
	Pending map[string]int `json:"pending"`
	Recent  []Event        `json:"recent"`
}

// placeOf 返回聊天室在哪里：平台账号，或者网站。
func placeOf(siteID, roomID string) string {
	if rest, ok := strings.CutPrefix(roomID, chat.ExternalPrefix); ok {
		account, _, _ := strings.Cut(rest, ":")
		return account
	}
	return siteID
}

// Read 汇总全部网站，since 是今天的开始。
func Read(ctx context.Context, db *store.DB, since time.Time) (*Overview, error) {
	out := &Overview{Said: map[string]int{}, Pending: map[string]int{}, Recent: []Event{}}
	add := func(to map[string]int) func(*sql.Rows) (struct{}, error) {
		return func(r *sql.Rows) (struct{}, error) {
			var site, room string
			var n int
			err := r.Scan(&site, &room, &n)
			to[placeOf(site, room)] += n
			return struct{}{}, err
		}
	}
	_, said := store.Query(ctx, db.Read, add(out.Said), `SELECT site_id, room_id, count(*) FROM chat_messages WHERE self = 1 AND sent_at >= ?1 GROUP BY site_id, room_id
		UNION ALL SELECT c.site_id, '', count(*) FROM messages m JOIN conversations c ON c.id = m.conversation_id WHERE m.role = 'assistant' AND m.created_at >= ?1 GROUP BY c.site_id`, since.Unix())
	_, pending := store.Query(ctx, db.Read, add(out.Pending), `SELECT site_id, '', count(*) FROM learned WHERE status = 'pending' GROUP BY site_id`)
	recent, err := store.Query(ctx, db.Read, func(r *sql.Rows) (v Event, err error) {
		var site, room string
		var direct bool
		var at int64
		err = r.Scan(&v.Kind, &site, &room, &v.Room, &direct, &v.Text, &at)
		v.Place, v.At = placeOf(site, room), time.Unix(at, 0).UTC()
		if direct {
			v.Room, v.Text = "", "" // 私聊只说有过这件事
		}
		return v, err
	}, `SELECT * FROM (SELECT 'said' AS kind, m.site_id, m.room_id, r.name, r.direct, substr(m.text, 1, ?), m.sent_at AS at FROM chat_messages m JOIN chat_rooms r ON r.site_id = m.site_id AND r.id = m.room_id
			WHERE m.self = 1 AND m.text <> '' ORDER BY m.seq DESC LIMIT ?)
		UNION ALL SELECT * FROM (SELECT 'called', site_id, '', '', 0, iif(title <> '', title, function), created_at FROM call_log WHERE status = 'ok' ORDER BY created_at DESC LIMIT ?)
		UNION ALL SELECT * FROM (SELECT kind, site_id, '', '', 0, substr(content, 1, ?), updated_at FROM journal WHERE status = 'done' ORDER BY updated_at DESC LIMIT ?)
		ORDER BY at DESC LIMIT ?`, maxText, maxRecent, maxRecent, maxText, maxRecent, maxRecent)
	out.Recent = recent
	return out, errors.Join(said, pending, err)
}
