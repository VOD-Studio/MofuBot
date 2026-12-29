package chat

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/VOD-Studio/mofubot/internal/broker"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/protocol"
)

// matchSiteCommand 按名称或别名（不区分大小写）查找网站声明的斜杠命令。
func matchSiteCommand(cmds []protocol.SiteCommand, name string) (protocol.SiteCommand, bool) {
	for _, c := range cmds {
		if strings.EqualFold(c.Name, name) {
			return c, true
		}
		for _, alias := range c.Aliases {
			if strings.EqualFold(alias, name) {
				return c, true
			}
		}
	}
	return protocol.SiteCommand{}, false
}

// siteCommand 拦截网站声明的斜杠命令，不经对话模型直接派发给网站执行，确保不影响人设对话。
func (s *Service) siteCommand(ctx context.Context, current *site.Site, room Room, m protocol.ChatMessage) bool {
	if len(current.Hello.ChatCommands) == 0 || strings.HasPrefix(room.ID, ExternalPrefix) {
		return false
	}
	match := extensionCommand.FindStringSubmatch(strings.TrimSpace(m.Text))
	if match == nil {
		return false
	}
	sc, ok := matchSiteCommand(current.Hello.ChatCommands, match[1])
	if !ok {
		return false
	}
	if sc.DirectOnly && !room.Direct {
		return false
	}
	if !room.Direct && sc.RequiresMention && !m.Mentioned {
		return false
	}
	if sc.Admin && !m.Sender.Admin {
		s.send(current.ID, protocol.ChatOutgoing{RoomID: room.ID, Text: "只有网站管理员可以使用这个命令", ReplyTo: m.ID})
		return true
	}
	if s.Broker == nil || !s.Broker.Online(current.ID) {
		return false
	}
	args, _ := json.Marshal(map[string]string{"args": strings.TrimSpace(match[2])})
	s.wg.Go(func() {
		runCtx, cancel := context.WithTimeout(context.Background(), speakTimeout)
		defer cancel()
		idle := s.typing(runCtx, current.ID, room.ID)
		res, err := s.Broker.Do(runCtx, broker.Request{
			SiteID:    current.ID,
			Function:  protocol.Function{Name: protocol.SiteCommandPrefix + sc.Name, Title: "/" + sc.Name, Risk: protocol.RiskWrite},
			Arguments: args,
			Asker:     &protocol.ChatAsker{RoomID: room.ID, MessageID: m.ID},
			Person:    m.Sender.Name,
		})
		idle()
		if err != nil {
			slog.Warn("执行网站斜杠命令失败", "site", current.ID, "command", sc.Name, "error", err)
			s.send(current.ID, protocol.ChatOutgoing{RoomID: room.ID, Text: "命令没有执行成功，请稍后再试", ReplyTo: m.ID})
			return
		}
		if res == nil {
			return
		}
		switch res.Status {
		case protocol.ResultOK:
			var payload struct {
				Reply string `json:"reply"`
			}
			if len(res.Content) > 0 && json.Unmarshal(res.Content, &payload) == nil && strings.TrimSpace(payload.Reply) != "" {
				s.send(current.ID, protocol.ChatOutgoing{RoomID: room.ID, Text: strings.TrimSpace(payload.Reply), ReplyTo: m.ID})
			}
		case protocol.ResultConfirmation:
			// 网站已直接在聊天中发送交互式卡片，不再额外经模型回复。
		case protocol.ResultError:
			msg := "命令没有执行成功"
			if res.Error != nil && strings.TrimSpace(res.Error.Message) != "" {
				msg = strings.TrimSpace(res.Error.Message)
			}
			s.send(current.ID, protocol.ChatOutgoing{RoomID: room.ID, Text: msg, ReplyTo: m.ID})
		}
	})
	return true
}
