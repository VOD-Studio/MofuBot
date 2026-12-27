package portal

import (
	"context"
	"log/slog"
	"strings"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/plugin"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

// Tools 实现 assistant.Extension。
func (*Service) Tools(context.Context, assistant.Scope) []assistant.Tool { return nil }

// Context 实现 assistant.Extension。
func (*Service) Context(context.Context, assistant.Scope) string { return "" }

// After 实现 assistant.Extension。
func (*Service) After(context.Context, assistant.Scope, string) {}

// Commands 实现 assistant.Commander。有能打开的应用时，/apps 列出它们。
func (s *Service) Commands(ctx context.Context, scope assistant.Scope) []assistant.Command {
	apps := s.apps(ctx, scope)
	if len(apps) == 0 {
		return nil
	}
	return []assistant.Command{{
		Name: "apps", Aliases: []string{"应用"}, Description: "看看这里有哪些应用",
		Locales: map[string]string{"en": "See the apps you can open here", "ja": "ここで開けるアプリを見ます"},
		Run: func(ctx context.Context, _ string) (string, error) {
			who := plugin.ScopeOf(scope)
			lines := []string{}
			for _, a := range apps {
				address, err := s.Link(ctx, a.Plugin, a.UIInfo, sdk.Route{Path: "/"}, who, false)
				if err != nil {
					slog.Info("没有给出应用的网址", "plugin", a.Plugin, "error", err)
					continue
				}
				title := a.Title
				if zh := a.Locales["zh"]; zh != "" {
					title = zh
				}
				lines = append(lines, title+"："+address)
			}
			if len(lines) == 0 {
				return "这里还打不开应用", nil
			}
			return strings.Join(lines, "\n"), nil
		},
	}}
}

// apps 列出在这里能打开的应用。群里只列聊天室的，个人的发到群里没有意义；私聊时都列出。
func (s *Service) apps(ctx context.Context, scope assistant.Scope) []plugin.Entry {
	v := sdk.Viewer{SiteID: scope.SiteID, UserID: scope.Owner, Admin: scope.Admin, RoomID: scope.RoomID}
	audiences := []string{sdk.ForUser, sdk.ForSite}
	switch {
	case !scope.Room:
		if scope.Identity == nil {
			return nil
		}
	case scope.RoomID == "":
		return nil
	default:
		direct, err := s.Platforms.Direct(ctx, scope.SiteID, scope.RoomID)
		if err != nil {
			return nil
		}
		if v.UserID = scope.Speaker.ID; !direct {
			audiences = []string{sdk.ForRoom}
		}
	}
	out := []plugin.Entry{}
	for _, v.Audience = range audiences {
		for _, e := range s.Plugins.Entries(v) {
			if e.At == sdk.AtApp {
				out = append(out, e)
			}
		}
	}
	return out
}
