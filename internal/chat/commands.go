package chat

import (
	"context"
	"fmt"
	"strings"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/protocol"
)

// Commands 列出一个聊天室里现在能用的命令，供网站在输入框里提示。聊天室不必转交过消息。
func (s *Service) Commands(ctx context.Context, current *site.Site, in protocol.ChatCommandsRequest) ([]protocol.ChatCommand, error) {
	if in.Room.ID == "" || len(in.Room.ID) > 200 || strings.HasPrefix(in.Room.ID, ExternalPrefix) {
		return nil, fmt.Errorf("%w: 聊天室的 id 必须为 1-200 字节，且不能以 %s 开头", ErrInvalid, ExternalPrefix)
	}
	config, _, err := s.profile(ctx, current.ID, in.Room.ID)
	if err != nil {
		return nil, err
	}
	if !config.Chat.Enabled {
		return nil, ErrDisabled
	}
	if in.Room.Comments {
		return []protocol.ChatCommand{}, nil // 评论区不执行命令
	}
	list, err := s.Menu(ctx, current.ID, in, false)
	if err != nil {
		return nil, err
	}
	return appendSiteCommands(list, current.Hello.ChatCommands, in.Room.Direct, in.Admin), nil
}

func appendSiteCommands(base []protocol.ChatCommand, cmds []protocol.SiteCommand, direct, admin bool) []protocol.ChatCommand {
	if len(cmds) == 0 {
		return base
	}
	seen := make(map[string]bool, len(base))
	for _, c := range base {
		seen[strings.ToLower(c.Name)] = true
	}
	out := base
	for _, sc := range cmds {
		if sc.DirectOnly && !direct {
			continue
		}
		if sc.Admin && !admin {
			continue
		}
		key := strings.ToLower(sc.Name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, protocol.ChatCommand{
			Name:            sc.Name,
			Aliases:         sc.Aliases,
			Description:     sc.Description,
			Locales:         sc.Locales,
			Admin:           sc.Admin,
			RequiresMention: sc.RequiresMention && !direct,
		})
	}
	return out
}

func siteHelpCommands(cmds []protocol.SiteCommand, direct, admin bool) []assistant.Command {
	var out []assistant.Command
	for _, sc := range cmds {
		if (sc.DirectOnly && !direct) || (sc.Admin && !admin) {
			continue
		}
		out = append(out, assistant.Command{
			Name:        sc.Name,
			Aliases:     sc.Aliases,
			Description: sc.Description,
			Locales:     sc.Locales,
			Admin:       sc.Admin,
			Mention:     sc.RequiresMention && !direct,
		})
	}
	return out
}

func roomControls(scope assistant.Scope) []assistant.Command {
	list := controls[:len(controls):len(controls)]
	if scope.Admin && !scope.Direct && !scope.Comments && !strings.HasPrefix(scope.RoomID, ExternalPrefix) {
		list = append(list, assistant.Command{
			Name: "teach", Admin: true, Mention: true, Description: "教它怎么说话，写“本群”或“人设”再写内容，后台通过后生效",
			Locales: map[string]string{"en": "Suggest a style rule: 本群 (this room) or 人设 (this persona), then the rule. Requires review.", "ja": "「本群」（この部屋）か「人设」（このキャラ）の後に話し方を書きます。承認後に有効になります。"},
		})
	}
	return list
}

// Menu 与 Commands 相同，但不检查聊天室，其他平台用它注册自己的命令菜单。
func (s *Service) Menu(ctx context.Context, siteID string, in protocol.ChatCommandsRequest, managers bool) ([]protocol.ChatCommand, error) {
	_, p, err := s.profile(ctx, siteID, in.Room.ID)
	if err != nil {
		return nil, err
	}
	out := []protocol.ChatCommand{}
	scope := assistant.Scope{
		SiteID: siteID, Owner: "room:" + in.Room.ID, Persona: p, Room: true, RoomID: in.Room.ID,
		Admin: in.Admin, Direct: in.Room.Direct, Comments: in.Room.Comments,
	}
	list := roomControls(scope)
	// 平台上的绑定命令由平台一侧列出。
	if in.Room.Direct && s.Outlet != nil && !strings.HasPrefix(in.Room.ID, ExternalPrefix) {
		linkable, err := s.Outlet.Linkable(ctx, siteID)
		if err != nil {
			return nil, err
		}
		if linkable {
			list = append(list, assistant.Command{Name: "bind", Aliases: []string{"绑定"}, Description: "绑定你在其他聊天平台上的账号", Locales: map[string]string{"en": "Link your account on another chat app", "ja": "ほかのチャットアプリのアカウントと連携します"}})
		}
	}
	// 同名时 controls 先执行，与 Receive 的顺序一致。
	list = append(list, s.Assistant.Commands(ctx, scope)...)
	seen := map[string]bool{}
	for _, c := range list {
		// 群管命令默认不放进点选即发送的菜单。两个约定入口只打开面板，不代表获得操作权限。
		entry := in.Room.Direct && c.Name == "appeal" || managers && !in.Room.Direct && c.Name == "moderation"
		if seen[c.Name] || c.Manual && !entry {
			continue
		}
		seen[c.Name] = true
		out = append(out, protocol.ChatCommand{Name: c.Name, Aliases: c.Aliases, Description: c.Description, Locales: c.Locales, Source: c.Source, Admin: c.Admin, RequiresMention: c.Mention && !in.Room.Direct})
	}
	return out, nil
}
