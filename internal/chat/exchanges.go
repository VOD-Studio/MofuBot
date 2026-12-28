package chat

import (
	"slices"
	"strings"

	"github.com/VOD-Studio/mofubot/internal/settings"
)

// exchange 只留当前记录里的序号，不重复摘录聊天内容。
type exchange struct{ ask, reply int }

// exchanges 找出这次回应的人确实和本角色说过的来回。target 和引用一样从 1 开始，
// 可能不是最后一条。只认明确的回复，或本人直接找它后紧跟着的答话。
func (t transcript) exchanges(target int, personaID string, config settings.Settings, remember bool) []exchange {
	to := t.messages[target-1]
	if to.Sender.Self || to.Sender.Automated || to.Sender.ID == "" || strings.HasPrefix(to.Text, forwardedMark) {
		return nil
	}
	// 试聊的消息没有入库序号，只在这份草稿内部配对。不能和恰好同名同号的群友相认。
	trial := to.Seq == 0
	if !trial && (!config.Memory || !remember || personaID == "") {
		return nil
	}
	var pairs []exchange
	for i, reply := range t.messages[:target-1] {
		if !reply.Sender.Self || reply.Text == "" || reply.SentAt.Before(t.since) || (reply.Seq == 0) != trial {
			continue
		}
		ask := i
		if reply.ReplyTo != "" {
			ask = t.index[reply.ReplyTo]
		} else if reply.Quote != "" {
			continue
		}
		if ask == 0 || ask > i {
			continue
		}
		m := t.messages[ask-1]
		if m.Sender.Self || m.Sender.Automated || m.Sender.ID != to.Sender.ID || m.SentAt.Before(t.since) ||
			(m.Seq == 0) != trial || (!trial && m.addressedPersona != personaID) || m.Text == "" ||
			strings.HasPrefix(m.Text, forwardedMark) || settings.Blocked(m.Text, config.Chat.BlockedWords) {
			continue
		}
		// 分条回复同一句只算一次。
		if !slices.ContainsFunc(pairs, func(p exchange) bool { return p.ask == ask }) {
			pairs = append(pairs, exchange{ask: ask, reply: i + 1})
		}
	}
	return pairs
}
