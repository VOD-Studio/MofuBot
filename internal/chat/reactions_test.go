package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/broker"
	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/protocol"
)

func TestReceiveReactionRecordsAndRemovesSilently(t *testing.T) {
	svc := &Service{}
	current := &site.Site{ID: "site_1"}
	now := time.Now().UTC()

	err := svc.ReceiveReaction(t.Context(), current, protocol.ChatReactionEvent{
		EventID:     "ev_1",
		RoomID:      "room_1",
		MessageID:   "msg_1",
		MessageText: "晚安早点睡",
		Emoji:       "👍",
		ActorUserID: "u1",
		ActorName:   "阿禾",
		OccurredAt:  now,
	})
	if err != nil {
		t.Fatalf("ReceiveReaction add failed: %v", err)
	}
	// 相同 event_id 去重，不重复追加。
	err = svc.ReceiveReaction(t.Context(), current, protocol.ChatReactionEvent{
		EventID:     "ev_1",
		RoomID:      "room_1",
		MessageID:   "msg_1",
		MessageText: "晚安早点睡",
		Emoji:       "👍",
		ActorUserID: "u1",
		ActorName:   "阿禾",
		OccurredAt:  now,
	})
	if err != nil {
		t.Fatalf("ReceiveReaction dup failed: %v", err)
	}

	l := svc.live(current.ID, "room_1")
	note := svc.recentReactionsNote(l, now.Add(time.Minute))
	if !strings.Contains(note, "阿禾 给「晚安早点睡」点了 👍") {
		t.Fatalf("expected reaction summary note, got %q", note)
	}
	if strings.Count(note, "阿禾") != 1 {
		t.Fatalf("expected deduplicated note, got %q", note)
	}

	// 取消表情回应后从短期上下文移除。
	err = svc.ReceiveReaction(t.Context(), current, protocol.ChatReactionEvent{
		EventID:     "ev_2",
		RoomID:      "room_1",
		MessageID:   "msg_1",
		Emoji:       "👍",
		ActorUserID: "u1",
		Removed:     true,
		OccurredAt:  now.Add(2 * time.Minute),
	})
	if err != nil {
		t.Fatalf("ReceiveReaction remove failed: %v", err)
	}
	if got := svc.recentReactionsNote(l, now.Add(3*time.Minute)); got != "" {
		t.Fatalf("expected empty note after removal, got %q", got)
	}
}

func TestDeliverAllowsSilentReactionOnly(t *testing.T) {
	b := broker.New(nil, func() string { return "ev_1" })
	svc := &Service{Broker: b}

	pollCh := make(chan []protocol.Event, 1)
	go func() {
		pollCh <- b.Poll(context.Background(), "site_1", 2*time.Second, 10)
	}()
	// 等 Poll 挂起，确保 Broker 视为在线。
	deadline := time.Now().Add(time.Second)
	for !b.Online("site_1") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	said := assistant.Spoken{
		Text: silence,
		Reactions: []protocol.ChatReaction{
			{MessageID: "msg_42", Emoji: "❤️"},
		},
	}
	outcome, err := svc.deliver(t.Context(), "site_1", Room{ID: "room_1"}, settings.Chat{}, transcript{}, said, overheard, 1, 0, nil, "", nil)
	if err != nil || outcome != spoke {
		t.Fatalf("expected spoke without error, got %v %v", outcome, err)
	}
	events := <-pollCh
	if len(events) != 1 || events[0].Chat == nil || events[0].Chat.Reaction == nil {
		t.Fatalf("expected 1 reaction chat event, got %+v", events)
	}
	if events[0].Chat.Text != "" {
		t.Fatalf("expected no text when reacting silently, got %q", events[0].Chat.Text)
	}
	if got := events[0].Chat.Reaction; got.MessageID != "msg_42" || got.Emoji != "❤️" || got.Remove {
		t.Fatalf("unexpected reaction payload: %+v", got)
	}
}

func TestResolveMessageRef(t *testing.T) {
	messages := []Message{
		{ID: "m1", Text: "first"},
		{ID: "m2", Text: "second", ReplyTo: "m1"},
	}
	resolve := resolveMessageRef(messages, 2)
	if id, err := resolve("1"); err != nil || id != "m1" {
		t.Fatalf("expected m1, got %q %v", id, err)
	}
	if id, err := resolve("quote"); err != nil || id != "m1" {
		t.Fatalf("expected quote -> m1, got %q %v", id, err)
	}
	if _, err := resolve("99"); err == nil {
		t.Fatalf("expected error for out-of-range index")
	}
}
