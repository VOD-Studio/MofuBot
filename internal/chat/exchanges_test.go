package chat

import (
	"slices"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/protocol"
)

func TestExchangesFollowThePersonBeingAnswered(t *testing.T) {
	user := func(person, id string) Message {
		return Message{ID: id, Seq: 1, Text: "同名的群友", Sender: protocol.ChatSender{ID: person, Name: "星"}, addressedPersona: "p"}
	}
	self := func(id, to string) Message {
		return Message{ID: id, Seq: 1, Text: "知道了", Sender: protocol.ChatSender{Self: true, Automated: true}, ReplyTo: to}
	}
	lines := []Message{
		user("alice", "a"), user("bob", "b"), self("c", "a"), self("d", "a"),
		user("bob", "e"), self("f", ""), user("alice", "g"), self("h", "missing"),
		user("alice", "i"), user("bob", "j"),
	}
	tr := newTranscript(lines, time.UTC, time.Time{})
	config := settings.Settings{Memory: true}
	if got := tr.exchanges(9, "p", config, true); !slices.Equal(got, []exchange{{1, 3}}) {
		t.Fatalf("要回的是第九条，不是最后一人；引用优先，分段、找不到原文的引用都不多算：%v", got)
	}
	if got := tr.exchanges(10, "p", config, true); !slices.Equal(got, []exchange{{5, 6}}) {
		t.Fatalf("不能冒领同名群友的互动：%v", got)
	}
	for _, tc := range []struct {
		name   string
		change func(*Message)
	}{
		{"自动账号", func(m *Message) { m.Sender.Automated = true }},
		{"换角色", func(m *Message) { m.addressedPersona = "old" }},
		{"旁听", func(m *Message) { m.addressedPersona = "" }},
		{"转发", func(m *Message) { m.Text = forwardedMark + "的聊天记录］" }},
		{"换人前", func(m *Message) { m.SentAt = time.Unix(10, 0) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			one := []Message{user("alice", "a"), self("b", ""), user("alice", "c")}
			for i := range one {
				one[i].SentAt = time.Unix(20, 0)
			}
			tc.change(&one[0])
			if got := newTranscript(one, time.UTC, time.Unix(15, 0)).exchanges(3, "p", config, true); len(got) != 0 {
				t.Fatalf("不是这个人和当前角色的真实往返：%v", got)
			}
		})
	}
	// 真实用户可以恰巧和试聊的虚拟身份同名同号。
	mixed := append([]Message{user(tester, "x"), self("y", "")}, testMessages([]Line{{Text: "我回来了"}, {Self: true, Text: "欢迎回来"}, {Text: "还记得吗"}})...)
	if got := newTranscript(mixed, time.UTC, time.Time{}).exchanges(5, "p", config, true); !slices.Equal(got, []exchange{{3, 4}}) {
		t.Fatalf("试聊身份不可借用群友的相处记录：%v", got)
	}
}

func TestExchangesRespectForgettingAndEdits(t *testing.T) {
	s, site := teachingFixture(t)
	ctx := t.Context()
	room := protocol.ChatRoom{ID: "room"}
	alice := protocol.ChatSender{ID: "u", Name: "星"}
	bot := protocol.ChatSender{ID: "bot", Self: true, Automated: true}
	save := func(id, text string, who protocol.ChatSender) {
		t.Helper()
		m := protocol.ChatMessage{ID: id, Text: text, Sender: who, Mentioned: !who.Self, SentAt: time.Unix(42, 0)}
		if _, _, err := s.save(ctx, site.ID, room, m, "p", nil); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want ...exchange) {
		t.Helper()
		messages, err := s.recent(ctx, site.ID, room.ID, contextMessages)
		if err != nil {
			t.Fatal(err)
		}
		tr := newTranscript(messages, time.UTC, time.Time{})
		if got := tr.exchanges(len(messages), "p", settings.Settings{Memory: true}, true); !slices.Equal(got, want) {
			t.Fatalf("当前可用的往返是 %v，期望 %v", got, want)
		}
	}
	save("1", "我有个外号", alice)
	save("2", "听着呢", bot)
	save("3", "记得吗", alice)
	check(exchange{1, 2})
	if err := s.forgetPerson(ctx, site.ID, alice.ID, alice.Name); err != nil {
		t.Fatal(err)
	}
	check()
	if err := s.rememberPerson(ctx, site.ID, alice.ID); err != nil {
		t.Fatal(err)
	}
	check()
	save("4", "今天学会做面包", alice)
	save("5", "恭喜", bot)
	save("6", "第二次烤好了", alice)
	check(exchange{4, 5})
	save("4", "换了个话题", alice)
	check()
	for _, enabled := range []bool{false, true} {
		if _, err := s.SaveRoom(ctx, site.ID, Room{ID: room.ID, Remember: enabled}); err != nil {
			t.Fatal(err)
		}
		if !enabled {
			save("7", "现在先别记", alice)
			save("8", "好的", bot)
		}
	}
	save("9", "刚才聊什么", alice)
	check()
}
