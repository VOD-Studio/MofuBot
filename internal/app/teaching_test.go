package app

import (
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/protocol"
)

func TestChatTeachingNeedsReview(t *testing.T) {
	r := quietRoom(t)
	ctx := t.Context()
	const rule = "说晚安时提一句收好画笔"
	id := r.say("站长", "@Mofu /teach 本群 "+rule, func(m *protocol.ChatMessage) { m.Mentioned, m.Sender.Admin = true, true })
	r.next()
	list, err := r.app.Chat.Learned(ctx, r.siteID)
	if err != nil || len(list) != 1 || list[0].Status != "pending" || list[0].MessageID != id || list[0].Author != "站长" {
		t.Fatalf("待审教学应能追溯来源：%+v %v", list, err)
	}
	if strings.Contains(r.asks("小明", "晚安"), rule) {
		t.Fatal("待审教学不应通过聊天历史进入对话")
	}
	item := list[0]
	item.Status = "approved"
	if _, err := r.app.Chat.SaveLearned(ctx, r.siteID, item); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.asks("小明", "晚安"), rule) {
		t.Fatal("群里应能使用已批准的教学")
	}
	if err := r.app.Chat.Receive(ctx, r.site, protocol.ChatIncoming{Room: r.room, Message: protocol.ChatMessage{ID: id, Deleted: true}}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.asks("小明", "明天见"), rule) {
		t.Fatal("撤回教学消息后规则应立即失效")
	}
}
