package platform

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/store"
)

// Alert 按账号和原因合并。Hits 同时是确认的版本，查看期间新到的告警仍未读。
type Alert struct {
	Kind   string    `json:"kind"`
	Method string    `json:"method"`
	Status int       `json:"status"`
	Detail string    `json:"detail"`
	At     time.Time `json:"at"`
	Hits   int64     `json:"hits"`
	Seen   bool      `json:"seen"`
}

// PauseTelegram 独立于日常的账号表单，不能被另一个已打开页面的旧草稿覆盖。
func (s *Service) PauseTelegram(ctx context.Context, siteID, id string, on bool) error {
	s.reloading.Lock()
	defer s.reloading.Unlock()
	if err := store.MustAffect(s.DB.Write.ExecContext(ctx, `UPDATE platforms SET paused = ? WHERE site_id = ? AND id = ? AND kind = 'telegram'`, on, siteID, id)); err != nil {
		return err
	}
	s.mu.Lock()
	r := s.running[id]
	s.mu.Unlock()
	if r != nil {
		r.mu.Lock()
		r.account.Paused = on
		r.adapter.(*telegram).paused.Store(on)
		r.mu.Unlock()
	}
	return nil
}

func (s *Service) telegramAccount(a Account) *telegram {
	t := newTelegram(a.Config)
	t.paused.Store(a.Paused)
	id := a.ID
	t.notify = func(ctx context.Context, alert Alert) {
		_, err := s.DB.Write.ExecContext(ctx, `INSERT INTO telegram_alerts(platform_id, kind, method, status, detail, occurred_at, hits, seen)
			VALUES(?, ?, ?, ?, ?, ?, 1, 0) ON CONFLICT(platform_id, kind) DO UPDATE SET method = excluded.method,
			status = excluded.status, detail = excluded.detail, occurred_at = excluded.occurred_at, hits = hits + 1, seen = 0`,
			id, alert.Kind, alert.Method, alert.Status, alert.Detail, time.Now().Unix())
		if err != nil && ctx.Err() == nil {
			slog.Warn("保存 Telegram 告警失败", "platform_id", id, "error", err)
		}
	}
	return t
}

func (s *Service) telegramAlerts(ctx context.Context, id string) ([]Alert, error) {
	return store.Query(ctx, s.DB.Read, func(rows *sql.Rows) (a Alert, err error) {
		var at int64
		err = rows.Scan(&a.Kind, &a.Method, &a.Status, &a.Detail, &at, &a.Hits, &a.Seen)
		a.At = time.Unix(at, 0).UTC()
		return a, err
	}, `SELECT kind, method, status, detail, occurred_at, hits, seen FROM telegram_alerts WHERE platform_id = ? ORDER BY seen, occurred_at DESC, kind`, id)
}

// ReadAlert 确认已看到这一版告警，不影响连接，也不把它标成已修复。
func (s *Service) ReadAlert(ctx context.Context, siteID, id, kind string, hits int64) error {
	return store.MustAffect(s.DB.Write.ExecContext(ctx, `UPDATE telegram_alerts SET seen = 1 WHERE platform_id =
		(SELECT id FROM platforms WHERE site_id = ? AND id = ? AND kind = 'telegram') AND kind = ? AND hits = ?`, siteID, id, kind, hits))
}

// 官方封禁没有专用的 Bot API 状态码。单个用户屏蔽机器人也不是账号受限。
func tgIssue(status int, detail string) string {
	text := strings.ToLower(detail)
	switch {
	case status == 0 || status >= 500 || status == http.StatusNotFound || detail == "Invalid Bot API response":
		return "connection"
	case status == http.StatusUnauthorized:
		return "authorization"
	case status == http.StatusTooManyRequests:
		return "rate"
	case status == http.StatusConflict:
		return "conflict"
	case strings.Contains(text, "blocked by the user"), strings.Contains(text, "can't initiate conversation"), strings.Contains(text, "user is deactivated"):
		return "recipient"
	case strings.Contains(text, "rights"), strings.Contains(text, "chat_admin_required"), strings.Contains(text, "not a member"), strings.Contains(text, "was kicked"), strings.Contains(text, "chat_write_forbidden"):
		return "permission"
	case status == http.StatusForbidden:
		return "refused"
	default:
		return "request"
	}
}

func (t *telegram) alert(ctx context.Context, method string, status int, detail string) {
	if t.notify != nil && ctx.Err() == nil {
		t.notify(ctx, Alert{Kind: tgIssue(status, detail), Method: method, Status: status, Detail: detail})
	}
}

func (t *telegram) membership(ctx context.Context, m *tgMove) {
	if m.Chat.Type != "group" && m.Chat.Type != "supergroup" {
		return
	}
	if m.Old.in() && !m.New.in() {
		t.alert(ctx, "my_chat_member", 200, "Bot is not a member of the group")
	} else if m.Old.manages() && (!m.New.manages() || m.Old.Delete && !m.New.Delete || m.Old.Restrict && !m.New.Restrict) {
		t.alert(ctx, "my_chat_member", 200, "Group administrator rights reduced")
	}
}

var errPaused = fmt.Errorf("%w：机器人已紧急暂停，暂不发送消息或执行新处罚", ErrRefused)

// 只拦写动作。getUpdates 继续前进，不在恢复时补发停用期间的回复。
func (t *telegram) blocked(method string) bool {
	return t.paused.Load() && (strings.HasPrefix(method, "send") || strings.HasPrefix(method, "editMessage") ||
		strings.HasPrefix(method, "deleteMessage") || strings.HasPrefix(method, "banChat") ||
		method == "restrictChatMember" || method == "unbanChatMember")
}
