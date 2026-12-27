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
	return s.Menu(ctx, current.ID, in)
}

// Menu 与 Commands 相同，但不检查聊天室，其他平台用它注册自己的命令菜单。
func (s *Service) Menu(ctx context.Context, siteID string, in protocol.ChatCommandsRequest) ([]protocol.ChatCommand, error) {
	_, p, err := s.profile(ctx, siteID, in.Room.ID)
	if err != nil {
		return nil, err
	}
	out := []protocol.ChatCommand{}
	list := controls
	// 网站上拿验证码的命令，平台上的绑定命令要带着验证码，不列出来。
	if in.Room.Direct && s.Outlet != nil && !strings.HasPrefix(in.Room.ID, ExternalPrefix) {
		linkable, err := s.Outlet.Linkable(ctx, siteID)
		if err != nil {
			return nil, err
		}
		if linkable {
			list = append(list[:len(list):len(list)], assistant.Command{Name: "bind", Aliases: []string{"绑定"}, Description: "绑定你在其他聊天平台上的账号", Locales: map[string]string{"en": "Link your account on another chat app", "ja": "ほかのチャットアプリのアカウントと連携します"}})
		}
	}
	// 同名时 controls 先执行，与 Receive 的顺序一致。
	list = append(list[:len(list):len(list)], s.Assistant.Commands(ctx, assistant.Scope{SiteID: siteID, Owner: "room:" + in.Room.ID, Persona: p, Room: true, RoomID: in.Room.ID, Admin: in.Admin})...)
	seen := map[string]bool{}
	for _, c := range list {
		if seen[c.Name] {
			continue
		}
		seen[c.Name] = true
		out = append(out, protocol.ChatCommand{Name: c.Name, Aliases: c.Aliases, Description: c.Description, Locales: c.Locales, Source: c.Source, Admin: c.Admin, RequiresMention: c.Mention && !in.Room.Direct})
	}
	return out, nil
}
