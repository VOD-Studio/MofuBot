package plugintest_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/plugintest"
	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

var watched = plugin.Collection[int]{Name: "watched", Scope: plugin.PerUser}

// 一个追番的界面：每个人的进度分开保存，点一下加一集。
func shows() *plugin.Plugin {
	var host *plugin.Host
	view := func(ctx context.Context, r plugin.UIRequest) (ui.View, error) {
		n, _, err := watched.Get(ctx, host, "frieren")
		if err != nil {
			return ui.View{}, err
		}
		return ui.View{Title: "追番", Children: ui.Nodes{
			ui.Tabs{ID: "day", Param: "day", Value: r.Param("day", "6"), Items: []ui.Option{{Value: "5", Label: "周五"}, {Value: "6", Label: "周六"}}},
			ui.Progress{ID: "frieren", Value: float64(n) / 28, Label: "葬送的芙莉莲"},
			ui.Button{ID: "next", Label: "看完下一集", Look: "primary", Action: ui.Action{Do: "next"}},
		}}, nil
	}
	return &plugin.Plugin{
		Init: func(_ context.Context, h *plugin.Host, _ plugin.InitializeParams) error { host = h; return nil },
		UI: []plugin.UIHandler{{ID: "shows", Open: view, Act: func(ctx context.Context, r plugin.UIRequest) (ui.Reply, error) {
			if r.Action != "next" {
				return ui.Reply{}, errors.New("没有这个操作")
			}
			if err := watched.Update(ctx, host, "frieren", func(n *int) error { *n++; return nil }); err != nil {
				return ui.Reply{}, err
			}
			_, err := host.Push(ctx, plugin.UIPushParams{UI: "shows", SiteID: r.Viewer.SiteID, UserID: r.Viewer.UserID, Reload: true})
			return ui.Reply{Toast: &ui.Toast{Text: "记好了"}}, err
		}}},
	}
}

func TestScreen(t *testing.T) {
	var pushed []plugin.UIPushParams
	s := plugintest.Start(t, shows(), plugintest.Options{Push: func(p plugin.UIPushParams) int { pushed = append(pushed, p); return 1 }})
	as := func(user string) plugin.UIRequest {
		return plugin.UIRequest{UI: "shows", Viewer: plugin.Viewer{Audience: plugin.ForUser, SiteID: "site", UserID: "user:" + user}}
	}
	progress := func(user string) float64 {
		t.Helper()
		v, err := s.Open(t.Context(), as(user))
		if err != nil {
			t.Fatal(err)
		}
		return v.Children[1].(ui.Progress).Value
	}
	next := as("alice")
	next.Action = "next"
	if out, err := s.Act(t.Context(), next); err != nil || out.Toast == nil {
		t.Fatalf("%+v %v", out, err)
	}
	if a, b := progress("alice"), progress("bob"); a != 1.0/28 || b != 0 {
		t.Errorf("进度应各自保存：%v %v", a, b)
	}
	if len(pushed) != 1 || pushed[0].UserID != "user:alice" {
		t.Errorf("%+v", pushed)
	}
	admin := plugin.UIRequest{UI: "shows", Viewer: plugin.Viewer{Audience: plugin.ForAdmin}}
	if _, err := s.Open(t.Context(), admin); err == nil {
		t.Error("后台的管理员不能读个人数据")
	}
}

func TestBehaviorHooks(t *testing.T) {
	factor := 0.5
	var afterReply string
	p := &plugin.Plugin{
		State: func(_ context.Context, in plugin.StateParams) (plugin.StateSnapshot, error) {
			return plugin.StateSnapshot{
				ScopeKind: plugin.PerPersona,
				Summary:   "犯困:" + in.Scope.PersonaID,
				Behavior:  &plugin.BehaviorAdvice{FrequencyFactor: &factor, Reason: "犯困"},
			}, nil
		},
		Decide: func(_ context.Context, in plugin.DecideParams) (plugin.BehaviorAdvice, error) {
			return plugin.BehaviorAdvice{ContextNote: "scene=" + in.Scope.Scene}, nil
		},
		Before: func(_ context.Context, s plugin.Scope) (plugin.BeforeResult, error) {
			return plugin.BeforeResult{Text: s.Text + "!"}, nil
		},
		Context: func(_ context.Context, s plugin.Scope) (string, error) {
			return "ctx:" + s.PersonaID, nil
		},
		After: func(_ context.Context, _ plugin.Scope, reply string) error {
			afterReply = reply
			return nil
		},
		Voice: func(_ context.Context, in plugin.VoiceParams) (plugin.VoiceAdvice, error) {
			return plugin.VoiceAdvice{
				VocalState: "轻微鼻音:" + in.Language,
				Emphasis:   []string{"才"},
				Events:     []plugin.VoiceEvent{{Kind: plugin.VoiceEventSniff, Position: plugin.VoicePosStart}},
			}, nil
		},
	}
	s := plugintest.Start(t, p, plugintest.Options{})
	who := plugin.Scope{SiteID: "s1", PersonaID: "p1", Scene: plugin.SceneOverheard, Text: "hi"}
	snap, err := s.State(t.Context(), plugin.StateParams{Scope: who})
	if err != nil || snap.Summary != "犯困:p1" || snap.Behavior == nil || *snap.Behavior.FrequencyFactor != 0.5 {
		t.Fatalf("State 失败：%+v %v", snap, err)
	}
	adv, err := s.Decide(t.Context(), plugin.DecideParams{Scope: who})
	if err != nil || adv.ContextNote != "scene=overheard" {
		t.Fatalf("Decide 失败：%+v %v", adv, err)
	}
	if b, err := s.Before(t.Context(), who); err != nil || b.Text != "hi!" {
		t.Fatalf("Before 失败：%+v %v", b, err)
	}
	if c, err := s.Context(t.Context(), who); err != nil || c != "ctx:p1" {
		t.Fatalf("Context 失败：%q %v", c, err)
	}
	if err := s.After(t.Context(), who, "done"); err != nil || afterReply != "done" {
		t.Fatalf("After 失败：%q %v", afterReply, err)
	}
	va, err := s.Voice(t.Context(), plugin.VoiceParams{Scope: who, Text: "你怎么才回来呀", Language: "zh"})
	if err != nil || va.VocalState != "轻微鼻音:zh" || len(va.Emphasis) != 1 || len(va.Events) != 1 || va.Events[0].Kind != plugin.VoiceEventSniff {
		t.Fatalf("Voice 失败：%+v %v", va, err)
	}
}

func TestAutomationProtocol(t *testing.T) {
	var gotEvent plugin.Event
	var gotSchedule plugin.ScheduleFireParams
	p := &plugin.Plugin{
		Events: []string{plugin.EventCharacterWoken},
		OnEvent: func(_ context.Context, e plugin.Event) error {
			gotEvent = e
			return nil
		},
		OnSchedule: func(_ context.Context, in plugin.ScheduleFireParams) error {
			gotSchedule = in
			return nil
		},
		Services: []plugin.Service{{
			ServiceInfo: plugin.ServiceInfo{Name: "get_status", Description: "return status"},
			Run: func(_ context.Context, caller string, params json.RawMessage, _ plugin.Scope) (any, error) {
				var req struct {
					Key string `json:"key"`
				}
				_ = json.Unmarshal(params, &req)
				return map[string]string{"caller": caller, "key": req.Key, "value": "warm"}, nil
			},
		}},
	}
	s := plugintest.Start(t, p, plugintest.Options{})
	if len(s.Capabilities.Events) != 1 || s.Capabilities.Events[0] != plugin.EventCharacterWoken {
		t.Fatalf("事件能力未声明：%+v", s.Capabilities.Events)
	}
	if len(s.Capabilities.Services) != 1 || s.Capabilities.Services[0].Name != "get_status" {
		t.Fatalf("服务能力未声明：%+v", s.Capabilities.Services)
	}
	who := plugin.Scope{SiteID: "s1", PersonaID: "p1", Room: true, RoomID: "r1"}
	if err := s.DeliverEvent(t.Context(), plugin.Event{Name: plugin.EventCharacterWoken, Scope: who, At: 100}); err != nil {
		t.Fatalf("DeliverEvent 失败：%v", err)
	}
	if gotEvent.Name != plugin.EventCharacterWoken || gotEvent.Scope.PersonaID != "p1" {
		t.Fatalf("事件内容不符：%+v", gotEvent)
	}
	if err := s.FireSchedule(t.Context(), plugin.ScheduleFireParams{ID: "daily", Scope: who, Payload: json.RawMessage(`{"x":1}`), FiredAt: 200}); err != nil {
		t.Fatalf("FireSchedule 失败：%v", err)
	}
	if gotSchedule.ID != "daily" || string(gotSchedule.Payload) != `{"x":1}` {
		t.Fatalf("定时任务参数不符：%+v", gotSchedule)
	}
	var res map[string]string
	if err := s.CallService(t.Context(), "caller-a", who, "get_status", map[string]string{"key": "temp"}, &res); err != nil {
		t.Fatalf("CallService 失败：%v", err)
	}
	if res["caller"] != "caller-a" || res["key"] != "temp" || res["value"] != "warm" {
		t.Fatalf("服务返回值不符：%+v", res)
	}
	if err := s.CallService(t.Context(), "caller-a", who, "missing", nil, &res); !errors.Is(err, plugin.ErrServiceUnavailable) {
		t.Fatalf("未知方法应返回 ErrServiceUnavailable，实际为：%v", err)
	}
}

// 导入在返回以后继续，写的仍是本人的数据，做完就收回；数据来源的检查能直接执行。
func TestBackground(t *testing.T) {
	var host *plugin.Host
	done := make(chan context.Context, 1)
	p := &plugin.Plugin{
		Init: func(_ context.Context, h *plugin.Host, _ plugin.InitializeParams) error { host = h; return nil },
		Commands: []plugin.Command{{CommandInfo: plugin.CommandInfo{Name: "import"}, Run: func(ctx context.Context, _ string, _ plugin.Scope) (plugin.Result, error) {
			return plugin.Result{Text: "开始导入"}, host.Background(ctx, func(ctx context.Context) {
				if err := watched.Put(ctx, host, "frieren", 5); err != nil {
					t.Error(err)
				}
				done <- ctx
			})
		}}},
		Health: func(context.Context) []plugin.Health { return []plugin.Health{{Name: "来源", OK: true}} },
	}
	s := plugintest.Start(t, p, plugintest.Options{Users: true})
	if out, err := s.Command(t.Context(), plugin.Scope{SiteID: "site", Speaker: "user:alice"}, "import", ""); err != nil || out.Text != "开始导入" {
		t.Fatal(out, err)
	}
	ctx := <-done
	list, _, err := watched.All(t.Context(), host, "")
	if err != nil || len(list) != 1 || list[0].Owner.ID != "user:alice" {
		t.Error(list, err)
	}
	<-ctx.Done()
	if out, err := s.Health(t.Context()); err != nil || len(out) != 1 || !out[0].OK || !s.Capabilities.Health {
		t.Error(out, err)
	}
}
