package broker

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
)

func TestDuplicateGrantDoesNotHideQueuedDecision(t *testing.T) {
	ctx := t.Context()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "bot.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Write.ExecContext(ctx, `INSERT INTO sites (id, name, key_hash, created_at) VALUES ('s', '示例', x'01', 0)`); err != nil {
		t.Fatal(err)
	}
	b := New(db, nil)
	req := Request{SiteID: "s", Asker: &protocol.ChatAsker{RoomID: "r", MessageID: "m"}}
	if err := b.logStart(ctx, "c", req); err != nil {
		t.Fatal(err)
	}
	var decisions []Ask
	b.Decided = func(a Ask, _ protocol.CallResult) { decisions = append(decisions, a) }
	// 模拟首张授权卡还在写库时，先后收到了重复授权卡、单次审批卡和最终结果。
	grant := protocol.Confirmation{ID: "g", Approver: "群主", ExpiresAt: time.Now().Add(time.Hour)}
	confirm := protocol.Confirmation{ID: "p", Approver: "对方群管", ExpiresAt: time.Now().Add(time.Minute)}
	p := &pending{siteID: "s", result: make(chan protocol.CallResult, 3)}
	b.calls["c"] = p
	for _, r := range []protocol.CallResult{
		{Status: protocol.ResultConfirmation, Confirmation: &grant},
		{Status: protocol.ResultConfirmation, Confirmation: &confirm},
		{Status: protocol.ResultOK},
	} {
		if err := b.Finish("s", "c", r); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.logAsk("c", "s", p, grant); err != nil {
		t.Fatal(err)
	}
	if len(decisions) != 1 || decisions[0].Status != protocol.ResultOK || decisions[0].Approver != confirm.Approver {
		t.Fatalf("应只报告一次单次审批的结果，并记住新审批人：%+v", decisions)
	}
}
