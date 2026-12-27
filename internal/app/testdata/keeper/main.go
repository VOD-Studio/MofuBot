// 测试用插件，用来检查保存数据、权限和换版本。安装包里的 mode 决定它怎么出错。
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

func main() {
	raw, _ := os.ReadFile("mode")
	mode := string(raw)
	var (
		host    *plugin.Host
		granted []string
		stale   context.Context
		notes   = plugin.Collection[string]{Name: "notes", Scope: plugin.PerUser}
		board   = plugin.Collection[string]{Name: "board", Scope: plugin.PerRoom}
	)
	say := func(text string, err error) (plugin.Result, error) { return plugin.Result{Text: text}, err }
	var (
		mu   sync.Mutex
		acts int
	)
	screen := func(ctx context.Context, r plugin.UIRequest) (ui.View, error) {
		v, _, err := notes.Get(ctx, host, "mine")
		return ui.View{Title: r.Viewer.Name, Children: ui.Nodes{
			ui.Text{ID: "note", Text: v}, ui.Text{Text: r.Route.Path + " " + r.Param("day", "今天") + " " + r.Viewer.UserID},
			ui.Button{ID: "add", Label: "加一句", Action: ui.Action{Do: "add"}},
		}}, err
	}
	(&plugin.Plugin{
		UI: []plugin.UIHandler{
			{ID: "home", Open: func(ctx context.Context, r plugin.UIRequest) (ui.View, error) {
				switch r.Route.Path {
				case "/broken":
					return ui.View{Children: ui.Nodes{ui.Button{Label: "没有 id"}}}, nil
				case "/pictures":
					return ui.View{Children: ui.Nodes{ui.Stack{Children: ui.Nodes{ui.Image{Src: "asset:art/cat.png"}, ui.Image{Src: "asset:plugin.json"}, ui.Markdown{Text: "看 ![猫](asset:art/cat.png)"}}}}}, nil
				case "/slow":
					_ = os.WriteFile("slow", nil, 0o600)
					<-ctx.Done()
					return ui.View{}, os.WriteFile("canceled", nil, 0o600)
				}
				return screen(ctx, r)
			}, Act: func(ctx context.Context, r plugin.UIRequest) (ui.Reply, error) {
				mu.Lock()
				acts++
				n := acts
				mu.Unlock()
				switch r.Action {
				case "add":
					text, _ := r.Form["text"].(string)
					if text == "" {
						return ui.Reply{}, errors.New("先写点什么")
					}
					err := notes.Update(ctx, host, "mine", func(v *string) error { *v += text; return nil })
					return ui.Reply{Toast: &ui.Toast{Text: fmt.Sprint("第 ", n, " 次")}, Reload: true}, err
				case "upload":
					f := r.File("picture")
					if f == nil {
						return ui.Reply{}, errors.New("没有收到文件")
					}
					raw, err := os.ReadFile(f.Path)
					return ui.Reply{Toast: &ui.Toast{Text: f.Name + " " + string(raw)}}, err
				case "push":
					who := plugin.UIPushParams{UI: "home", SiteID: r.Viewer.SiteID, UserID: r.Viewer.UserID, Ops: []ui.Op{{Op: ui.Remove, ID: "note"}}}
					if r.Args["everyone"] == true {
						who.UserID = ""
					}
					reached, err := host.Push(ctx, who)
					return ui.Reply{Toast: &ui.Toast{Text: fmt.Sprint("推给 ", reached)}}, err
				}
				return ui.Reply{}, errors.New("没有这个操作")
			}, Close: func(instance string) { _ = os.WriteFile("closed", []byte(instance), 0o600) }},
			{ID: "sources", Open: func(ctx context.Context, r plugin.UIRequest) (ui.View, error) {
				if r.Route.Path == "/peek" {
					return screen(ctx, r)
				}
				return ui.View{Children: ui.Nodes{ui.Text{Text: r.Viewer.Audience + r.Viewer.UserID}}}, nil
			}},
			{ID: "wall", Open: func(ctx context.Context, r plugin.UIRequest) (ui.View, error) {
				v, _, err := board.Get(ctx, host, "top")
				return ui.View{Children: ui.Nodes{ui.Text{Text: fmt.Sprint(r.Viewer.RoomID, " ", r.Viewer.RoomName, " ", r.Viewer.UserID, " ", r.Viewer.Manage, " ", v)}}}, err
			}, Act: func(ctx context.Context, r plugin.UIRequest) (ui.Reply, error) {
				return ui.Reply{Reload: true}, board.Put(ctx, host, "top", fmt.Sprint(r.Form["text"]))
			}},
			{ID: "keep", Act: func(ctx context.Context, r plugin.UIRequest) (ui.Reply, error) {
				mu.Lock()
				acts++
				n := acts
				mu.Unlock()
				err := notes.Put(ctx, host, "mine", r.Context["text"])
				return ui.Reply{Toast: &ui.Toast{Text: fmt.Sprint(r.Action, " ", n)}, To: "/week"}, err
			}},
			{ID: "canvas", Call: func(ctx context.Context, r plugin.AppRequest) (any, error) {
				switch r.Method {
				case "who":
					return map[string]any{"viewer": r.Viewer, "params": r.Params, "cover": "asset:art/cat.png", "list": []string{"remote:https://pics.example/a.png", "asset 不是图片"}}, nil
				case "shout":
					_, err := host.Push(ctx, plugin.UIPushParams{UI: "canvas", SiteID: r.Viewer.SiteID, Event: "shout", Data: map[string]string{"cover": "asset:art/cat.png"}})
					return nil, err
				}
				return nil, errors.New("没有这个方法")
			}},
		},
		Migrate: func(ctx context.Context, h *plugin.Host, from int, _ plugin.InitializeParams) error {
			list, _, err := notes.All(ctx, h, "")
			if err != nil {
				return err
			}
			for _, e := range list {
				if err := notes.PutFor(ctx, h, e.Owner, e.Key, fmt.Sprintf("%s（从 %d 更新）", e.Value, from)); err != nil {
					return err
				}
			}
			if strings.Contains(mode, "bad-migrate") {
				return errors.New("更新到一半出错")
			}
			return nil
		},
		Init: func(_ context.Context, h *plugin.Host, p plugin.InitializeParams) error {
			host, granted = h, p.Granted
			if strings.Contains(mode, "bad-start") {
				return errors.New("起不来")
			}
			return nil
		},
		Commands: []plugin.Command{
			{CommandInfo: plugin.CommandInfo{Name: "note", Description: "记下或查看"}, Run: func(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
				if args != "" {
					return say("好", notes.Update(ctx, host, "mine", func(v *string) error { *v += args; return nil }))
				}
				v, found, err := notes.Get(ctx, host, "mine")
				return say(fmt.Sprintf("%v %s", found, v), err)
			}},
			{CommandInfo: plugin.CommandInfo{Name: "board", Description: "聊天室的"}, Run: func(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
				return say("好", board.Put(ctx, host, "top", args))
			}},
			{CommandInfo: plugin.CommandInfo{Name: "everyone", Description: "所有人的"}, Run: func(ctx context.Context, _ string, _ plugin.Scope) (plugin.Result, error) {
				list, _, err := notes.All(ctx, host, "")
				return say(fmt.Sprint(len(list), granted), err)
			}},
			{CommandInfo: plugin.CommandInfo{Name: "open", Description: "应用的网址"}, Run: func(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
				return say(host.Link(ctx, args, plugin.Route{Path: "/week", Query: map[string]string{"day": "周六"}}))
			}},
			{CommandInfo: plugin.CommandInfo{Name: "forge", Description: "冒充别人"}, Run: func(ctx context.Context, _ string, s plugin.Scope) (plugin.Result, error) {
				return say("写进去了", notes.PutFor(ctx, host, plugin.Owner{SiteID: s.SiteID, ID: "user:alice"}, "mine", "假的"))
			}},
			{CommandInfo: plugin.CommandInfo{Name: "late", Description: "用过期的调用"}, Run: func(ctx context.Context, _ string, _ plugin.Scope) (plugin.Result, error) {
				if stale == nil {
					stale = context.WithoutCancel(ctx)
					return say("记住了", nil)
				}
				_, _, err := notes.Get(stale, host, "mine")
				return say("读到了", err)
			}},
			{CommandInfo: plugin.CommandInfo{Name: "think", Description: "用模型"}, Run: func(ctx context.Context, _ string, s plugin.Scope) (plugin.Result, error) {
				text, err := host.Generate(ctx, plugin.HostGenerateParams{SiteID: s.SiteID, Prompt: "想一想"})
				return say(text, err)
			}},
		},
	}).Serve()
}
