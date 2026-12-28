package plugin

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	defaultMinScheduleInterval = 60 * time.Second
	scheduleMisfireGrace       = 2 * time.Minute
	scheduleFireTimeout        = 30 * time.Second
	maxSchedulesPerPlugin      = 100
	maxSchedulePayload         = 16 << 10
)

var scheduleIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._:-]{0,63}$`)

type storedSchedule struct {
	pluginID  string
	id        string
	scopeKind string
	siteID    string
	roomID    string
	userID    string
	owner     string
	personaID string
	kind      string
	expr      string
	timezone  string
	misfire   string
	payload   string
	nextRunAt int64
	lastRunAt int64
	lastError string
}

func (s storedSchedule) entry() plugin.ScheduleEntry {
	var payload json.RawMessage
	if s.payload != "" && s.payload != "{}" {
		payload = json.RawMessage(s.payload)
	}
	return plugin.ScheduleEntry{
		ID:        s.id,
		Scope:     s.scopeKind,
		Kind:      s.kind,
		Expr:      s.expr,
		Timezone:  s.timezone,
		Misfire:   s.misfire,
		Payload:   payload,
		NextRunAt: s.nextRunAt,
		LastRunAt: s.lastRunAt,
		LastError: s.lastError,
	}
}

func (m *Manager) now() time.Time {
	if m == nil {
		return time.Now()
	}
	m.mu.Lock()
	fn := m.Now
	m.mu.Unlock()
	if fn != nil {
		return fn()
	}
	return time.Now()
}

// SetNow 安全替换时钟函数，供测试在后台守护运行期间调整时间。
func (m *Manager) SetNow(fn func() time.Time) {
	m.mu.Lock()
	m.Now = fn
	m.mu.Unlock()
}

func (m *Manager) minScheduleInterval() time.Duration {
	if m != nil && m.MinScheduleInterval > 0 {
		return m.MinScheduleInterval
	}
	return defaultMinScheduleInterval
}

func (m *Manager) handleScheduleSet(ctx context.Context, i *instance, raw json.RawMessage) (any, error) {
	var in plugin.ScheduleSpec
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
	}
	bad := func(msg string) error { return &rpc.Error{Code: rpc.CodeInvalidParams, Message: msg} }
	if !scheduleIDPattern.MatchString(in.ID) {
		return nil, bad("定时任务 ID 格式无效")
	}
	if len(in.Payload) > maxSchedulePayload {
		return nil, bad("定时任务附加数据超过 16 KB 上限")
	}
	payloadStr := "{}"
	if len(in.Payload) > 0 {
		if !json.Valid(in.Payload) {
			return nil, bad("定时任务附加数据必须是合法 JSON")
		}
		payloadStr = string(in.Payload)
	}
	misfire := cmp.Or(in.Misfire, plugin.MisfireSkip)
	if misfire != plugin.MisfireSkip && misfire != plugin.MisfireRunOnce {
		return nil, bad("不支持的 misfire 策略")
	}

	var callScope plugin.Scope
	hasCall := false
	if in.Call != "" {
		m.mu.Lock()
		ac, ok := m.calls[in.Call]
		m.mu.Unlock()
		if !ok || !strings.HasPrefix(in.Call, i.manifest.ID+"/") {
			return nil, bad("这次调用已经结束，或没有带上 call，不知道是谁的数据")
		}
		callScope, hasCall = ac.scope, true
	}

	scopeKind := in.Scope
	if scopeKind == "" {
		switch {
		case hasCall && callScope.Room && callScope.RoomID != "":
			scopeKind = plugin.PerRoom
		case hasCall && callScope.Owner != "" && !strings.HasPrefix(callScope.Owner, "room:"):
			scopeKind = plugin.PerUser
		case hasCall && callScope.SiteID != "":
			scopeKind = plugin.PerSite
		default:
			scopeKind = plugin.PerPlugin
		}
	}

	row := storedSchedule{
		pluginID: i.manifest.ID,
		id:       in.ID,
		kind:     in.Kind,
		misfire:  misfire,
		payload:  payloadStr,
	}
	switch scopeKind {
	case plugin.PerPlugin:
		row.scopeKind = plugin.PerPlugin
	case plugin.PerSite:
		if !hasCall || callScope.SiteID == "" {
			return nil, bad("站点级定时任务必须在有效调用中注册")
		}
		row.scopeKind = plugin.PerSite
		row.siteID, row.personaID = callScope.SiteID, callScope.PersonaID
	case plugin.PerRoom:
		if !hasCall || !callScope.Room || callScope.RoomID == "" || callScope.SiteID == "" {
			return nil, bad("聊天室定时任务必须在聊天室调用中注册")
		}
		row.scopeKind = plugin.PerRoom
		row.siteID, row.roomID, row.owner, row.personaID = callScope.SiteID, callScope.RoomID, "room:"+callScope.RoomID, callScope.PersonaID
	case plugin.PerUser:
		if !hasCall || callScope.SiteID == "" || callScope.Owner == "" || strings.HasPrefix(callScope.Owner, "room:") {
			return nil, bad("用户定时任务必须在用户对话中注册")
		}
		row.scopeKind = plugin.PerUser
		row.siteID, row.userID, row.owner, row.personaID = callScope.SiteID, callScope.Speaker, callScope.Owner, callScope.PersonaID
	default:
		return nil, bad("定时任务作用域不支持")
	}

	tz := strings.TrimSpace(in.Timezone)
	if tz == "" && row.siteID != "" && m.Delivery != nil {
		tz = m.Delivery.SiteTimezone(ctx, row.siteID)
	}
	tz = cmp.Or(tz, "UTC")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, bad("时区不存在：" + tz)
	}
	row.timezone = tz

	now := m.now()
	switch in.Kind {
	case plugin.ScheduleOnce:
		at, err := time.Parse(time.RFC3339, strings.TrimSpace(in.At))
		if err != nil {
			return nil, bad("once 任务的时间必须是 RFC3339 格式")
		}
		if !at.After(now) && misfire == plugin.MisfireSkip {
			return nil, bad("触发时间已过期")
		}
		row.expr = at.UTC().Format(time.RFC3339)
		row.nextRunAt = at.Unix()
	case plugin.ScheduleCron:
		spec, err := parseCron(in.Cron)
		if err != nil {
			return nil, bad(err.Error())
		}
		next, err := spec.Next(now, loc)
		if err != nil {
			return nil, bad(err.Error())
		}
		row.expr = strings.TrimSpace(in.Cron)
		row.nextRunAt = next.Unix()
	case plugin.ScheduleInterval:
		interval := time.Duration(in.IntervalSeconds) * time.Second
		minGap := m.minScheduleInterval()
		if interval < minGap {
			return nil, bad(fmt.Sprintf("interval 间隔不能小于 %d 秒", int(minGap.Seconds())))
		}
		row.expr = strconv.Itoa(in.IntervalSeconds)
		row.nextRunAt = now.Add(interval).Unix()
	default:
		return nil, bad("定时任务类型只支持 once、cron 或 interval")
	}

	var count int
	var exists int
	if err := m.db.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM plugin_schedules WHERE plugin_id = ?`, row.pluginID).Scan(&count); err != nil {
		return nil, err
	}
	if err := m.db.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM plugin_schedules WHERE plugin_id = ? AND id = ?`, row.pluginID, row.id).Scan(&exists); err != nil {
		return nil, err
	}
	if exists == 0 && count >= maxSchedulesPerPlugin {
		return nil, bad(fmt.Sprintf("单个插件最多注册 %d 条定时任务", maxSchedulesPerPlugin))
	}

	_, err = m.db.Write.ExecContext(ctx, `INSERT INTO plugin_schedules
		(plugin_id, id, scope_kind, site_id, room_id, user_id, owner, persona_id, kind, expr, timezone, misfire, payload, next_run_at, last_run_at, last_error, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, '', ?)
		ON CONFLICT (plugin_id, id) DO UPDATE SET
			scope_kind = excluded.scope_kind, site_id = excluded.site_id, room_id = excluded.room_id,
			user_id = excluded.user_id, owner = excluded.owner, persona_id = excluded.persona_id,
			kind = excluded.kind, expr = excluded.expr, timezone = excluded.timezone,
			misfire = excluded.misfire, payload = excluded.payload, next_run_at = excluded.next_run_at,
			last_error = ''`,
		row.pluginID, row.id, row.scopeKind, row.siteID, row.roomID, row.userID, row.owner, row.personaID,
		row.kind, row.expr, row.timezone, row.misfire, row.payload, row.nextRunAt, now.Unix())
	if err != nil {
		return nil, err
	}
	return row.entry(), nil
}

func (m *Manager) handleScheduleDelete(ctx context.Context, i *instance, raw json.RawMessage) (any, error) {
	var in plugin.ScheduleDeleteParams
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
	}
	if in.ID == "" {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "缺少定时任务 ID"}
	}
	_, err := m.db.Write.ExecContext(ctx, `DELETE FROM plugin_schedules WHERE plugin_id = ? AND id = ?`, i.manifest.ID, in.ID)
	return struct{}{}, err
}

func (m *Manager) handleScheduleList(ctx context.Context, i *instance, raw json.RawMessage) (any, error) {
	var in plugin.ScheduleListParams
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
		}
	}
	rows, err := store.Query(ctx, m.db.Read, scanSchedule, `SELECT `+scheduleCols+` FROM plugin_schedules WHERE plugin_id = ? ORDER BY next_run_at, id`, i.manifest.ID)
	if err != nil {
		return nil, err
	}
	out := make([]plugin.ScheduleEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.entry())
	}
	return plugin.ScheduleListResult{Schedules: out}, nil
}

const scheduleCols = `plugin_id, id, scope_kind, site_id, room_id, user_id, owner, persona_id, kind, expr, timezone, misfire, payload, next_run_at, last_run_at, last_error`

func scanSchedule(r *sql.Rows) (s storedSchedule, err error) {
	err = r.Scan(&s.pluginID, &s.id, &s.scopeKind, &s.siteID, &s.roomID, &s.userID, &s.owner, &s.personaID, &s.kind, &s.expr, &s.timezone, &s.misfire, &s.payload, &s.nextRunAt, &s.lastRunAt, &s.lastError)
	return s, err
}

// TickSchedules 扫描并触发所有到期的插件定时任务。先推进/删除计划再调用插件，确保重启不重复执行。
func (m *Manager) TickSchedules(ctx context.Context) error {
	now := m.now()
	due, err := store.Query(ctx, m.db.Read, scanSchedule, `SELECT `+scheduleCols+` FROM plugin_schedules WHERE next_run_at <= ? ORDER BY next_run_at LIMIT 100`, now.Unix())
	if err != nil {
		return err
	}
	for _, s := range due {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		m.fireOneSchedule(ctx, s, now)
	}
	return nil
}

func (m *Manager) fireOneSchedule(ctx context.Context, s storedSchedule, now time.Time) {
	m.mu.Lock()
	i := m.items[s.pluginID]
	var proc *process
	allowed := false
	if i != nil && i.settings.Enabled && i.state == StateRunning && i.process != nil {
		if slices.Contains(granted(i.manifest, i.settings.Granted), plugin.PermissionSchedule) {
			proc = i.process
			allowed = true
			if s.siteID != "" {
				check := assistant.Scope{SiteID: s.siteID, Owner: s.owner, Room: s.roomID != "", RoomID: s.roomID}
				allowed = m.usable(i, check)
			}
		}
	}
	m.mu.Unlock()
	if !allowed || proc == nil {
		return
	}

	scheduledAt := time.Unix(s.nextRunAt, 0)
	missed := now.Sub(scheduledAt) > scheduleMisfireGrace

	// 先更新或删除数据库里的计划，避免中途退出后再次触发同一时刻。
	switch s.kind {
	case plugin.ScheduleOnce:
		if _, err := m.db.Write.ExecContext(ctx, `DELETE FROM plugin_schedules WHERE plugin_id = ? AND id = ? AND next_run_at = ?`, s.pluginID, s.id, s.nextRunAt); err != nil {
			slog.Warn("更新一次性定时任务失败", "plugin", s.pluginID, "id", s.id, "error", err)
			return
		}
	case plugin.ScheduleCron:
		loc, err := time.LoadLocation(cmp.Or(s.timezone, "UTC"))
		if err != nil {
			loc = time.UTC
		}
		spec, err := parseCron(s.expr)
		if err != nil {
			_, _ = m.db.Write.ExecContext(ctx, `DELETE FROM plugin_schedules WHERE plugin_id = ? AND id = ?`, s.pluginID, s.id)
			return
		}
		next, err := spec.Next(now, loc)
		if err != nil {
			_, _ = m.db.Write.ExecContext(ctx, `UPDATE plugin_schedules SET last_error = ? WHERE plugin_id = ? AND id = ?`, err.Error(), s.pluginID, s.id)
			return
		}
		if _, err := m.db.Write.ExecContext(ctx, `UPDATE plugin_schedules SET next_run_at = ?, last_run_at = ? WHERE plugin_id = ? AND id = ?`, next.Unix(), now.Unix(), s.pluginID, s.id); err != nil {
			slog.Warn("推进 cron 定时任务失败", "plugin", s.pluginID, "id", s.id, "error", err)
			return
		}
	case plugin.ScheduleInterval:
		secs, err := strconv.Atoi(s.expr)
		if err != nil || secs <= 0 {
			_, _ = m.db.Write.ExecContext(ctx, `DELETE FROM plugin_schedules WHERE plugin_id = ? AND id = ?`, s.pluginID, s.id)
			return
		}
		step := time.Duration(secs) * time.Second
		next := scheduledAt.Add(step)
		for !next.After(now) {
			next = next.Add(step)
		}
		if _, err := m.db.Write.ExecContext(ctx, `UPDATE plugin_schedules SET next_run_at = ?, last_run_at = ? WHERE plugin_id = ? AND id = ?`, next.Unix(), now.Unix(), s.pluginID, s.id); err != nil {
			slog.Warn("推进 interval 定时任务失败", "plugin", s.pluginID, "id", s.id, "error", err)
			return
		}
	default:
		return
	}

	if missed && s.misfire == plugin.MisfireSkip {
		return
	}

	scope := plugin.Scope{
		SiteID:    s.siteID,
		Owner:     s.owner,
		Speaker:   s.userID,
		PersonaID: s.personaID,
		Room:      s.roomID != "",
		RoomID:    s.roomID,
		Scene:     plugin.SceneProactive,
	}
	who, end := m.beginCall(s.pluginID, scope, "")
	defer end()

	var payload json.RawMessage
	if s.payload != "" {
		payload = json.RawMessage(s.payload)
	}
	fireCtx, cancel := context.WithTimeout(ctx, scheduleFireTimeout)
	defer cancel()
	start := time.Now()
	err := proc.conn.Call(fireCtx, plugin.MethodScheduleFire, plugin.ScheduleFireParams{
		ID:          s.id,
		Scope:       who,
		Payload:     payload,
		ScheduledAt: s.nextRunAt,
		FiredAt:     now.Unix(),
		Missed:      missed,
	}, nil)
	m.recordLatency(s.pluginID, time.Since(start))
	errMsg := ""
	if err != nil {
		errMsg = clipString(err.Error(), 240)
		if !errors.Is(err, rpc.ErrClosed) {
			m.recordError(s.pluginID, "schedule "+s.id+": "+errMsg)
			slog.Warn("执行插件定时任务失败", "plugin", s.pluginID, "id", s.id, "error", err)
		}
	}
	if s.kind != plugin.ScheduleOnce {
		_, _ = m.db.Write.ExecContext(ctx, `UPDATE plugin_schedules SET last_error = ? WHERE plugin_id = ? AND id = ?`, errMsg, s.pluginID, s.id)
	}
}

func (m *Manager) cleanupAutomation(ctx context.Context, pluginID string) error {
	_, err1 := m.db.Write.ExecContext(ctx, `DELETE FROM plugin_schedules WHERE plugin_id = ?`, pluginID)
	_, err2 := m.db.Write.ExecContext(ctx, `DELETE FROM plugin_notify_subscriptions WHERE plugin_id = ?`, pluginID)
	_, err3 := m.db.Write.ExecContext(ctx, `DELETE FROM plugin_notify_optouts WHERE plugin_id = ?`, pluginID)
	return errors.Join(err1, err2, err3)
}

func clipString(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}
