package chat

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/broker"
	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func TestTeachingRequiresDirectWebsiteAdminMessage(t *testing.T) {
	s, current := teachingFixture(t)
	ctx := t.Context()
	p := persona.Default()
	config := settings.Chat{Enabled: true, LearnExclude: []string{"excluded"}, BlockedWords: []string{"抽奖"}}
	for _, tc := range []struct {
		name string
		edit func(*protocol.ChatRoom, *protocol.ChatMessage)
	}{
		{"成员", func(_ *protocol.ChatRoom, m *protocol.ChatMessage) { m.Sender.Admin = false }},
		{"文本假装提及", func(_ *protocol.ChatRoom, m *protocol.ChatMessage) { m.Mentioned = false }},
		{"机器人", func(_ *protocol.ChatRoom, m *protocol.ChatMessage) { m.Sender.Automated = true }},
		{"机器人自己", func(_ *protocol.ChatRoom, m *protocol.ChatMessage) { m.Sender.Self = true }},
		{"私聊", func(r *protocol.ChatRoom, _ *protocol.ChatMessage) { r.Direct = true }},
		{"评论", func(r *protocol.ChatRoom, _ *protocol.ChatMessage) { r.Comments = true }},
		{"外部群", func(r *protocol.ChatRoom, _ *protocol.ChatMessage) { r.ID = "platform:bot:group" }},
		{"回复", func(_ *protocol.ChatRoom, m *protocol.ChatMessage) { m.ReplyTo = "other" }},
		{"引用", func(_ *protocol.ChatRoom, m *protocol.ChatMessage) { m.Quote = &protocol.ChatQuote{} }},
		{"转发", func(_ *protocol.ChatRoom, m *protocol.ChatMessage) {
			m.Forward = []protocol.ForwardedMessage{{Text: "旧发言"}}
		}},
		{"屏蔽词", func(_ *protocol.ChatRoom, m *protocol.ChatMessage) { m.Text = "@Mofu /teach 本群 少说抽奖" }},
		{"屏蔽发言者", func(_ *protocol.ChatRoom, m *protocol.ChatMessage) { m.Sender.ID = "excluded" }},
		{"私人信息", func(_ *protocol.ChatRoom, m *protocol.ChatMessage) { m.Text = "@Mofu /teach 本群 叫小弥说晚安" }},
		{"过长", func(_ *protocol.ChatRoom, m *protocol.ChatMessage) { m.Text += strings.Repeat("呀", 201) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := protocol.ChatRoom{ID: tc.name}
			m := teachingMessage("same", "本群", "简短说晚安")
			tc.edit(&r, &m)
			if fresh, _, err := s.save(ctx, current.ID, r, m, p.ID, nil); err != nil || !fresh {
				t.Fatalf("保存发言：%v %v", fresh, err)
			}
			room, err := s.room(ctx, current.ID, r.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !s.teach(ctx, current, *room, p, config, m) {
				t.Fatal("教学命令不应进入普通聊天")
			}
			if lessons, err := s.Learned(ctx, current.ID); err != nil || len(lessons) != 0 {
				t.Fatalf("不合格的来源不能进入审核：%+v %v", lessons, err)
			}
		})
	}
}

func TestTeachingReviewDoesNotShareRulesWithNormalLearning(t *testing.T) {
	s, current := teachingFixture(t)
	ctx := t.Context()
	other, _, err := site.NewService(s.DB, nil).Create(ctx, "其他网站")
	if err != nil {
		t.Fatal(err)
	}
	p := persona.Default()
	group := protocol.ChatRoom{ID: "home", Name: "来源群称呼"}
	roomLesson := submitTeaching(t, s, current, group, p, teachingMessage("room-source", "本群", "打招呼先说大家好"))
	personaLesson := submitTeaching(t, s, current, group, p, teachingMessage("persona-source", "人设", "用短句说晚安"))
	ordinary := Learned{ID: "learned_example", Subject: "打招呼", Content: "今天也很有精神", Status: "approved"}
	if _, err := s.DB.Write.ExecContext(ctx, `INSERT INTO learned (id, site_id, room_id, kind, subject, content, updated_at)
		VALUES (?, ?, ?, 'expression', '旧场合', '旧说法', ?)`, ordinary.ID, current.ID, group.ID, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveLearned(ctx, current.ID, ordinary); err != nil {
		t.Fatal(err)
	}
	config := settings.Chat{Learned: "all", ShareLearned: true}
	if note := s.learned(ctx, current.ID, Room{ID: "elsewhere", Circle: "all"}, config, nil); !strings.Contains(note, ordinary.Content) ||
		strings.Contains(note, roomLesson.Content) || strings.Contains(note, personaLesson.Content) {
		t.Fatalf("自动学习仍能使用普通说法，但不能读到教学：%q", note)
	}
	if note := s.lessonNote(ctx, current.ID, group.ID, p.ID); note != "" {
		t.Fatalf("未批准的规则不能生效：%q", note)
	}
	roomLesson.Status, roomLesson.Scope, roomLesson.PersonaID, roomLesson.RoomID, roomLesson.Source = "approved", "persona", "another", "elsewhere", "forged"
	if _, err := s.SaveLearned(ctx, other.ID, roomLesson); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("不能从其他站点批准：%v", err)
	}
	if err := s.DeleteLearned(ctx, other.ID, roomLesson.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("不能从其他站点删除：%v", err)
	}
	if sum, err := s.SaveLearned(ctx, current.ID, roomLesson); err != nil || sum.RoomID != group.ID || sum.Scope != "room" || sum.PersonaID != p.ID || sum.Source != "group_command" {
		t.Fatalf("审核不能修改来源或适用范围：%+v %v", sum, err)
	}
	personaLesson.Status = "approved"
	if _, err := s.SaveLearned(ctx, current.ID, personaLesson); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		site, room, persona   string
		wantRoom, wantPersona bool
	}{
		{current.ID, group.ID, p.ID, true, true},
		{current.ID, "elsewhere", p.ID, false, true},
		{current.ID, "", p.ID, false, true},
		{current.ID, ExternalPrefix + "bot:group", p.ID, false, false},
		{current.ID, group.ID, "another", false, false},
		{other.ID, group.ID, p.ID, false, false},
	} {
		note := s.lessonNote(ctx, tc.site, tc.room, tc.persona)
		if strings.Contains(note, roomLesson.Content) != tc.wantRoom || strings.Contains(note, personaLesson.Content) != tc.wantPersona ||
			strings.Contains(note, group.Name) || strings.Contains(note, "room-source") || strings.Contains(note, "小弥") {
			t.Errorf("范围或来源隐私不正确 (%s / %s / %s)：%q", tc.site, tc.room, tc.persona, note)
		}
	}
	roomLesson.Content = "打招呼时少用语气词"
	if sum, err := s.SaveLearned(ctx, current.ID, roomLesson); err != nil || sum.Status != "pending" {
		t.Fatalf("改过内容必须重审：%+v %v", sum, err)
	}
	personaLesson.Status = "pending"
	if _, err := s.SaveLearned(ctx, current.ID, personaLesson); err != nil {
		t.Fatal(err)
	}
	if note := s.lessonNote(ctx, current.ID, group.ID, p.ID); note != "" {
		t.Fatalf("撤销批准后不生效：%q", note)
	}
	if err := s.DeleteLearned(ctx, current.ID, ordinary.ID); err != nil {
		t.Fatal(err)
	}
	if note := s.learned(ctx, current.ID, Room{ID: group.ID}, config, nil); note != "" {
		t.Fatalf("旧接口依然能删除普通说法：%q", note)
	}
}

func TestTeachingSourceSurvivesHistoryCleanupButNotEditsOrWithdrawal(t *testing.T) {
	s, current := teachingFixture(t)
	ctx := t.Context()
	group := protocol.ChatRoom{ID: "home"}
	p := persona.Default()
	source := teachingMessage("edited", "本群", "别用敬语结尾")
	other := teachingMessage("withdrawn", "人设", "少用夸张的语气词")
	source.SentAt, other.SentAt = time.Now().AddDate(0, 0, -20), time.Now().AddDate(0, 0, -20)
	for _, m := range []protocol.ChatMessage{source, other} {
		entry := submitTeaching(t, s, current, group, p, m)
		entry.Status = "approved"
		if _, err := s.SaveLearned(ctx, current.ID, entry); err != nil {
			t.Fatal(err)
		}
	}
	quote := protocol.ChatMessage{ID: "response", ReplyTo: source.ID, Sender: protocol.ChatSender{ID: "user"}, Text: "我看到了", Quote: &protocol.ChatQuote{Text: "别用敬语结尾"}, SentAt: time.Now()}
	if _, _, err := s.save(ctx, current.ID, group, quote, p.ID, nil); err != nil {
		t.Fatal(err)
	}
	history, err := s.recent(ctx, current.ID, group.ID, 4)
	if err != nil || len(history) != 3 {
		t.Fatalf("聊天历史：%+v %v", history, err)
	}
	for _, m := range history {
		if strings.Contains(m.Text+m.Quote, "敬语结尾") || strings.Contains(m.Text+m.Quote, "夸张的语气词") {
			t.Fatalf("历史和网站提供的引用不能泄露教学原文：%+v", m)
		}
	}
	if err := s.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	history, err = s.recent(ctx, current.ID, group.ID, 4)
	if err != nil || len(history) != 1 || history[0].Quote != "" {
		t.Fatalf("原话按时清理，引用仍不含原话：%+v %v", history, err)
	}
	if note := s.lessonNote(ctx, current.ID, group.ID, p.ID); !strings.Contains(note, "敬语结尾") || !strings.Contains(note, "夸张的语气词") {
		t.Fatalf("定期清理不会使教学失效：%q", note)
	}
	if fresh, _, err := s.save(ctx, current.ID, group, source, p.ID, nil); err != nil || fresh {
		t.Fatalf("原话过期后原样重送也不是新命令：%v %v", fresh, err)
	}
	if note := s.lessonNote(ctx, current.ID, group.ID, p.ID); !strings.Contains(note, "敬语结尾") {
		t.Fatalf("原样重送不能取消批准：%q", note)
	}
	if err := s.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	source.Text = "@Mofu /teach 本群 原来的规则写错了"
	if fresh, _, err := s.save(ctx, current.ID, group, source, p.ID, nil); err != nil || fresh {
		t.Fatalf("原话过期后收到编辑不能作为新命令：%v %v", fresh, err)
	}
	if note := s.lessonNote(ctx, current.ID, group.ID, p.ID); strings.Contains(note, "敬语结尾") || !strings.Contains(note, "夸张的语气词") {
		t.Fatalf("编辑只撤回同一条消息：%q", note)
	}
	if err := s.remove(ctx, current.ID, group.ID, other.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := s.Learned(ctx, current.ID); err != nil || len(list) != 0 {
		t.Fatalf("明确撤回即使遇到已经清理的消息也须失效：%+v %v", list, err)
	}
}

func TestTeachingStaysOutOfPlatformHistory(t *testing.T) {
	s, current := teachingFixture(t)
	ctx := t.Context()
	room := protocol.ChatRoom{ID: "platform:bot:group"}
	ref := plugin.RoomRef{SiteID: current.ID, RoomID: room.ID}
	m := teachingMessage("m1", "本群", "不要再讲那个笑话")
	full := plugin.ChatMessage{Text: m.Text}
	if _, _, err := s.save(ctx, current.ID, room, m, "", &full); err != nil {
		t.Fatal(err)
	}
	response := protocol.ChatMessage{ID: "m2", ReplyTo: m.ID, Text: "收到", Sender: protocol.ChatSender{ID: "other"}, SentAt: time.Now()}
	reply := plugin.ChatMessage{Text: "原始回复", Quote: "不要再讲那个笑话", Album: "album"}
	if _, _, err := s.save(ctx, current.ID, room, response, "", &reply); err != nil {
		t.Fatal(err)
	}
	history, err := s.History(ctx, plugin.ChatMessagesParams{Room: ref})
	if err != nil || len(history) != 2 {
		t.Fatalf("读取插件历史：%v %v", history, err)
	}
	if history[0].Text != "" || history[1].Quote != "" || history[1].Text != reply.Text || history[1].Album != reply.Album {
		t.Fatalf("隐藏教学原文与引用，但保留正常回复的完整信息：%+v", history)
	}
}

func teachingFixture(t *testing.T) (*Service, *site.Site) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "chat.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	current, _, err := site.NewService(db, nil).Create(t.Context(), "测试站点")
	if err != nil {
		t.Fatal(err)
	}
	return &Service{
		DB: db, Assistant: &assistant.Assistant{Settings: settings.NewService(db)},
		Broker: broker.New(db, func() string { return store.NewID("event") }),
	}, current
}

func teachingMessage(id, scope, text string) protocol.ChatMessage {
	return protocol.ChatMessage{
		ID: id, Sender: protocol.ChatSender{ID: "admin", Name: "小弥", Admin: true},
		Text: "@Mofu /teach " + scope + " " + text, Mentioned: true, SentAt: time.Now(),
	}
}

func submitTeaching(t *testing.T, s *Service, current *site.Site, r protocol.ChatRoom, p persona.Persona, m protocol.ChatMessage) Learned {
	t.Helper()
	ctx := t.Context()
	if fresh, _, err := s.save(ctx, current.ID, r, m, p.ID, nil); err != nil || !fresh {
		t.Fatalf("保存发言：%v %v", fresh, err)
	}
	room, err := s.room(ctx, current.ID, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !s.teach(ctx, current, *room, p, settings.Chat{Enabled: true}, m) {
		t.Fatal("教学命令不应进入普通聊天")
	}
	list, err := s.Learned(ctx, current.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range list {
		if item.Kind == "lesson" && item.Status == "pending" && strings.HasSuffix(m.Text, item.Content) {
			return item
		}
	}
	t.Fatalf("未找到待看规则：%+v", list)
	return Learned{}
}
