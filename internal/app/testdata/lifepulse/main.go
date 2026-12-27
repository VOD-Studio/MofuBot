// 测试用插件：按模式模拟无命令角色日常（Pull+Cache）、多插件因子、超时插件、自然暗号感知与跨插件状态/心情协作。
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func f64(v float64) *float64 { return &v }

func main() {
	modeBytes, _ := os.ReadFile("mode")
	mode := strings.TrimSpace(string(modeBytes))

	var (
		host       *plugin.Host
		hasState   bool
		hasBeh     bool
		stateCalls atomic.Int64
		roleNotes  = plugin.Collection[string]{Name: "role", Scope: plugin.PerPersona}
		roomCues   = plugin.Collection[string]{Name: "cues", Scope: plugin.PerRoom}
	)

	p := &plugin.Plugin{
		Init: func(_ context.Context, h *plugin.Host, in plugin.InitializeParams) error {
			host = h
			hasState = in.HasFeature(plugin.FeatureState)
			hasBeh = in.HasFeature(plugin.FeatureBehavior)
			return nil
		},
	}

	switch mode {
	case "sleep":
		// 模拟零命令、零页面、零定时器的纯惰性角色日常插件（如 rhythm）处于睡眠时段。
		p.State = func(_ context.Context, in plugin.StateParams) (plugin.StateSnapshot, error) {
			n := stateCalls.Add(1)
			_ = os.WriteFile("state_calls", []byte(fmt.Sprintf("%d|%s", n, in.Scope.PersonaID)), 0o600)
			return plugin.StateSnapshot{
				ScopeKind:  plugin.PerPersona,
				ValidUntil: time.Now().Add(10 * time.Minute).UTC().Format(time.RFC3339),
				Summary:    "角色正在睡觉",
				Traits:     &plugin.StateTraits{Activity: "sleeping", WakeState: "sleeping"},
				VoiceCue:   &plugin.VoiceCueHint{Style: "刚睡醒带着慵懒困意", Pace: "slower", Tone: "drowsy", Cue: "yawn"},
				Behavior: &plugin.BehaviorAdvice{
					FrequencyFactor: f64(0),
					Silence:         &plugin.SilenceAdvice{Mode: plugin.SilenceSoft, Reason: "正在睡觉", WakeOn: []string{"mention", "direct", "admin"}},
					LengthHint:      plugin.LengthBrief,
					DelayBias:       plugin.DelaySlower,
					Reason:          "正在睡觉",
				},
			}, nil
		}
	case "cold":
		// 模拟感冒状态：降低普通群聊频率与主动语音意愿，提供身体状态提示。
		p.State = func(_ context.Context, in plugin.StateParams) (plugin.StateSnapshot, error) {
			return plugin.StateSnapshot{
				ScopeKind:  plugin.PerPersona,
				ValidUntil: time.Now().Add(10 * time.Minute).UTC().Format(time.RFC3339),
				Summary:    "感冒还没好，有些没精神",
				Traits:     &plugin.StateTraits{Activity: "resting", PhysicalTags: []string{"cold"}, Energy: f64(0.35), WakeState: "awake"},
				VoiceCue:   &plugin.VoiceCueHint{Style: "轻微鼻音，声音略疲惫", Pace: "slower", Tone: "tired", Cue: "sniff"},
				Behavior: &plugin.BehaviorAdvice{
					FrequencyFactor: f64(0.5),
					VoiceBias:       f64(0.5),
					ContextNote:     "近况：感冒还没好，精力偏低（persona=" + in.Scope.PersonaID + "）。",
					Reason:          "感冒休息中",
				},
			}, nil
		}
	case "factor80":
		// 第二个生活插件，验证多插件频率倍率累乘（0.5 × 0.8 = 0.4）。
		p.Decide = func(_ context.Context, _ plugin.DecideParams) (plugin.BehaviorAdvice, error) {
			return plugin.BehaviorAdvice{FrequencyFactor: f64(0.8), Reason: "手头有点忙"}, nil
		}
	case "hang":
		// 故意挂起的慢插件，验证 300ms 超时不阻塞聊天且触发熔断。
		p.Decide = func(ctx context.Context, _ plugin.DecideParams) (plugin.BehaviorAdvice, error) {
			select {
			case <-ctx.Done():
				return plugin.BehaviorAdvice{}, ctx.Err()
			case <-time.After(2 * time.Second):
				return plugin.BehaviorAdvice{FrequencyFactor: f64(0)}, nil
			}
		}
	case "cue":
		// 模拟类似 meme 的群聊自然暗号提权、PerRoom/PerPersona 隔离与跨插件状态/心情协作。
		p.Decide = func(ctx context.Context, in plugin.DecideParams) (plugin.BehaviorAdvice, error) {
			if in.Scope.Scene != plugin.SceneOverheard || !in.Scope.Room {
				return plugin.BehaviorAdvice{}, nil
			}
			reply, ok, err := roomCues.Get(ctx, host, strings.TrimSpace(in.Scope.CleanText))
			if err != nil || !ok || reply == "" {
				return plugin.BehaviorAdvice{}, nil
			}
			return plugin.BehaviorAdvice{
				FrequencyFactor: f64(2.0),
				ContextNote:     "群里刚好对上了本群暗号，可以自然接一句「" + reply + "」。",
				Reason:          "命中本群暗号",
			}, nil
		}
		p.Commands = []plugin.Command{
			{CommandInfo: plugin.CommandInfo{Name: "addcue", Description: "Save a room cue"}, Run: func(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
				k, v, ok := strings.Cut(args, "=")
				if !ok {
					return plugin.Result{Text: "bad"}, nil
				}
				return plugin.Result{Text: "ok"}, roomCues.Put(ctx, host, strings.TrimSpace(k), strings.TrimSpace(v))
			}},
			{CommandInfo: plugin.CommandInfo{Name: "pnote", Description: "Per-persona note"}, Run: func(ctx context.Context, args string, s plugin.Scope) (plugin.Result, error) {
				if args != "" {
					return plugin.Result{Text: "saved:" + s.PersonaID}, roleNotes.Put(ctx, host, "plan", args)
				}
				v, ok, err := roleNotes.Get(ctx, host, "plan")
				return plugin.Result{Text: fmt.Sprintf("%v|%s|%s", ok, v, s.PersonaID)}, err
			}},
			{CommandInfo: plugin.CommandInfo{Name: "inspect", Description: "Inspect mood and plugin states"}, Run: func(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
				switch args {
				case "features":
					return plugin.Result{Text: fmt.Sprintf("state=%v behavior=%v", hasState, hasBeh)}, nil
				case "states":
					list, err := host.QueryStates(ctx, plugin.StateQueryParams{})
					if err != nil {
						return plugin.Result{}, err
					}
					var parts []string
					for _, r := range list {
						parts = append(parts, r.Plugin+":"+r.Snapshot.Summary)
					}
					if len(parts) == 0 {
						return plugin.Result{Text: "none"}, nil
					}
					return plugin.Result{Text: strings.Join(parts, ",")}, nil
				case "mood":
					m, err := host.GetMood(ctx, plugin.MoodGetParams{})
					if err != nil {
						return plugin.Result{}, err
					}
					return plugin.Result{Text: fmt.Sprintf("%s|%.2f", m.Summary, m.Valence)}, nil
				case "nudge":
					err := host.NudgeMood(ctx, plugin.MoodNudgeParams{DeltaValence: -0.3, DeltaArousal: -0.2, Summary: "有点累了", Reason: "test"})
					return plugin.Result{Text: "nudged"}, err
				default:
					return plugin.Result{Text: "unknown"}, nil
				}
			}},
		}
	}

	p.Serve()
}
