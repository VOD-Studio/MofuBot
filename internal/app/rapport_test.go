package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/chat"
	"github.com/VOD-Studio/mofubot/internal/memory"
	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/protocol"
)

func switchRole(t *testing.T, h *harness, id string) {
	t.Helper()
	v, err := h.app.Assistant.Settings.Get(t.Context(), h.siteID)
	if err != nil {
		t.Fatal(err)
	}
	v.PersonaID = id
	if err := h.app.Assistant.Settings.Save(t.Context(), h.siteID, v); err != nil {
		t.Fatal(err)
	}
}

func TestRoomRapportBelongsToTheAddressedPersona(t *testing.T) {
	r := quietRoom(t)
	ctx := t.Context()
	r.model.script(reply{text: "好啊"})
	first := r.say("小明", "@Mofu 在这里就叫我小船吧", func(m *protocol.ChatMessage) {
		m.Mentioned, m.SentAt = true, time.Now().Add(-7*time.Hour)
	})
	r.next()
	r.app.Chat.Wait(ctx)
	// 收到消息以后、归纳以前换人。不能按归纳时的人设归属。
	switchRole(t, r.harness, persona.Presets()[0].ID)
	r.remembers(`{"add":[
		{"about":"P1","content":"专属称呼为小船","rapport":true,"from":[1]},
		{"about":"P2","content":"错认说话人","rapport":true,"from":[1]},
		{"about":"P1","content":"旁人也能约定","rapport":true,"from":[1,2]},
		{"about":"P1","content":"没有叫机器人的闲聊","rapport":true,"from":[3]},
		{"content":"周末的电影在江边放映","from":[3,4]}]}`,
		[2]string{"小红", "你喜欢船吗"}, [2]string{"小明", "周末去江边看电影吧"}, [2]string{"小红", "没问题"})
	if got := r.memories(); len(got) != 2 {
		t.Fatalf("应只记本人直接说的约定和共同事实：%v", got)
	}
	check := func(who string, want bool) {
		t.Helper()
		seen := r.asks(who, "周末的电影在哪里放映？")
		if strings.Contains(seen, "专属称呼为小船") != want || !strings.Contains(seen, "周末的电影在江边放映") {
			t.Fatalf("在 %s 回应 %s 时应保留事实，相处约定可见=%t", r.room.ID, who, want)
		}
	}
	check("小明", false)
	switchRole(t, r.harness, persona.Default().ID)
	check("小明", true)
	check("小红", false)
	here := r.room
	r.room = protocol.ChatRoom{ID: "r2", Name: "另一个群"}
	r.say("小明", "各位早", nil)
	for _, id := range []string{here.ID, r.room.ID} {
		if _, err := r.app.Chat.SaveRoom(ctx, r.siteID, chat.Room{ID: id, Remember: true, Circle: here.ID}); err != nil {
			t.Fatal(err)
		}
	}
	check("小明", false)
	r.room = here
	if err := r.app.Chat.Receive(ctx, r.site, protocol.ChatIncoming{Room: here, Message: protocol.ChatMessage{ID: first, Deleted: true}}); err != nil {
		t.Fatal(err)
	}
	check("小明", false)
}

func TestWindowRapportRequiresOwnWords(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	alice := h.user("alice")
	const quote = "只有你叫我风铃草"
	call := func(text, tool, args, answer string) {
		t.Helper()
		h.model.script(reply{tools: []toolUse{{tool, args}}}, reply{text: answer})
		alice.say("", text, nil)
		h.app.Assistant.Wait(ctx)
	}
	call("我爱种花", "mofu_remember", `{"content":"猜测","rapport":"叫我风铃草"}`, "好")
	if got := alice.memories().Memories; len(got) != 0 {
		t.Fatalf("不能凭空捏造约定：%+v", got)
	}
	call("记住，"+quote, "mofu_remember", `{"content":"模型补的内容","rapport":"只有你叫我风铃草"}`, "好的，风铃草")
	list := alice.memories().Memories
	if len(list) != 1 || !strings.Contains(list[0].Content, quote) || strings.Contains(list[0].Content, "模型补的内容") {
		t.Fatalf("本人能看到按原话记录的约定：%+v", list)
	}
	o := memory.Owner{SiteID: h.siteID, ID: "user:alice"}
	if err := h.app.Memory.Learn(ctx, o, true); err != nil {
		t.Fatal(err)
	}
	seen := h.model.heard("长期记忆")
	if !strings.Contains(seen, "我爱种花") || strings.Contains(seen, "风铃草") {
		t.Fatalf("专属约定与当轮回答不应再进公共画像：%s", seen)
	}
	check := func(u as, want bool) {
		t.Helper()
		h.model.script(reply{text: "你好"})
		u.say("", "早上好", nil)
		if strings.Contains(h.model.lastMessages(), quote) != want {
			t.Fatalf("窗口约定可见性应为 %t", want)
		}
	}
	check(alice, true)
	check(h.user("bob"), false)
	switchRole(t, h, persona.Presets()[0].ID)
	check(alice, false)
	call("忘了这件事", "mofu_forget", fmt.Sprintf(`{"id":%q}`, list[0].ID), "没找到")
	call("更正", "mofu_remember", fmt.Sprintf(`{"replaces":%q,"content":"公开副本"}`, list[0].ID), "没找到")
	if got := alice.memories().Memories; len(got) != 1 || got[0].ID != list[0].ID {
		t.Fatalf("猜到编号也不能删除其他角色的约定或转成公共资料：%+v", got)
	}
	switchRole(t, h, persona.Default().ID)
	check(alice, true)
}
