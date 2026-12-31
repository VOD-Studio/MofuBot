package chat

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/protocol"
)

const (
	reactionMemoryTTL = 30 * time.Minute
	reactionMemoryMax = 8
	reactionDedupTTL  = 15 * time.Minute
)

// recentReaction 记录近期有人给 MofuBot 消息点下的表情回应，仅用于补全短期语境。
type recentReaction struct {
	messageID   string
	messageText string
	emoji       string
	actorUserID string
	actorName   string
	at          time.Time
}

// ReceiveReaction 记录聊天室里的消息表情回应变化。
// 默认保持静默，不因单次点赞/表情触发额外发言，只作为短期上下文供后续自然对话参考。
func (s *Service) ReceiveReaction(_ context.Context, current *site.Site, ev protocol.ChatReactionEvent) error {
	ev.RoomID = strings.TrimSpace(ev.RoomID)
	ev.MessageID = strings.TrimSpace(ev.MessageID)
	ev.Emoji = strings.TrimSpace(ev.Emoji)
	ev.ActorUserID = strings.TrimSpace(ev.ActorUserID)
	ev.ActorName = strings.TrimSpace(ev.ActorName)
	ev.EventID = strings.TrimSpace(ev.EventID)
	if ev.RoomID == "" || len(ev.RoomID) > 200 || ev.MessageID == "" || len(ev.MessageID) > 200 {
		return fmt.Errorf("%w: room_id 和 message_id 必须为 1-200 字节", ErrInvalid)
	}
	if strings.HasPrefix(ev.RoomID, ExternalPrefix) {
		return fmt.Errorf("%w: 聊天室编号不能以 %s 开头", ErrInvalid, ExternalPrefix)
	}
	if ev.Emoji == "" || len(ev.Emoji) > protocol.MaxEmojiBytes || ev.ActorUserID == "" || len(ev.ActorUserID) > 200 {
		return fmt.Errorf("%w: emoji 和 actor_user_id 必填", ErrInvalid)
	}
	now := time.Now().UTC()
	if ev.EventID != "" && s.isDuplicateReactionEvent(current.ID+"|rx|"+ev.EventID, now) {
		return nil
	}
	at := ev.OccurredAt
	if at.IsZero() {
		at = now
	}

	l := s.live(current.ID, ev.RoomID)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reactions = pruneRecentReactions(l.reactions, now)
	if ev.Removed {
		l.reactions = slices.DeleteFunc(l.reactions, func(r recentReaction) bool {
			return r.messageID == ev.MessageID && r.emoji == ev.Emoji && r.actorUserID == ev.ActorUserID
		})
		return nil
	}
	// 相同操作人给同一条消息重复点同一个表情只保留最新时间。
	l.reactions = slices.DeleteFunc(l.reactions, func(r recentReaction) bool {
		return r.messageID == ev.MessageID && r.emoji == ev.Emoji && r.actorUserID == ev.ActorUserID
	})
	l.reactions = append(l.reactions, recentReaction{
		messageID:   ev.MessageID,
		messageText: clip(strings.TrimSpace(ev.MessageText), 40),
		emoji:       ev.Emoji,
		actorUserID: ev.ActorUserID,
		actorName:   clip(ev.ActorName, 40),
		at:          at,
	})
	if len(l.reactions) > reactionMemoryMax {
		l.reactions = slices.Clone(l.reactions[len(l.reactions)-reactionMemoryMax:])
	}
	return nil
}

func (s *Service) isDuplicateReactionEvent(key string, now time.Time) bool {
	s.tasksMu.Lock()
	defer s.tasksMu.Unlock()
	if s.seenEvents == nil {
		s.seenEvents = map[string]time.Time{}
	}
	for k, seenAt := range s.seenEvents {
		if now.Sub(seenAt) > reactionDedupTTL {
			delete(s.seenEvents, k)
		}
	}
	if _, exists := s.seenEvents[key]; exists {
		return true
	}
	s.seenEvents[key] = now
	return false
}

func pruneRecentReactions(list []recentReaction, now time.Time) []recentReaction {
	if len(list) == 0 {
		return nil
	}
	cutoff := now.Add(-reactionMemoryTTL)
	return slices.DeleteFunc(list, func(r recentReaction) bool {
		return r.at.Before(cutoff)
	})
}

func (s *Service) recentReactionsNote(l *live, now time.Time) string {
	l.mu.Lock()
	l.reactions = pruneRecentReactions(l.reactions, now)
	list := slices.Clone(l.reactions)
	l.mu.Unlock()
	if len(list) == 0 {
		return ""
	}
	parts := make([]string, 0, len(list))
	for _, r := range list {
		who := r.actorName
		if who == "" {
			who = "群友"
		}
		if r.messageText != "" {
			parts = append(parts, fmt.Sprintf("%s 给「%s」点了 %s", who, r.messageText, r.emoji))
		} else {
			parts = append(parts, fmt.Sprintf("%s 给你的消息点了 %s", who, r.emoji))
		}
	}
	return "近期有人给你的发言点了表情回应：" + strings.Join(parts, "；") + "。仅供了解当下气氛，无需专门回复或致谢这些表情回应。"
}

// react 不说话，只给一条消息点表情。没有说话，所以不算接过话，返回 passed。
func (s *Service) react(siteID string, l *live, roomID, messageID string, d decision, reasons []assistant.DecisionReason, now time.Time) outcome {
	l.mu.Lock()
	again := l.reactedTo == messageID
	l.mu.Unlock()
	if again {
		l.look(Look{At: now, Why: clip(d.Why, 40), Reasons: reasons})
		return passed
	}
	if !s.send(siteID, protocol.ChatOutgoing{RoomID: roomID, Reaction: &protocol.ChatReaction{MessageID: messageID, Emoji: d.Emoji}}) {
		return away
	}
	l.mu.Lock()
	l.reactedAt, l.reactedTo = now, messageID
	l.mu.Unlock()
	l.look(Look{At: now, Why: "点了 " + d.Emoji + "：" + clip(d.Why, 30), Reasons: reasons})
	return passed
}

// resolveMessageRef 把模型提供的消息序号（或 quote）换算成真实消息 ID。
func resolveMessageRef(messages []Message, target int) func(string) (string, error) {
	return func(ref string) (string, error) {
		text := strings.Trim(strings.TrimSpace(ref), "\" []")
		if text == "" {
			return "", &assistant.ToolError{Status: "error", Message: "请提供要回应的消息序号"}
		}
		if text == quotedWord {
			if target >= 1 && target <= len(messages) && messages[target-1].ReplyTo != "" {
				return messages[target-1].ReplyTo, nil
			}
			return "", &assistant.ToolError{Status: "error", Message: "对方没有引用消息，请填聊天记录里的序号"}
		}
		if n, err := strconv.Atoi(text); err == nil {
			if n >= 1 && n <= len(messages) {
				return messages[n-1].ID, nil
			}
			return "", &assistant.ToolError{Status: "error", Message: "消息要填聊天记录里的序号，没有第 " + clip(text, 20) + " 条"}
		}
		for _, m := range messages {
			if m.ID == text {
				return m.ID, nil
			}
		}
		return "", &assistant.ToolError{Status: "error", Message: "消息要填聊天记录里的序号，没有第 " + clip(text, 20) + " 条"}
	}
}
