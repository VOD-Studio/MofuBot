package chat

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"
)

// RoomCadence 限制群里的主动发言。最短间隔为 0 时不限制；没有免打扰时段时全天可主动发言。
type RoomCadence struct {
	MinIntervalMinutes int         `json:"min_interval_minutes"`
	QuietHours         *QuietHours `json:"quiet_hours"`
}

// QuietHours 是群所在时区每天重复的半开时段：包含开始，不包含结束，可以跨午夜。
type QuietHours struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Timezone string `json:"timezone"`
}

var roomClock = regexp.MustCompile(`^(?:[01][0-9]|2[0-3]):[0-5][0-9]$`)

func (q *QuietHours) location() (*time.Location, error) {
	if q.Timezone != "UTC" && !strings.Contains(q.Timezone, "/") {
		return nil, fmt.Errorf("%w: 免打扰时区必须是 IANA 时区名称", ErrInvalid)
	}
	loc, err := time.LoadLocation(q.Timezone)
	if err != nil {
		return nil, fmt.Errorf("%w: 免打扰时区必须是 IANA 时区名称", ErrInvalid)
	}
	return loc, nil
}

func (c *RoomCadence) validate() error {
	if c.MinIntervalMinutes < 0 || c.MinIntervalMinutes > 24*60 {
		return fmt.Errorf("%w: 主动发言间隔必须是 0 到 1440 分钟", ErrInvalid)
	}
	if q := c.QuietHours; q != nil {
		if !roomClock.MatchString(q.From) || !roomClock.MatchString(q.To) || q.From == q.To {
			return fmt.Errorf("%w: 免打扰开始和结束必须是不同的 HH:MM 时间", ErrInvalid)
		}
		_, err := q.location()
		return err
	}
	return nil
}

func (q *QuietHours) active(now time.Time) bool {
	if q == nil {
		return false
	}
	loc, err := q.location()
	if err != nil {
		return true
	}
	clock := now.In(loc).Format("15:04")
	if q.From > q.To {
		return clock >= q.From || clock < q.To
	}
	return clock >= q.From && clock < q.To
}

// 已开启间隔时，同一群只允许一个主动发言流程从准备到完成；显式请求不占用这个位置。
type proactiveTurn struct {
	live   *live
	locked bool
}

func (t *proactiveTurn) check(room *Room, now time.Time) string {
	if room.Cadence.QuietHours.active(now) {
		return "quiet_hours"
	}
	minutes := room.Cadence.MinIntervalMinutes
	if minutes == 0 {
		return ""
	}
	if !t.locked {
		if !t.live.proactive.TryLock() {
			return "room_cooldown"
		}
		t.locked = true
	}
	last := max(room.lastProactiveAt, t.live.lastProactive.Load())
	if last != 0 && now.Before(time.Unix(0, last).Add(time.Duration(minutes)*time.Minute)) {
		return "room_cooldown"
	}
	return ""
}

func (t *proactiveTurn) release() {
	if t.locked {
		t.live.proactive.Unlock()
	}
}

func (s *Service) markProactive(ctx context.Context, t proactiveTurn, siteID, roomID string, now time.Time) {
	at := now.UnixNano()
	for last := t.live.lastProactive.Load(); at > last; last = t.live.lastProactive.Load() {
		if t.live.lastProactive.CompareAndSwap(last, at) {
			break
		}
	}
	// 消息已发出，即使触发它的请求结束了也要记下，供重启之后沿用。
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	if _, err := s.DB.Write.ExecContext(ctx, `UPDATE chat_rooms SET last_proactive_at = MAX(last_proactive_at, ?) WHERE site_id = ? AND id = ?`, at, siteID, roomID); err != nil {
		slog.Warn("记录群聊主动发言时间失败", "site", siteID, "room", roomID, "error", err)
	}
}
