// 测试用插件，用来检查定时、通知、群消息和返回以后继续做的事。
package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

func main() {
	var (
		host   *plugin.Host
		eaten  []byte
		runs   = plugin.Collection[int]{Name: "runs", Scope: plugin.PerPlugin}
		lines  = plugin.Collection[string]{Name: "lines", Scope: plugin.PerRoom}
		drafts = plugin.Collection[string]{Name: "drafts", Scope: plugin.PerUser}
	)
	command := func(name string, run func(ctx context.Context, args string, s plugin.Scope) (string, error)) plugin.Command {
		return plugin.Command{CommandInfo: plugin.CommandInfo{Name: name, Description: name}, Run: func(ctx context.Context, args string, s plugin.Scope) (plugin.Result, error) {
			text, err := run(ctx, args, s)
			return plugin.Result{Text: text}, err
		}}
	}
	(&plugin.Plugin{
		Init: func(_ context.Context, h *plugin.Host, _ plugin.InitializeParams) error { host = h; return nil },
		UI: []plugin.UIHandler{{ID: "home", Open: func(context.Context, plugin.UIRequest) (ui.View, error) {
			return ui.View{Children: ui.Nodes{ui.Text{Text: "home"}}}, nil
		}}},
		Schedules: []plugin.Schedule{{ScheduleInfo: plugin.ScheduleInfo{ID: "tick", Every: 60}, Run: func(ctx context.Context) error {
			return runs.Update(ctx, host, "tick", func(n *int) error { *n++; return nil })
		}}},
		OnMessage: func(ctx context.Context, s plugin.Scope, id string) error {
			return lines.Update(ctx, host, "all", func(v *string) error { *v += s.UserName + "：" + s.Text + "|"; return nil })
		},
		Health: func(context.Context) []plugin.Health {
			return []plugin.Health{{Name: "好的来源", OK: true}, {Name: "坏的来源", Note: "连不上"}}
		},
		Commands: []plugin.Command{
			command("runs", func(ctx context.Context, _ string, _ plugin.Scope) (string, error) {
				n, _, err := runs.Get(ctx, host, "tick")
				return fmt.Sprint("执行过 ", n, " 次"), err
			}),
			command("lines", func(ctx context.Context, _ string, _ plugin.Scope) (string, error) {
				v, _, err := lines.Get(ctx, host, "all")
				return "听到 " + v, err
			}),
			command("tell", func(ctx context.Context, args string, _ plugin.Scope) (string, error) {
				p := plugin.NotifyParams{StorageRef: plugin.StorageRef{Scope: plugin.PerUser}, Text: "该看了", UI: "home", Route: plugin.Route{Path: "/week"}}
				if scope, owner, ok := strings.Cut(args, " "); ok {
					p.Scope = scope
					p.Owner = &plugin.Owner{}
					p.Owner.SiteID, p.Owner.ID, _ = strings.Cut(owner, " ")
				} else if args == "room" {
					p.Scope, p.UI = plugin.PerRoom, ""
				}
				out, err := host.Notify(ctx, p)
				return strings.TrimSpace(fmt.Sprintf("结果 %v %s", out.Sent, out.Reason)), err
			}),
			command("later", func(ctx context.Context, _ string, _ plugin.Scope) (string, error) {
				err := host.Background(ctx, func(ctx context.Context) {
					time.Sleep(100 * time.Millisecond)
					_ = drafts.Put(ctx, host, "mine", "做好了")
				})
				return "开始做", err
			}),
			command("draft", func(ctx context.Context, _ string, _ plugin.Scope) (string, error) {
				v, _, err := drafts.Get(ctx, host, "mine")
				return "草稿 " + v, err
			}),
			command("eat", func(context.Context, string, plugin.Scope) (string, error) {
				eaten = make([]byte, 200<<20)
				for i := range eaten {
					eaten[i] = 1
				}
				time.Sleep(time.Minute)
				return fmt.Sprint(len(eaten)), nil
			}),
		},
	}).Serve()
}
