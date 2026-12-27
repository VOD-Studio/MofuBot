package plugin

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

var _ assistant.VoiceDirector = (*Manager)(nil)

func (m *Manager) hasGranted(id, perm string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.items[id]
	if i == nil {
		return false
	}
	return slices.Contains(granted(i.manifest, i.settings.Granted), perm)
}

// DirectVoice 实现 assistant.VoiceDirector：在语音合成前并发征询已授权的 hook/voice 插件（300ms 超时、失败跳过）。
func (m *Manager) DirectVoice(ctx context.Context, req assistant.VoiceDirectionRequest) []assistant.VoiceDirectionAdvice {
	avail := m.available(req.Scope)
	if len(avail) == 0 {
		return nil
	}
	now := time.Now()
	// 确保惰性 state/snapshot 插件缓存已刷新，使高级语音演绎插件能看到最新状态（如感冒、困倦）。
	m.ensureStates(ctx, req.Scope, "", "")

	// 只向获准 voice.direct 权限且声明了 HookVoice 的插件发送只读快照。
	var targets []active
	allowedIDs := make(map[string]bool, len(avail))
	for _, a := range avail {
		allowedIDs[a.id] = true
		if !slices.Contains(a.caps.Hooks, plugin.HookVoice) || m.breakerOpen(a.id, now) {
			continue
		}
		if !m.hasGranted(a.id, plugin.PermissionVoiceDirect) {
			continue
		}
		targets = append(targets, a)
	}
	if len(targets) == 0 {
		return nil
	}

	// 汇总当前作用域内的活跃只读状态，不暴露跨站或无关房间的状态。
	var states []plugin.StateRecord
	m.mu.Lock()
	for k, v := range m.states {
		if now.After(v.validUntil) {
			delete(m.states, k)
			continue
		}
		if !allowedIDs[k.plugin] || !stateMatches(k, req.Scope) {
			continue
		}
		states = append(states, plugin.StateRecord{
			Plugin:    k.plugin,
			UpdatedAt: v.updatedAt.UTC().Format(time.RFC3339),
			Snapshot:  v.snapshot,
		})
	}
	m.mu.Unlock()
	slices.SortFunc(states, func(a, b plugin.StateRecord) int {
		if c := strings.Compare(a.Plugin, b.Plugin); c != 0 {
			return c
		}
		return strings.Compare(a.Snapshot.ScopeKind, b.Snapshot.ScopeKind)
	})

	var moodSnap *plugin.MoodSnapshot
	if req.Mood.Text != "" || req.Mood.Valence != 0 || req.Mood.Arousal != 0 {
		moodSnap = &plugin.MoodSnapshot{
			PersonaID: req.Scope.Persona.ID,
			Summary:   req.Mood.Text,
			Valence:   req.Mood.Valence,
			Arousal:   req.Mood.Arousal,
			Intensity: req.Mood.Intensity,
			Source:    req.Mood.Source,
			UpdatedAt: req.Mood.At.UTC().Format(time.RFC3339),
		}
	}

	type result struct {
		advice assistant.VoiceDirectionAdvice
		ok     bool
	}
	results := make([]result, len(targets))
	var wg sync.WaitGroup
	for idx, a := range targets {
		wg.Go(func() {
			who, end := m.beginCall(a.id, ScopeOf(req.Scope), req.Scope.MoodKey)
			defer end()
			var got plugin.VoiceAdvice
			err := a.call(ctx, fastHookTimeout, plugin.MethodVoice, plugin.VoiceParams{
				Scope:       who,
				Text:        req.CleanText,
				Language:    req.Language,
				BaseManner:  strings.TrimSpace(req.Scope.Persona.Voice),
				Mood:        moodSnap,
				TurnEmotion: req.TurnEmotion.Feeling,
				TurnTone:    req.TurnEmotion.Tone,
				TurnCue:     req.TurnEmotion.Cue,
				States:      states,
				Performance: req.Performance,
				EmpathyMode: req.EmpathyMode,
			}, &got)
			m.recordHookResult(a.id, err, time.Now())
			if err != nil {
				if ctx.Err() == nil {
					slog.Warn("插件语音演绎钩子失败", "plugin", a.id, "error", err)
				}
				return
			}
			results[idx] = result{advice: convertVoiceAdvice(a.id, got), ok: true}
		})
	}
	wg.Wait()

	var out []assistant.VoiceDirectionAdvice
	for _, r := range results {
		if r.ok {
			out = append(out, r.advice)
		}
	}
	return out
}

func convertVoiceAdvice(pluginID string, in plugin.VoiceAdvice) assistant.VoiceDirectionAdvice {
	out := assistant.VoiceDirectionAdvice{
		Plugin:       pluginID,
		Intent:       strings.TrimSpace(in.Intent),
		Emotion:      strings.TrimSpace(in.Emotion),
		Pace:         strings.TrimSpace(in.Pace),
		VocalState:   strings.TrimSpace(in.VocalState),
		PauseNote:    strings.TrimSpace(in.PauseNote),
		Instructions: strings.TrimSpace(in.Instructions),
		Reason:       strings.TrimSpace(in.Reason),
	}
	if in.Intensity != nil {
		out.Intensity = min(max(*in.Intensity, 0), 1)
		out.HasIntensity = true
	}
	if in.Speed != nil {
		out.Speed = llm.ClampSpeed(*in.Speed)
	}
	for _, e := range in.Emphasis {
		if e = strings.TrimSpace(e); e != "" {
			out.Emphasis = append(out.Emphasis, e)
		}
	}
	for _, ev := range in.Events {
		if kind := strings.ToLower(strings.TrimSpace(ev.Kind)); kind != "" {
			out.Events = append(out.Events, llm.SpeechEvent{
				Kind:     kind,
				Position: strings.ToLower(strings.TrimSpace(ev.Position)),
				Anchor:   strings.TrimSpace(ev.Anchor),
			})
		}
	}
	return out
}
