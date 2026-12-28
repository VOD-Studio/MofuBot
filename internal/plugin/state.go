package plugin

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/mood"
	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	// fastHookTimeout 是发言前决策与状态拉取的严格时限，慢插件不能拖慢聊天。
	fastHookTimeout = 300 * time.Millisecond
	// defaultStateTTL 在拉取型插件未指定 ValidUntil 时作为默认缓存时长，减少重复 RPC。
	defaultStateTTL = 2 * time.Minute
	minStateTTL     = 5 * time.Second
	maxStateTTL     = 6 * time.Hour
	// breakerLimit 与 breakerCooldown 对连续超时的快路径插件做短期熔断。
	breakerLimit    = 3
	breakerCooldown = 30 * time.Second
)

type stateKey struct {
	plugin    string
	scopeKind string
	siteID    string
	personaID string
	roomID    string
	userID    string
}

type cachedState struct {
	snapshot   plugin.StateSnapshot
	updatedAt  time.Time
	validUntil time.Time
	pushed     bool
}

type breaker struct {
	failures int
	until    time.Time
}

func normalizeScopeKind(kind string) string {
	switch kind {
	case "", plugin.PerPersona:
		return plugin.PerPersona
	case plugin.PerSite, plugin.PerRoom, plugin.PerUser:
		return kind
	default:
		return ""
	}
}

func (m *Manager) clearStates(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k := range m.states {
		if k.plugin == id {
			delete(m.states, k)
		}
	}
	delete(m.breakers, id)
}

func (m *Manager) breakerOpen(id string, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.breakers[id]
	return !b.until.IsZero() && now.Before(b.until)
}

func (m *Manager) recordHookResult(id string, err error, now time.Time) {
	m.mu.Lock()
	if err == nil {
		delete(m.breakers, id)
		m.mu.Unlock()
		return
	}
	b := m.breakers[id]
	b.failures++
	if b.failures >= breakerLimit {
		b.until = now.Add(breakerCooldown)
		b.failures = 0
	}
	m.breakers[id] = b
	m.mu.Unlock()
	m.recordError(id, err.Error())
}

func parseValidUntil(raw string, now time.Time) time.Time {
	if raw == "" {
		return now.Add(defaultStateTTL)
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return now.Add(defaultStateTTL)
	}
	d := t.Sub(now)
	switch {
	case d < minStateTTL:
		return now.Add(minStateTTL)
	case d > maxStateTTL:
		return now.Add(maxStateTTL)
	default:
		return t
	}
}

func silenceActive(s *plugin.SilenceAdvice, now time.Time) bool {
	if s == nil || (s.Mode != plugin.SilenceOverheardOnly && s.Mode != plugin.SilenceSoft) {
		return false
	}
	if s.Until == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, s.Until)
	return err != nil || now.Before(t)
}

func (m *Manager) lookupCall(pluginID, call string) (activeCall, bool) {
	if call == "" || !strings.HasPrefix(call, pluginID+"/") {
		return activeCall{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.calls[call]
	return c, ok
}

// handleStatePublish 处理 host/state.publish：只允许插件写入或清除自己命名空间下的状态。
func (m *Manager) handleStatePublish(i *instance, raw json.RawMessage) (any, error) {
	var in plugin.StatePublishParams
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
	}
	kind := normalizeScopeKind(in.Snapshot.ScopeKind)
	if kind == "" {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "状态归属不支持"}
	}
	in.Snapshot.ScopeKind = kind
	siteID, personaID, roomID, userID := in.SiteID, in.PersonaID, "", ""
	if c, ok := m.lookupCall(i.manifest.ID, in.Call); ok {
		siteID = c.scope.SiteID
		personaID = c.scope.PersonaID
		roomID = c.scope.RoomID
		userID = c.scope.Speaker
	} else if kind == plugin.PerRoom || kind == plugin.PerUser {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "这次调用已经结束，或没有带上 call，不知道是谁的数据"}
	}
	if siteID == "" || (kind == plugin.PerPersona && personaID == "") || (kind == plugin.PerRoom && roomID == "") || (kind == plugin.PerUser && userID == "") {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "需要指定网站和人设"}
	}
	key := stateKey{plugin: i.manifest.ID, scopeKind: kind, siteID: siteID}
	switch kind {
	case plugin.PerPersona:
		key.personaID = personaID
	case plugin.PerRoom:
		key.roomID = roomID
	case plugin.PerUser:
		key.userID = userID
	}
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	if in.Clear {
		delete(m.states, key)
		return struct{}{}, nil
	}
	m.states[key] = cachedState{
		snapshot:   in.Snapshot,
		updatedAt:  now,
		validUntil: parseValidUntil(in.Snapshot.ValidUntil, now),
		pushed:     true,
	}
	return struct{}{}, nil
}

// handleStateQuery 处理 host/state.query：只读返回当前角色或站点作用域下其他插件的活跃状态。
func (m *Manager) handleStateQuery(ctx context.Context, i *instance, raw json.RawMessage) (any, error) {
	var in plugin.StateQueryParams
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
	}
	var baseScope assistant.Scope
	if c, ok := m.lookupCall(i.manifest.ID, in.Call); ok {
		baseScope = assistant.Scope{
			SiteID:   c.scope.SiteID,
			Owner:    c.scope.Owner,
			Room:     c.scope.Room,
			RoomID:   c.scope.RoomID,
			Direct:   c.scope.Direct,
			Comments: c.scope.Comments,
			Scene:    c.scope.Scene,
			Speaker:  assistant.Speaker{ID: c.scope.Speaker, Name: c.scope.UserName},
			Admin:    c.scope.Admin,
		}
		baseScope.Persona.ID = c.scope.PersonaID
		baseScope.Persona.Name = c.scope.Persona
	} else {
		baseScope = assistant.Scope{SiteID: in.SiteID, RoomID: in.RoomID, Room: in.RoomID != ""}
		baseScope.Persona.ID = in.PersonaID
	}
	if baseScope.SiteID == "" {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "需要指定网站和人设"}
	}
	// 拉取尚未缓存的 state 插件（跳过调用方自身，防止递归死锁）。
	m.ensureStates(ctx, baseScope, "", i.manifest.ID)

	now := time.Now()
	allowed := map[string]bool{}
	for _, a := range m.available(baseScope) {
		allowed[a.id] = true
	}
	m.mu.Lock()
	var out []plugin.StateRecord
	for k, v := range m.states {
		if now.After(v.validUntil) {
			delete(m.states, k)
			continue
		}
		if !allowed[k.plugin] {
			continue
		}
		if in.Namespace != "" && k.plugin != in.Namespace {
			continue
		}
		if !stateMatches(k, baseScope) {
			continue
		}
		out = append(out, plugin.StateRecord{
			Plugin:    k.plugin,
			UpdatedAt: v.updatedAt.UTC().Format(time.RFC3339),
			Snapshot:  v.snapshot,
		})
	}
	m.mu.Unlock()
	slices.SortFunc(out, func(a, b plugin.StateRecord) int {
		if c := strings.Compare(a.Plugin, b.Plugin); c != 0 {
			return c
		}
		return strings.Compare(a.Snapshot.ScopeKind, b.Snapshot.ScopeKind)
	})
	if out == nil {
		out = []plugin.StateRecord{}
	}
	return out, nil
}

func stateMatches(k stateKey, s assistant.Scope) bool {
	if k.siteID != s.SiteID {
		return false
	}
	switch k.scopeKind {
	case plugin.PerSite:
		return true
	case plugin.PerPersona:
		return s.Persona.ID != "" && k.personaID == s.Persona.ID
	case plugin.PerRoom:
		return s.Room && s.RoomID != "" && k.roomID == s.RoomID
	case plugin.PerUser:
		who := s.Speaker.ID
		if !s.Room {
			who = s.Owner
		}
		return who != "" && k.userID == who
	default:
		return false
	}
}

func (m *Manager) resolveMoodTarget(ctx context.Context, pluginID, call, siteID, roomID string, direct bool, personaID string) (key string, targetPersonaID string, err error) {
	if m.Moods == nil || m.Personas == nil {
		return "", "", &rpc.Error{Code: rpc.CodeInvalidParams, Message: "心情服务尚未就绪"}
	}
	if c, ok := m.lookupCall(pluginID, call); ok {
		siteID = c.scope.SiteID
		personaID = c.scope.PersonaID
		if c.moodKey != "" {
			return c.moodKey, personaID, nil
		}
		roomID = c.scope.RoomID
		direct = c.scope.Direct
	} else if direct {
		return "", "", &rpc.Error{Code: rpc.CodeInvalidParams, Message: "后台不能直接读写私聊心情"}
	}
	if siteID == "" || personaID == "" {
		return "", "", &rpc.Error{Code: rpc.CodeInvalidParams, Message: "需要指定网站和人设"}
	}
	return mood.Key(siteID, roomID, direct, ""), personaID, nil
}

func (m *Manager) handleMoodGet(ctx context.Context, i *instance, raw json.RawMessage) (any, error) {
	var in plugin.MoodGetParams
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
	}
	key, personaID, err := m.resolveMoodTarget(ctx, i.manifest.ID, in.Call, in.SiteID, in.RoomID, in.Direct, in.PersonaID)
	if err != nil {
		return nil, err
	}
	p, err := m.Personas.Get(ctx, personaID)
	if err != nil {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "找不到指定的人设"}
	}
	cur := m.Moods.Current(ctx, key, p)
	out := plugin.MoodSnapshot{
		PersonaID: p.ID,
		Summary:   cur.Text,
		Valence:   cur.Valence,
		Arousal:   cur.Arousal,
		Intensity: cur.Intensity,
		Source:    cur.Source,
	}
	if !cur.At.IsZero() {
		out.UpdatedAt = cur.At.UTC().Format(time.RFC3339)
	}
	return out, nil
}

func (m *Manager) handleMoodNudge(ctx context.Context, i *instance, raw json.RawMessage) (any, error) {
	var in plugin.MoodNudgeParams
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
	}
	key, personaID, err := m.resolveMoodTarget(ctx, i.manifest.ID, in.Call, in.SiteID, in.RoomID, in.Direct, in.PersonaID)
	if err != nil {
		return nil, err
	}
	p, err := m.Personas.Get(ctx, personaID)
	if err != nil {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "找不到指定的人设"}
	}
	m.Moods.Nudge(ctx, key, p, in.DeltaValence, in.DeltaArousal, in.Summary, i.manifest.ID)
	m.EmitEvent(assistant.HostEvent{
		Name: plugin.EventMoodChanged,
		Scope: assistant.Scope{
			SiteID: in.SiteID, RoomID: in.RoomID, Room: in.RoomID != "", Direct: in.Direct, Persona: p, MoodKey: key,
		},
		Data: map[string]any{"source": "plugin:" + i.manifest.ID, "summary": in.Summary},
	})
	return struct{}{}, nil
}

// ensureStates 对声明了 HookState 且当前无有效缓存的插件并发拉取一次快照，写入内存缓存。
func (m *Manager) ensureStates(ctx context.Context, s assistant.Scope, timezone, skipPlugin string) {
	if s.SiteID == "" || s.Persona.ID == "" {
		return
	}
	now := time.Now()
	var toPull []active
	for _, a := range m.available(s) {
		if a.id == skipPlugin || !slices.Contains(a.caps.Hooks, plugin.HookState) {
			continue
		}
		if m.breakerOpen(a.id, now) {
			continue
		}
		key := stateKey{plugin: a.id, scopeKind: plugin.PerPersona, siteID: s.SiteID, personaID: s.Persona.ID}
		m.mu.Lock()
		cached, ok := m.states[key]
		m.mu.Unlock()
		if ok && now.Before(cached.validUntil) {
			continue
		}
		toPull = append(toPull, a)
	}
	if len(toPull) == 0 {
		return
	}
	var wg sync.WaitGroup
	for _, a := range toPull {
		wg.Go(func() {
			who, end := m.beginCall(a.id, ScopeOf(s), s.MoodKey)
			defer end()
			var snap plugin.StateSnapshot
			err := a.call(ctx, fastHookTimeout, plugin.MethodState, plugin.StateParams{
				Scope:    who,
				NowUnix:  now.Unix(),
				Timezone: timezone,
			}, &snap)
			m.recordHookResult(a.id, err, time.Now())
			if err != nil {
				if ctx.Err() == nil {
					slog.Warn("拉取插件角色状态失败", "plugin", a.id, "error", err)
				}
				return
			}
			kind := cmp.Or(normalizeScopeKind(snap.ScopeKind), plugin.PerPersona)
			snap.ScopeKind = kind
			key := stateKey{plugin: a.id, scopeKind: kind, siteID: s.SiteID}
			switch kind {
			case plugin.PerPersona:
				key.personaID = s.Persona.ID
			case plugin.PerRoom:
				if !s.Room || s.RoomID == "" {
					return
				}
				key.roomID = s.RoomID
			case plugin.PerUser:
				u := s.Speaker.ID
				if !s.Room {
					u = s.Owner
				}
				if u == "" {
					return
				}
				key.userID = u
			}
			now2 := time.Now()
			m.mu.Lock()
			m.states[key] = cachedState{
				snapshot:   snap,
				updatedAt:  now2,
				validUntil: parseValidUntil(snap.ValidUntil, now2),
			}
			m.mu.Unlock()
		})
	}
	wg.Wait()
}

// Advise 实现 assistant.Advisor：在宿主决定是否发言前聚合缓存/拉取的状态建议与按需 hook/decide 建议。
func (m *Manager) Advise(ctx context.Context, req assistant.BehaviorRequest) assistant.BehaviorDecision {
	out := assistant.DefaultBehaviorDecision()
	avail := m.available(req.Scope)
	if len(avail) == 0 {
		return out
	}
	now := time.Now()
	// 1. 拉取尚未缓存的惰性 state/snapshot 插件（命中缓存时零 RPC）。
	m.ensureStates(ctx, req.Scope, req.Timezone, "")

	// 2. 并发询问显式声明了 hook/decide 的插件（300ms 严格时限，不阻塞主路径）。
	type decideReply struct {
		advice plugin.BehaviorAdvice
		ok     bool
	}
	replies := make([]decideReply, len(avail))
	var wg sync.WaitGroup
	for idx, a := range avail {
		if !slices.Contains(a.caps.Hooks, plugin.HookDecide) || m.breakerOpen(a.id, now) {
			continue
		}
		wg.Go(func() {
			who, end := m.beginCall(a.id, ScopeOf(req.Scope), req.Scope.MoodKey)
			defer end()
			var adv plugin.BehaviorAdvice
			err := a.call(ctx, fastHookTimeout, plugin.MethodDecide, plugin.DecideParams{
				Scope:        who,
				Unseen:       req.Unseen,
				SilentStreak: req.SilentStreak,
				ExplicitTool: req.ExplicitTool,
				NowUnix:      now.Unix(),
				Timezone:     req.Timezone,
			}, &adv)
			m.recordHookResult(a.id, err, time.Now())
			if err != nil {
				if ctx.Err() == nil {
					slog.Warn("插件行为决策钩子失败", "plugin", a.id, "error", err)
				}
				return
			}
			replies[idx] = decideReply{advice: adv, ok: true}
		})
	}
	wg.Wait()

	// 3. 按稳定插件 ID 顺序归约状态快照与 hook/decide 建议，保证多插件冲突结果确定可解释。
	now2 := time.Now()
	m.mu.Lock()
	byPlugin := map[string][]plugin.StateSnapshot{}
	for k, v := range m.states {
		if now2.After(v.validUntil) {
			delete(m.states, k)
			continue
		}
		if stateMatches(k, req.Scope) {
			byPlugin[k.plugin] = append(byPlugin[k.plugin], v.snapshot)
		}
	}
	m.mu.Unlock()

	applyAdvice := func(pluginID string, adv *plugin.BehaviorAdvice) {
		if adv == nil {
			return
		}
		var factor float64
		hasFactor := false
		if adv.FrequencyFactor != nil {
			f := min(max(*adv.FrequencyFactor, 0), 2.5)
			out.FrequencyFactor = min(max(out.FrequencyFactor*f, 0), 2.5)
			factor, hasFactor = f, true
		}
		if adv.VoiceBias != nil {
			vb := min(max(*adv.VoiceBias, 0), 2.0)
			out.VoiceBias = min(max(out.VoiceBias*vb, 0), 2.0)
		}
		silent := false
		if silenceActive(adv.Silence, now2) {
			silent = true
			cand := assistant.SilenceDecision{
				Mode:   adv.Silence.Mode,
				Until:  adv.Silence.Until,
				WakeOn: slices.Clone(adv.Silence.WakeOn),
				Reason: strings.TrimSpace(adv.Silence.Reason),
				Source: pluginID,
			}
			if out.Silence == nil || (out.Silence.Mode == plugin.SilenceOverheardOnly && cand.Mode == plugin.SilenceSoft) {
				out.Silence = &cand
			}
		}
		if adv.DelayBias == plugin.DelaySlower || (adv.DelayBias == plugin.DelayFaster && out.DelayBias == plugin.DelayNormal) {
			out.DelayBias = adv.DelayBias
		}
		if adv.LengthHint == plugin.LengthBrief || (adv.LengthHint == plugin.LengthDetailed && out.LengthHint == plugin.LengthNormal) {
			out.LengthHint = adv.LengthHint
		}
		if note := strings.TrimSpace(adv.ContextNote); note != "" {
			out.ContextNotes = append(out.ContextNotes, note)
		}
		reason := strings.TrimSpace(adv.Reason)
		if reason == "" && silent {
			reason = strings.TrimSpace(adv.Silence.Reason)
		}
		if reason != "" || silent || (hasFactor && factor != 1) {
			out.Reasons = append(out.Reasons, assistant.DecisionReason{
				Plugin: pluginID,
				Reason: reason,
				Factor: factor,
				Silent: silent,
			})
		}
	}

	for idx, a := range avail {
		for _, snap := range byPlugin[a.id] {
			if snap.VoiceCue != nil && (snap.VoiceCue.Style != "" || snap.VoiceCue.Pace != "" || snap.VoiceCue.Tone != "" || snap.VoiceCue.Cue != "") {
				out.VoiceCues = append(out.VoiceCues, assistant.VoiceCue{
					Plugin: a.id,
					Style:  strings.TrimSpace(snap.VoiceCue.Style),
					Pace:   strings.TrimSpace(snap.VoiceCue.Pace),
					Tone:   strings.TrimSpace(snap.VoiceCue.Tone),
					Cue:    strings.TrimSpace(snap.VoiceCue.Cue),
				})
			}
			if snap.Behavior != nil {
				applyAdvice(a.id, snap.Behavior)
			}
		}
		if replies[idx].ok {
			applyAdvice(a.id, &replies[idx].advice)
		}
	}
	return out
}

// StatesSnapshot 返回某站点下当前所有活跃插件状态摘要（供管理诊断或内部调用）。
func (m *Manager) StatesSnapshot(siteID, personaID string) []plugin.StateRecord {
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []plugin.StateRecord
	for k, v := range m.states {
		if now.After(v.validUntil) {
			delete(m.states, k)
			continue
		}
		if siteID != "" && k.siteID != siteID {
			continue
		}
		if personaID != "" && k.personaID != "" && k.personaID != personaID {
			continue
		}
		out = append(out, plugin.StateRecord{
			Plugin:    k.plugin,
			UpdatedAt: v.updatedAt.UTC().Format(time.RFC3339),
			Snapshot:  v.snapshot,
		})
	}
	slices.SortFunc(out, func(a, b plugin.StateRecord) int { return strings.Compare(a.Plugin, b.Plugin) })
	return out
}
