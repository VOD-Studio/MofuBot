package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func main() {
	role := "hub"
	if raw, err := os.ReadFile("role"); err == nil {
		role = strings.TrimSpace(string(raw))
	}

	var host *plugin.Host
	var dataDir string
	var mu sync.Mutex
	var sleeping bool
	var received []string

	record := func(name string, payload any) {
		raw, _ := json.Marshal(payload)
		_ = os.WriteFile(filepath.Join(dataDir, name), raw, 0o600)
	}

	userStore := plugin.Collection[string]{Name: "private", Scope: plugin.PerUser}

	p := &plugin.Plugin{
		Init: func(_ context.Context, h *plugin.Host, in plugin.InitializeParams) error {
			host = h
			dataDir = in.DataDir
			return nil
		},
	}

	if role == "peer" {
		p.Events = []string{"plugin.hub.*"}
		p.OnEvent = func(ctx context.Context, e plugin.Event) error {
			mu.Lock()
			received = append(received, e.Name)
			mu.Unlock()
			record("peer_events.json", received)
			if e.Name == "plugin.hub.ping" {
				// 携带本次事件调用的 call 回发事件，延续因果链供环路测试验证。
				err := host.EmitEvent(ctx, plugin.EventEmitParams{Name: "pong", Data: e.Data})
				if err != nil {
					record("peer_emit_err.json", err.Error())
				}
			}
			return nil
		}
		p.Services = []plugin.Service{
			{
				ServiceInfo: plugin.ServiceInfo{Name: "echo", Description: "echo arg"},
				Run: func(_ context.Context, caller string, params json.RawMessage, _ plugin.Scope) (any, error) {
					var req map[string]string
					_ = json.Unmarshal(params, &req)
					return map[string]string{"from": "peer", "caller": caller, "arg": req["arg"]}, nil
				},
			},
			{
				ServiceInfo: plugin.ServiceInfo{Name: "bounce", Description: "call hub back"},
				Run: func(ctx context.Context, _ string, _ json.RawMessage, _ plugin.Scope) (any, error) {
					var back map[string]string
					err := host.CallService(ctx, plugin.HostServiceCallParams{
						Target: "hub",
						Method: "echo",
						Params: json.RawMessage(`{"arg":"loop"}`),
					}, &back)
					if err != nil {
						return nil, err
					}
					return back, nil
				},
			},
		}
		p.Serve()
		return
	}

	// role == "hub"
	p.Events = []string{
		plugin.EventCharacterWoken,
		plugin.EventMessageReceived,
		plugin.EventReplySent,
		"plugin.peer.*",
	}
	p.State = func(_ context.Context, _ plugin.StateParams) (plugin.StateSnapshot, error) {
		mu.Lock()
		isSleep := sleeping
		mu.Unlock()
		if !isSleep {
			return plugin.StateSnapshot{ScopeKind: plugin.PerPersona, Summary: "清醒中"}, nil
		}
		zero := 0.0
		return plugin.StateSnapshot{
			ScopeKind: plugin.PerPersona,
			Summary:   "正在睡觉",
			Behavior: &plugin.BehaviorAdvice{
				FrequencyFactor: &zero,
				Silence:         &plugin.SilenceAdvice{Mode: "soft", Reason: "睡觉中"},
				Reason:          "睡觉中",
			},
		}, nil
	}
	p.OnEvent = func(ctx context.Context, e plugin.Event) error {
		mu.Lock()
		received = append(received, e.Name)
		snap := append([]string{}, received...)
		mu.Unlock()
		record("hub_events.json", snap)
		if e.Name == "plugin.peer.pong" {
			err := host.EmitEvent(ctx, plugin.EventEmitParams{Name: "ping", Data: json.RawMessage(`{"round":2}`)})
			if err != nil {
				record("loop_rejected.json", err.Error())
			}
		}
		return nil
	}
	p.OnSchedule = func(ctx context.Context, in plugin.ScheduleFireParams) error {
		var pl map[string]string
		_ = json.Unmarshal(in.Payload, &pl)
		switch pl["kind"] {
		case "poll":
			// 验证插件级定时任务绝不能越权读写 PerUser 或定向发送 host/notify.send。
			_, _, userErr := userStore.Get(ctx, host, "secret")
			_, sendErr := host.NotifySend(ctx, plugin.NotifySendParams{
				IdempotencyKey: "illegal-direct",
				Text:           "should-fail",
			})
			record("isolation.json", map[string]any{
				"user_denied": userErr != nil,
				"send_denied": sendErr != nil,
			})
			res, err := host.NotifyPublish(ctx, plugin.NotifyPublishParams{
				Topic:          pl["topic"],
				IdempotencyKey: pl["key"],
				Category:       "anime",
				Mode:           plugin.NotifyDirect,
				Text:           "《葬送的芙莉莲》更新第 12 集啦",
			})
			record("poll_result.json", map[string]any{"res": res, "err": errStr(err)})
			return err
		case "bday":
			res, err := host.NotifySend(ctx, plugin.NotifySendParams{
				IdempotencyKey: pl["key"],
				Category:       "birthday",
				Mode:           pl["mode"],
				Text:           pl["text"],
			})
			record("bday_result.json", map[string]any{"res": res, "missed": in.Missed, "err": errStr(err)})
			return err
		}
		return nil
	}
	p.Services = []plugin.Service{{
		ServiceInfo: plugin.ServiceInfo{Name: "echo", Description: "echo back"},
		Run: func(_ context.Context, caller string, params json.RawMessage, _ plugin.Scope) (any, error) {
			return map[string]string{"from": "hub", "caller": caller, "raw": string(params)}, nil
		},
	}}
	p.Commands = []plugin.Command{
		{
			CommandInfo: plugin.CommandInfo{Name: "sleep", Description: "toggle sleep"},
			Run: func(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
				on := strings.TrimSpace(args) == "on"
				mu.Lock()
				sleeping = on
				mu.Unlock()
				if on {
					zero := 0.0
					_ = host.PublishState(ctx, plugin.StatePublishParams{
						Snapshot: plugin.StateSnapshot{
							ScopeKind: plugin.PerPersona,
							Summary:   "正在睡觉",
							Behavior: &plugin.BehaviorAdvice{
								FrequencyFactor: &zero,
								Silence:         &plugin.SilenceAdvice{Mode: "soft", Reason: "睡觉中"},
								Reason:          "睡觉中",
							},
						},
					})
				} else {
					_ = host.PublishState(ctx, plugin.StatePublishParams{Clear: true})
				}
				return plugin.Result{Text: fmt.Sprintf("sleep=%v", on)}, nil
			},
		},
		{
			CommandInfo: plugin.CommandInfo{Name: "sub", Description: "subscribe topic"},
			Run: func(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
				if err := host.NotifySubscribe(ctx, plugin.NotifySubscribeParams{Topic: strings.TrimSpace(args), Category: "anime"}); err != nil {
					return plugin.Result{}, err
				}
				return plugin.Result{Text: "subscribed:" + strings.TrimSpace(args)}, nil
			},
		},
		{
			CommandInfo: plugin.CommandInfo{Name: "optout", Description: "opt out"},
			Run: func(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
				if err := host.NotifyOptOut(ctx, plugin.NotifyOptOutParams{Category: strings.TrimSpace(args), OptOut: true}); err != nil {
					return plugin.Result{}, err
				}
				return plugin.Result{Text: "opted_out"}, nil
			},
		},
		{
			CommandInfo: plugin.CommandInfo{Name: "poll", Description: "register plugin poll"},
			Run: func(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
				parts := strings.Fields(args)
				secs, _ := strconv.Atoi(parts[0])
				key := parts[1]
				pl, _ := json.Marshal(map[string]string{"kind": "poll", "topic": "anime:frieren", "key": key})
				entry, err := host.SetSchedule(ctx, plugin.ScheduleSpec{
					ID:              "poll-anime",
					Scope:           plugin.PerPlugin,
					Kind:            plugin.ScheduleInterval,
					IntervalSeconds: secs,
					Misfire:         plugin.MisfireRunOnce,
					Payload:         pl,
				})
				if err != nil {
					return plugin.Result{}, err
				}
				return plugin.Result{Text: "poll_set:" + entry.ID}, nil
			},
		},
		{
			CommandInfo: plugin.CommandInfo{Name: "bday", Description: "register room birthday"},
			Run: func(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
				parts := strings.Fields(args)
				pl, _ := json.Marshal(map[string]string{
					"kind": "bday",
					"key":  parts[1],
					"mode": parts[2],
					"text": "祝小明生日快乐！",
				})
				entry, err := host.SetSchedule(ctx, plugin.ScheduleSpec{
					ID:      "bday-alice",
					Scope:   plugin.PerRoom,
					Kind:    plugin.ScheduleOnce,
					At:      parts[0],
					Misfire: plugin.MisfireRunOnce,
					Payload: pl,
				})
				if err != nil {
					return plugin.Result{}, err
				}
				return plugin.Result{Text: "bday_set:" + entry.ID}, nil
			},
		},
		{
			CommandInfo: plugin.CommandInfo{Name: "send", Description: "send direct notify"},
			Run: func(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
				parts := strings.SplitN(strings.TrimSpace(args), " ", 4)
				res, err := host.NotifySend(ctx, plugin.NotifySendParams{
					IdempotencyKey: parts[0],
					Category:       parts[1],
					Mode:           parts[2],
					Text:           parts[3],
				})
				if err != nil {
					return plugin.Result{}, err
				}
				raw, _ := json.Marshal(res)
				return plugin.Result{Text: string(raw)}, nil
			},
		},
		{
			CommandInfo: plugin.CommandInfo{Name: "pub", Description: "publish topic"},
			Run: func(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
				parts := strings.SplitN(strings.TrimSpace(args), " ", 3)
				res, err := host.NotifyPublish(ctx, plugin.NotifyPublishParams{
					Topic:          parts[0],
					IdempotencyKey: parts[1],
					Category:       "anime",
					Mode:           plugin.NotifyDirect,
					Text:           parts[2],
				})
				if err != nil {
					return plugin.Result{}, err
				}
				raw, _ := json.Marshal(res)
				return plugin.Result{Text: string(raw)}, nil
			},
		},
		{
			CommandInfo: plugin.CommandInfo{Name: "emit", Description: "emit custom event"},
			Run: func(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
				if err := host.EmitEvent(ctx, plugin.EventEmitParams{Name: strings.TrimSpace(args), Data: json.RawMessage(`{"round":1}`)}); err != nil {
					return plugin.Result{}, err
				}
				return plugin.Result{Text: "emitted"}, nil
			},
		},
		{
			CommandInfo: plugin.CommandInfo{Name: "svc", Description: "call service"},
			Run: func(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
				parts := strings.Fields(args)
				var out map[string]string
				err := host.CallService(ctx, plugin.HostServiceCallParams{
					Target: parts[0],
					Method: parts[1],
					Params: json.RawMessage(`{"arg":"` + parts[2] + `"}`),
				}, &out)
				if errors.Is(err, plugin.ErrServiceUnavailable) {
					return plugin.Result{Text: "UNAVAILABLE"}, nil
				}
				if err != nil {
					return plugin.Result{Text: "ERR:" + err.Error()}, nil
				}
				raw, _ := json.Marshal(out)
				return plugin.Result{Text: string(raw)}, nil
			},
		},
	}

	p.Serve()
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
