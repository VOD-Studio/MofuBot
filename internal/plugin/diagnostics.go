package plugin

import (
	"cmp"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	maxLatencySamples = 100
	maxErrorLogLines  = 50
)

// PluginDiagnostics 是单个插件的脱敏运行诊断，不含私聊原文或个人隐私数据。
type PluginDiagnostics struct {
	PluginID          string               `json:"plugin_id"`
	State             string               `json:"state"`
	PID               int                  `json:"pid,omitempty"`
	Error             string               `json:"error,omitempty"`
	Restarts          int                  `json:"restarts"`
	P95MS             int64                `json:"p95_ms,omitempty"`
	RecentErrors      []string             `json:"recent_errors"`
	Granted           []string             `json:"granted"`
	Hooks             []string             `json:"hooks"`
	Events            []string             `json:"events"`
	Services          []string             `json:"services"`
	Breaker           *DiagnosticBreaker   `json:"breaker,omitempty"`
	States            []DiagnosticState    `json:"states"`
	PrivateUserStates int                  `json:"private_user_states"`
	Schedules         []DiagnosticSchedule `json:"schedules"`
	Notifications     []DiagnosticNotify   `json:"notifications"`
	Subscriptions     int                  `json:"subscriptions"`
	OptOuts           int                  `json:"opt_outs"`
}

func (m *Manager) recordLatency(id string, d time.Duration) {
	if m == nil {
		return
	}
	ms := max(int64(1), d.Milliseconds())
	m.mu.Lock()
	defer m.mu.Unlock()
	i, ok := m.items[id]
	if !ok {
		return
	}
	i.latencies = append(i.latencies, ms)
	if len(i.latencies) > maxLatencySamples {
		i.latencies = slices.Clone(i.latencies[len(i.latencies)-maxLatencySamples:])
	}
}

func p95(samples []int64) int64 {
	if len(samples) == 0 {
		return 0
	}
	cp := slices.Clone(samples)
	slices.Sort(cp)
	idx := (len(cp)*95+99)/100 - 1
	return cp[max(0, min(idx, len(cp)-1))]
}

func (m *Manager) errorLogPath(id string) string {
	return filepath.Join(m.data, id, "errors.log")
}

// recordError 将脱敏后的单行错误追加到插件数据目录的滚动 errors.log，重启后仍可排查。
func (m *Manager) recordError(id, msg string) {
	if m == nil || m.data == "" || id == "" {
		return
	}
	msg = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(msg, "\r", " "), "\n", " "))
	if msg == "" {
		return
	}
	if r := []rune(msg); len(r) > 240 {
		msg = string(r[:240]) + "…"
	}
	line := m.now().UTC().Format(time.RFC3339) + " " + msg
	path := m.errorLogPath(id)
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	var lines []string
	if raw, err := os.ReadFile(path); err == nil { // #nosec G304 -- 插件 ID 经正则校验
		for l := range strings.SplitSeq(strings.TrimSpace(string(raw)), "\n") {
			if l != "" {
				lines = append(lines, l)
			}
		}
	}
	lines = append(lines, line)
	if len(lines) > maxErrorLogLines {
		lines = lines[len(lines)-maxErrorLogLines:]
	}
	_ = os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600)
}

func (m *Manager) recentErrors(id string) []string {
	if m == nil || m.data == "" || id == "" {
		return []string{}
	}
	m.mu.Lock()
	raw, err := os.ReadFile(m.errorLogPath(id)) // #nosec G304 -- 插件 ID 经正则校验
	m.mu.Unlock()
	if err != nil {
		return []string{}
	}
	out := []string{}
	for l := range strings.SplitSeq(strings.TrimSpace(string(raw)), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	slices.Reverse(out)
	if len(out) > 20 {
		out = out[:20]
	}
	return out
}

// DiagnosticBreaker 描述快路径钩子的连续失败与短期熔断状态。
type DiagnosticBreaker struct {
	Failures  int       `json:"failures"`
	Open      bool      `json:"open"`
	OpenUntil time.Time `json:"open_until,omitzero"`
}

// DiagnosticState 描述一条公开可见的活跃角色状态摘要及其有效期和行为影响。
type DiagnosticState struct {
	Plugin          string    `json:"plugin"`
	ScopeKind       string    `json:"scope_kind"`
	SiteID          string    `json:"site_id,omitempty"`
	PersonaID       string    `json:"persona_id,omitempty"`
	RoomID          string    `json:"room_id,omitempty"`
	Summary         string    `json:"summary,omitempty"`
	Activity        string    `json:"activity,omitempty"`
	WakeState       string    `json:"wake_state,omitempty"`
	PhysicalTags    []string  `json:"physical_tags,omitempty"`
	UpdatedAt       time.Time `json:"updated_at"`
	ValidUntil      time.Time `json:"valid_until"`
	FrequencyFactor *float64  `json:"frequency_factor,omitempty"`
	SilenceMode     string    `json:"silence_mode,omitempty"`
	SilenceReason   string    `json:"silence_reason,omitempty"`
	VoiceStyle      string    `json:"voice_style,omitempty"`
}

// DiagnosticSchedule 描述一条持久化定时任务的调度与最近执行结果，不暴露私密载荷或用户标识。
type DiagnosticSchedule struct {
	ID        string    `json:"id"`
	ScopeKind string    `json:"scope_kind"`
	SiteID    string    `json:"site_id,omitempty"`
	RoomID    string    `json:"room_id,omitempty"`
	Kind      string    `json:"kind"`
	Expr      string    `json:"expr"`
	Timezone  string    `json:"timezone"`
	Misfire   string    `json:"misfire"`
	NextRunAt time.Time `json:"next_run_at"`
	LastRunAt time.Time `json:"last_run_at,omitzero"`
	LastError string    `json:"last_error,omitempty"`
}

// DiagnosticNotify 描述一条主动通知投递账本记录，只含分类、状态与抑制原因，绝不含正文与私聊用户标识。
type DiagnosticNotify struct {
	Plugin    string    `json:"plugin"`
	Category  string    `json:"category,omitempty"`
	Status    string    `json:"status"`
	Reason    string    `json:"reason,omitempty"`
	SiteID    string    `json:"site_id,omitempty"`
	RoomID    string    `json:"room_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Diagnostics 返回单个插件的 6 维脱敏运行诊断。
func (m *Manager) Diagnostics(ctx context.Context, id string, isDirectRoom func(siteID, roomID string) bool) (PluginDiagnostics, error) {
	now := m.now()
	m.mu.Lock()
	i, ok := m.items[id]
	if !ok {
		m.mu.Unlock()
		return PluginDiagnostics{}, store.ErrNotFound
	}
	out := PluginDiagnostics{
		PluginID:      id,
		State:         i.state,
		Error:         i.err,
		Restarts:      i.restarts,
		P95MS:         p95(i.latencies),
		RecentErrors:  []string{},
		Granted:       granted(i.manifest, i.settings.Granted),
		Hooks:         slices.Clone(i.caps.Hooks),
		Events:        slices.Clone(i.caps.Events),
		Services:      make([]string, 0, len(i.caps.Services)),
		States:        []DiagnosticState{},
		Schedules:     []DiagnosticSchedule{},
		Notifications: []DiagnosticNotify{},
	}
	if out.Granted == nil {
		out.Granted = []string{}
	}
	if out.Hooks == nil {
		out.Hooks = []string{}
	}
	if out.Events == nil {
		out.Events = []string{}
	}
	for _, svc := range i.caps.Services {
		out.Services = append(out.Services, svc.Name)
	}
	if i.process != nil && i.process.cmd != nil && i.process.cmd.Process != nil {
		out.PID = i.process.cmd.Process.Pid
	}
	if b, exists := m.breakers[id]; exists && (b.failures > 0 || now.Before(b.until)) {
		out.Breaker = &DiagnosticBreaker{
			Failures:  b.failures,
			Open:      now.Before(b.until),
			OpenUntil: b.until.UTC(),
		}
	}
	for k, v := range m.states {
		if k.plugin != id {
			continue
		}
		if now.After(v.validUntil) {
			delete(m.states, k)
			continue
		}
		if k.scopeKind == plugin.PerUser || (k.scopeKind == plugin.PerRoom && isDirectRoom != nil && isDirectRoom(k.siteID, k.roomID)) {
			out.PrivateUserStates++
			continue
		}
		out.States = append(out.States, toDiagnosticState(k, v, now))
	}
	m.mu.Unlock()

	out.RecentErrors = m.recentErrors(id)
	slices.SortFunc(out.States, func(a, b DiagnosticState) int {
		return cmp.Compare(b.UpdatedAt.UnixNano(), a.UpdatedAt.UnixNano())
	})

	scheds, err := store.Query(ctx, m.db.Read, func(r *sql.Rows) (DiagnosticSchedule, error) {
		var d DiagnosticSchedule
		var nextAt, lastAt int64
		if err := r.Scan(&d.ID, &d.ScopeKind, &d.SiteID, &d.RoomID, &d.Kind, &d.Expr, &d.Timezone, &d.Misfire, &nextAt, &lastAt, &d.LastError); err != nil {
			return d, err
		}
		if d.ScopeKind == plugin.PerUser || (d.RoomID != "" && isDirectRoom != nil && isDirectRoom(d.SiteID, d.RoomID)) {
			d.RoomID = ""
		}
		d.NextRunAt = time.Unix(nextAt, 0).UTC()
		if lastAt > 0 {
			d.LastRunAt = time.Unix(lastAt, 0).UTC()
		}
		return d, nil
	}, `SELECT id, scope_kind, site_id, room_id, kind, expr, timezone, misfire, next_run_at, last_run_at, last_error
		FROM plugin_schedules WHERE plugin_id = ? ORDER BY next_run_at ASC LIMIT 50`, id)
	if err != nil {
		return out, err
	}
	out.Schedules = append(out.Schedules, scheds...)

	notifies, err := store.Query(ctx, m.db.Read, func(r *sql.Rows) (DiagnosticNotify, error) {
		var n DiagnosticNotify
		var created int64
		if err := r.Scan(&n.Plugin, &n.Category, &n.Status, &n.Reason, &n.SiteID, &n.RoomID, &created); err != nil {
			return n, err
		}
		if n.RoomID != "" && isDirectRoom != nil && isDirectRoom(n.SiteID, n.RoomID) {
			n.RoomID = ""
		}
		n.CreatedAt = time.Unix(created, 0).UTC()
		return n, nil
	}, `SELECT plugin_id, category, status, reason, site_id, room_id, created_at
		FROM plugin_notify_ledger WHERE plugin_id = ? ORDER BY id DESC LIMIT 30`, id)
	if err != nil {
		return out, err
	}
	out.Notifications = append(out.Notifications, notifies...)

	_ = m.db.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM plugin_notify_subscriptions WHERE plugin_id = ?`, id).Scan(&out.Subscriptions)
	_ = m.db.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM plugin_notify_optouts WHERE plugin_id = ?`, id).Scan(&out.OptOuts)
	return out, nil
}

// SiteStates 返回站点下全部公开可见的活跃插件状态（严格排除个人私有状态和私聊房间状态）。
func (m *Manager) SiteStates(siteID, personaID string, directRooms map[string]bool) []DiagnosticState {
	now := m.now()
	m.mu.Lock()
	out := []DiagnosticState{}
	for k, v := range m.states {
		if now.After(v.validUntil) {
			delete(m.states, k)
			continue
		}
		if k.scopeKind == plugin.PerUser {
			continue
		}
		if k.scopeKind == plugin.PerRoom && directRooms[k.roomID] {
			continue
		}
		matchesSite := k.siteID == siteID || (k.scopeKind == plugin.PerPersona && k.siteID == "" && personaID != "" && k.personaID == personaID)
		if !matchesSite {
			continue
		}
		out = append(out, toDiagnosticState(k, v, now))
	}
	m.mu.Unlock()
	slices.SortFunc(out, func(a, b DiagnosticState) int {
		if c := cmp.Compare(b.UpdatedAt.UnixNano(), a.UpdatedAt.UnixNano()); c != 0 {
			return c
		}
		return cmp.Compare(a.Plugin, b.Plugin)
	})
	return out
}

// SiteNotifications 返回站点下最近的主动通知投递与抑制记录，严格脱敏私聊目标。
func (m *Manager) SiteNotifications(ctx context.Context, siteID string, limit int, directRooms map[string]bool) ([]DiagnosticNotify, error) {
	if limit <= 0 {
		limit = 20
	}
	list, err := store.Query(ctx, m.db.Read, func(r *sql.Rows) (DiagnosticNotify, error) {
		var n DiagnosticNotify
		var created int64
		if err := r.Scan(&n.Plugin, &n.Category, &n.Status, &n.Reason, &n.SiteID, &n.RoomID, &created); err != nil {
			return n, err
		}
		if directRooms[n.RoomID] {
			n.RoomID = ""
		}
		n.CreatedAt = time.Unix(created, 0).UTC()
		return n, nil
	}, `SELECT plugin_id, category, status, reason, site_id, room_id, created_at
		FROM plugin_notify_ledger WHERE site_id = ? ORDER BY id DESC LIMIT ?`, siteID, limit)
	if err != nil {
		return nil, err
	}
	if list == nil {
		return []DiagnosticNotify{}, nil
	}
	return list, nil
}

func toDiagnosticState(k stateKey, v cachedState, now time.Time) DiagnosticState {
	d := DiagnosticState{
		Plugin:     k.plugin,
		ScopeKind:  k.scopeKind,
		SiteID:     k.siteID,
		PersonaID:  k.personaID,
		RoomID:     k.roomID,
		Summary:    v.snapshot.Summary,
		UpdatedAt:  v.updatedAt.UTC(),
		ValidUntil: v.validUntil.UTC(),
	}
	if v.snapshot.Traits != nil {
		d.Activity = v.snapshot.Traits.Activity
		d.WakeState = v.snapshot.Traits.WakeState
		if len(v.snapshot.Traits.PhysicalTags) > 0 {
			d.PhysicalTags = slices.Clone(v.snapshot.Traits.PhysicalTags)
		}
	}
	if v.snapshot.Behavior != nil {
		if v.snapshot.Behavior.FrequencyFactor != nil {
			f := *v.snapshot.Behavior.FrequencyFactor
			d.FrequencyFactor = &f
		}
		if silenceActive(v.snapshot.Behavior.Silence, now) {
			d.SilenceMode = v.snapshot.Behavior.Silence.Mode
			d.SilenceReason = v.snapshot.Behavior.Silence.Reason
		}
	}
	if v.snapshot.VoiceCue != nil {
		d.VoiceStyle = v.snapshot.VoiceCue.Style
	}
	return d
}
