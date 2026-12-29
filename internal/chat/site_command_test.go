package chat

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/broker"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
)

func TestAppendSiteCommandsFiltersByDirectAndAdmin(t *testing.T) {
	cmds := []protocol.SiteCommand{
		{Name: "send", Aliases: []string{"发消息"}, Description: "向群发送消息", DirectOnly: true},
		{Name: "audit", Description: "查看审计", DirectOnly: true, Admin: true},
		{Name: "ping", Description: "测试", RequiresMention: true},
	}
	base := []protocol.ChatCommand{{Name: "quiet", Description: "安静"}}

	dmUser := appendSiteCommands(base, cmds, true, false)
	if len(dmUser) != 3 {
		t.Fatalf("expected 3 commands for dm non-admin, got %d: %+v", len(dmUser), dmUser)
	}
	if dmUser[1].Name != "send" || dmUser[1].RequiresMention {
		t.Fatalf("unexpected send command: %+v", dmUser[1])
	}
	if dmUser[2].Name != "ping" || dmUser[2].RequiresMention {
		t.Fatalf("direct chat should not require mention: %+v", dmUser[2])
	}

	dmAdmin := appendSiteCommands(base, cmds, true, true)
	if len(dmAdmin) != 4 {
		t.Fatalf("expected 4 commands for dm admin, got %d", len(dmAdmin))
	}

	groupUser := appendSiteCommands(base, cmds, false, true)
	if len(groupUser) != 2 || groupUser[1].Name != "ping" || !groupUser[1].RequiresMention {
		t.Fatalf("group chat should skip direct_only and keep requires_mention: %+v", groupUser)
	}
}

func TestSiteCommandDispatchesDirectlyWithoutLLM(t *testing.T) {
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "mofubot.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	created, _, err := site.NewService(db, nil).Create(context.Background(), "测试站点")
	if err != nil {
		t.Fatalf("create site: %v", err)
	}
	idSeq := 0
	b := broker.New(db, func() string { idSeq++; return "id_" + string(rune('a'+idSeq)) })
	svc := &Service{DB: db, Broker: b}
	current := &site.Site{
		ID: created.ID,
		Hello: protocol.Hello{
			ChatCommands: []protocol.SiteCommand{
				{Name: "send", Aliases: []string{"发消息"}, Description: "向群发送消息", DirectOnly: true},
			},
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 模拟网站长轮询：接到 cmd_send 后回传确定性文本结果，验证 MofuBot 直接回发而不经过 LLM。
	gotCall := make(chan protocol.Call, 1)
	gotReply := make(chan protocol.ChatOutgoing, 2)
	go func() {
		for ctx.Err() == nil {
			events := b.Poll(ctx, current.ID, 50*time.Millisecond, 10)
			for _, ev := range events {
				if ev.Call != nil {
					gotCall <- *ev.Call
					_ = b.Finish(current.ID, ev.Call.ID, protocol.CallResult{
						Status:  protocol.ResultOK,
						Content: json.RawMessage(`{"reply":"已弹出选群卡片"}`),
					})
				}
				if ev.Chat != nil && !ev.Chat.Typing {
					gotReply <- *ev.Chat
				}
			}
		}
	}()

	// 等轮询就绪使站点在线。
	deadline := time.Now().Add(time.Second)
	for !b.Online(current.ID) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	room := Room{ID: "dm_1", Name: "阿禾", Direct: true}
	msg := protocol.ChatMessage{
		ID:     "m_1",
		Sender: protocol.ChatSender{ID: "u_1", Name: "阿禾"},
		Text:   "/发消息 晚上八点开会",
	}
	if !svc.siteCommand(context.Background(), current, room, msg) {
		t.Fatal("expected siteCommand to intercept /发消息")
	}

	select {
	case call := <-gotCall:
		if call.Function != protocol.SiteCommandPrefix+"send" {
			t.Fatalf("unexpected function %q", call.Function)
		}
		var args map[string]string
		if err := json.Unmarshal(call.Arguments, &args); err != nil || args["args"] != "晚上八点开会" {
			t.Fatalf("unexpected args: %s", string(call.Arguments))
		}
		if call.Asker == nil || call.Asker.RoomID != "dm_1" || call.Asker.MessageID != "m_1" {
			t.Fatalf("unexpected asker: %+v", call.Asker)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for site command call")
	}

	select {
	case out := <-gotReply:
		if out.RoomID != "dm_1" || out.ReplyTo != "m_1" || out.Text != "已弹出选群卡片" {
			t.Fatalf("unexpected reply: %+v", out)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for deterministic reply")
	}
}
