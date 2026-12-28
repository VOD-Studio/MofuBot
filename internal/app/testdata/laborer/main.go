// 测试用插件，用来检查返回以后继续做的事、数据来源的检查和内存上限。
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func main() {
	var (
		host   *plugin.Host
		eaten  []byte
		drafts = plugin.Collection[string]{Name: "drafts", Scope: plugin.PerUser}
	)
	command := func(name string, run func(ctx context.Context, args string) (string, error)) plugin.Command {
		return plugin.Command{CommandInfo: plugin.CommandInfo{Name: name, Description: name}, Run: func(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
			text, err := run(ctx, args)
			return plugin.Result{Text: text}, err
		}}
	}
	(&plugin.Plugin{
		Init: func(_ context.Context, h *plugin.Host, _ plugin.InitializeParams) error { host = h; return nil },
		Health: func(context.Context) []plugin.Health {
			return []plugin.Health{{Name: "好的来源", OK: true}, {Name: "坏的来源", Note: "连不上"}}
		},
		Commands: []plugin.Command{
			command("later", func(ctx context.Context, _ string) (string, error) {
				return "开始做", host.Background(ctx, func(ctx context.Context) {
					time.Sleep(100 * time.Millisecond)
					out, err := host.NotifySend(ctx, plugin.NotifySendParams{IdempotencyKey: "later", Text: "做好了"})
					_ = drafts.Put(ctx, host, "mine", fmt.Sprint("做好了 ", out.Sent, " ", err))
				})
			}),
			command("draft", func(ctx context.Context, _ string) (string, error) {
				v, _, err := drafts.Get(ctx, host, "mine")
				return "草稿 " + v, err
			}),
			command("eat", func(context.Context, string) (string, error) {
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
