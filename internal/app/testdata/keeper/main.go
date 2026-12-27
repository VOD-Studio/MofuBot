// 测试用插件，用来检查保存数据、权限和换版本。安装包里的 mode 决定它怎么出错。
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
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
	(&plugin.Plugin{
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
