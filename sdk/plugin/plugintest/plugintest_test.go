package plugintest_test

import (
	"context"
	"errors"
	"strings"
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

// 定时检查全部用户，提醒该看的人；导入在返回以后继续，写的仍是本人的数据。
func TestTasks(t *testing.T) {
	var host *plugin.Host
	done := make(chan struct{})
	p := &plugin.Plugin{
		Init: func(_ context.Context, h *plugin.Host, _ plugin.InitializeParams) error { host = h; return nil },
		Commands: []plugin.Command{{CommandInfo: plugin.CommandInfo{Name: "import"}, Run: func(ctx context.Context, _ string, _ plugin.Scope) (plugin.Result, error) {
			return plugin.Result{Text: "开始导入"}, host.Background(ctx, func(ctx context.Context) {
				defer close(done)
				if err := watched.Put(ctx, host, "frieren", 5); err != nil {
					t.Error(err)
				}
			})
		}}},
		Schedules: []plugin.Schedule{{ScheduleInfo: plugin.ScheduleInfo{ID: "remind", Every: 10}, Run: func(ctx context.Context) error {
			list, _, err := watched.All(ctx, host, "")
			for _, e := range list {
				_, err = host.Notify(ctx, plugin.NotifyParams{StorageRef: plugin.StorageRef{Scope: plugin.PerUser, Owner: &e.Owner}, Text: "更新了"})
			}
			return err
		}}},
		OnMessage: func(ctx context.Context, s plugin.Scope, id string) error {
			_, err := host.Notify(ctx, plugin.NotifyParams{StorageRef: plugin.StorageRef{Scope: plugin.PerRoom}, Text: s.Text + id})
			return err
		},
		Health: func(context.Context) []plugin.Health { return []plugin.Health{{Name: "来源", OK: true}} },
	}
	var sent []string
	s := plugintest.Start(t, p, plugintest.Options{Users: true, Notify: func(n plugin.NotifyParams) plugin.NotifyResult {
		sent = append(sent, n.Owner.ID+" "+n.Text)
		return plugin.NotifyResult{Sent: true}
	}})
	if out, err := s.Command(t.Context(), plugin.Scope{SiteID: "site", Speaker: "user:alice"}, "import", ""); err != nil || out.Text != "开始导入" {
		t.Fatal(out, err)
	}
	<-done
	if err := s.Schedule(t.Context(), "remind"); err != nil {
		t.Fatal(err)
	}
	if err := s.Message(t.Context(), plugin.Scope{SiteID: "site", Room: true, Owner: "room:r1", Speaker: "user:bob", Text: "早"}, "m1"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sent, "|"); got != "user:alice 更新了|room:r1 早m1" {
		t.Error(got)
	}
	if out, err := s.Health(t.Context()); err != nil || len(out) != 1 || !out[0].OK {
		t.Error(out, err)
	}
	if c := s.Capabilities; len(c.Schedules) != 1 || len(c.Events) != 1 || !c.Health {
		t.Errorf("%+v", c)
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
