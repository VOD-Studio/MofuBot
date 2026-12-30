package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/examples/plant-shop/shop"
	"github.com/VOD-Studio/mofubot/internal/chat"
	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/sticker"
	"github.com/VOD-Studio/mofubot/protocol"
	mofubot "github.com/VOD-Studio/mofubot/sdk/go"
)

type chatRoom struct {
	*harness
	site *site.Site
	out  chan protocol.ChatOutgoing
	room protocol.ChatRoom
	n    int
}

func (r *chatRoom) say(name, text string, change func(*protocol.ChatMessage)) string {
	r.t.Helper()
	r.n++
	m := protocol.ChatMessage{ID: fmt.Sprintf("m%d", r.n), Sender: protocol.ChatSender{ID: "id-" + name, Name: name}, Text: text, SentAt: time.Now()}
	if change != nil {
		change(&m)
	}
	if err := r.app.Chat.Receive(r.t.Context(), r.site, protocol.ChatIncoming{Room: r.room, Message: m}); err != nil {
		r.t.Fatal(err)
	}
	return m.ID
}

// judge 设定核对有没有做到时的结果。
func (r *chatRoom) judge(result string) {
	r.model.mu.Lock()
	defer r.model.mu.Unlock()
	if r.model.background == nil {
		r.model.background = map[string]string{}
	}
	r.model.background["有没有真的做到"] = result
}

func mention(m *protocol.ChatMessage) { m.Mentioned = true }

func (r *chatRoom) next() protocol.ChatOutgoing {
	r.t.Helper()
	select {
	case m := <-r.out:
		return m
	case <-time.After(5 * time.Second):
		r.t.Fatal("没有等到发言")
		return protocol.ChatOutgoing{}
	}
}

func (r *chatRoom) quiet() {
	r.t.Helper()
	select {
	case m := <-r.out:
		r.t.Fatalf("不应发言：%+v", m)
	case <-time.After(250 * time.Millisecond):
	}
}

func newChatRoom(t *testing.T, change ...func(*shop.Shop)) *chatRoom {
	h := newHarness(t, change...)
	current, err := h.app.Sites.Get(t.Context(), h.siteID)
	if err != nil {
		t.Fatal(err)
	}
	h.app.Chat.Scale = 0.01
	h.app.Chat.Roll = func() float64 { return 0 }
	config := settings.Default()
	config.Widget.Enabled, config.Chat.Typing, config.Chat.Frequency = true, false, 1
	if err := h.app.Assistant.Settings.Save(t.Context(), h.siteID, config); err != nil {
		t.Fatal(err)
	}
	return &chatRoom{harness: h, site: current, out: h.chat, room: protocol.ChatRoom{ID: "r1", Name: "闲聊"}}
}

func (r *chatRoom) listen() {
	r.t.Helper()
	r.say("小明", "大家好", nil)
	if _, err := r.app.Chat.SaveRoom(r.t.Context(), r.siteID, chat.Room{ID: "r1", Listen: true}); err != nil {
		r.t.Fatal(err)
	}
}

// 一被叫到就显示输入中，不等看图和说完话。
func TestChatShowsTypingAtOnce(t *testing.T) {
	typing := make(chan string, 20)
	r := newChatRoom(t, func(s *shop.Shop) {
		out := s.OnChat
		s.OnChat = func(ctx context.Context, m protocol.ChatOutgoing) error {
			if m.Typing {
				typing <- m.RoomID
			}
			return out(ctx, m)
		}
	})
	r.app.Chat.Scale = 100
	r.say("小红", "今天天气不错", nil)
	r.say("小明", "在吗", mention)
	select {
	case room := <-typing:
		if room != "r1" {
			t.Errorf("在别的聊天室显示了：%s", room)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("没有马上显示输入中")
	}
	select {
	case <-typing:
		t.Error("旁人的话不应显示输入中")
	case <-r.out:
		t.Error("还没到说话的时候")
	case <-time.After(200 * time.Millisecond):
	}
}

// 看图要花不少时间，这期间一直显示输入中。
func TestChatKeepsTypingWhileLooking(t *testing.T) {
	var typed atomic.Int32
	r := newChatRoom(t, func(s *shop.Shop) {
		out := s.OnChat
		s.OnChat = func(ctx context.Context, m protocol.ChatOutgoing) error {
			if m.Typing {
				typed.Add(1)
			}
			return out(ctx, m)
		}
	})
	list, err := r.app.Assistant.Models.Models(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	list[0].Vision = true
	if _, err := r.app.Assistant.Models.SaveModel(t.Context(), list[0]); err != nil {
		t.Fatal(err)
	}
	// 收藏表情也要识图，关掉以免它先用掉 during。
	if err := r.app.Chat.Stickers.SaveSettings(t.Context(), sticker.Settings{}); err != nil {
		t.Fatal(err)
	}
	r.model.mu.Lock()
	r.model.background = map[string]string{"描述这些图片": "一盆花"}
	r.model.during = func() {
		// 第一次是收到消息时，之后的来自看图期间。
		for deadline := time.Now().Add(3 * time.Second); typed.Load() < 2; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Error("看图时没有继续显示输入中")
				return
			}
		}
	}
	r.model.mu.Unlock()
	r.model.script(reply{text: "很漂亮"})
	r.say("小明", "看看这个", func(m *protocol.ChatMessage) {
		m.Mentioned, m.Images = true, []string{"data:image/png;base64,iVBORw0KGgo="}
	})
	if m := r.next(); m.Text != "很漂亮" {
		t.Errorf("回答不对：%s", m.Text)
	}
}

func TestChatReplies(t *testing.T) {
	r := newChatRoom(t)
	r.say("小红", "我想在客厅放盆虎尾兰", nil)
	r.quiet()

	r.model.script(reply{tools: []toolUse{{"mofu_search", `{"query":"虎尾兰"}`}}}, reply{text: "耐阴，客厅没问题\n@小红 放心"})
	r.say("小明", "@Mofu 她说的那个能放暗处吗", mention)
	if m := r.next(); m.Text != "耐阴，客厅没问题" || m.RoomID != "r1" {
		t.Fatalf("回复不符：%+v", m)
	}
	if m := r.next(); m.Text != "<@id-小红> 放心" {
		t.Fatalf("没有转换 @：%+v", m)
	}
	seen := r.model.lastMessages()
	if !strings.Contains(seen, "我想在客厅放盆虎尾兰") || strings.Contains(seen, "place_order") {
		t.Error("应带上前文，且只提供公开的只读功能")
	}

	r.say("别的助手", "@Mofu 你好", func(m *protocol.ChatMessage) { m.Mentioned, m.Sender.Automated = true, true })
	r.quiet()

	r.say("小明", "@Mofu /quiet 10", mention)
	if m := r.next(); !strings.Contains(m.Text, "10 分钟") {
		t.Fatalf("没有回应命令：%+v", m)
	}
	r.say("小明", "@Mofu 在吗", mention)
	r.quiet()
	r.say("小明", "@Mofu /wake", mention)
	r.next()
	r.model.script(reply{text: "在的"})
	r.say("小明", "@Mofu 在吗", mention)
	if m := r.next(); m.Text != "在的" {
		t.Fatalf("恢复后没有回复：%+v", m)
	}
}

func TestChatKnowsMemes(t *testing.T) {
	r := newChatRoom(t)
	r.model.script(reply{text: "谁怕了"})
	r.say("小明", "你只是怕了", mention)
	if m := r.next(); m.Text != "谁怕了" {
		t.Fatalf("回复不符：%+v", m)
	}
	if seen := r.model.lastMessages(); !strings.Contains(seen, "你只是怕了：") || strings.Contains(seen, "奇变偶不变") {
		t.Error("应说明用到的梗，不带其他的")
	}
	r.say("Mofu", "谁怕了", func(m *protocol.ChatMessage) { m.Sender.Self = true })
	r.model.script(reply{text: "挺好的"})
	r.say("小明", "今天天气怎么样", mention)
	r.next()
	if strings.Contains(r.model.lastMessages(), "你只是怕了：") {
		t.Error("没有梗时不应多说")
	}
	r.model.script(reply{text: "包的兄弟"}, reply{text: "那就好"})
	r.say("小明", "明天能出太阳吗", mention)
	joke := r.next().Text
	if !strings.Contains(r.model.lastMessages(), "可以抛的梗") {
		t.Error("没有人玩梗时应给出几个可以抛的")
	}
	r.say("Mofu", joke, func(m *protocol.ChatMessage) { m.Sender.Self = true })
	r.say("小红", "我去收衣服", mention)
	r.next()
	if strings.Contains(r.model.lastMessages(), "可以抛的梗") {
		t.Error("刚抛过梗时应先歇一会儿")
	}
}

func TestChatReadsForwardedMessages(t *testing.T) {
	r := newChatRoom(t)
	record := func(m *protocol.ChatMessage) {
		m.Forward = []protocol.ForwardedMessage{{Name: "小绿", Text: "Mofu 你在吗"}, {Name: "小蓝", Text: "周六去看花展"}}
	}
	r.say("小红", "", record)
	r.quiet()
	r.model.script(reply{text: "周六呀"})
	r.say("小明", "@Mofu 他们约了哪天", mention)
	r.next()
	if seen := r.model.lastMessages(); !strings.Contains(seen, "小红：［转发的聊天记录，共 2 条］") || !strings.Contains(seen, "· 小蓝：周六去看花展") {
		t.Errorf("应读到聊天记录：%s", seen)
	}
}

func TestChatUsesSiteEmojis(t *testing.T) {
	r := newChatRoom(t)
	r.site.Hello.Emojis = []string{"[doge]", "[笑哭]"}
	r.model.script(reply{text: "好耶[doge][大笑]"})
	r.say("小明", "@Mofu 周末去爬山", mention)
	if m := r.next(); m.Text != "好耶[doge]" {
		t.Errorf("应去掉网站没有的表情：%q", m.Text)
	}
	if seen := r.model.lastMessages(); !strings.Contains(seen, "[doge] [笑哭]") {
		t.Error("没有告诉模型可用的表情")
	}

	hello := r.site.Hello
	for _, bad := range []string{"", "[two words]", strings.Repeat("长", 40)} {
		hello.Emojis = []string{bad}
		if _, err := r.app.Sites.Hello(t.Context(), r.siteID, hello); err == nil {
			t.Errorf("%q 不应通过", bad)
		}
	}
}

func TestChatProposesActionsForTheAsker(t *testing.T) {
	asked := make(chan protocol.Call, 10)
	r := newChatRoom(t, func(s *shop.Shop) {
		s.OnAsk = func(_ context.Context, call protocol.Call, f protocol.Function) error {
			asked <- call
			return &mofubot.ConfirmationRequired{Confirmation: protocol.Confirmation{ID: "c1", Title: f.Title, ExpiresAt: time.Now().Add(time.Hour)}}
		}
	})
	order := toolUse{"place_order", `{"sku":"snake","quantity":1}`}
	r.model.script(reply{tools: []toolUse{order}}, reply{text: "点一下卡片就好"})
	id := r.say("小明", "@Mofu 帮我买一盆虎尾兰", mention)
	if m := r.next(); m.Text != "点一下卡片就好" {
		t.Fatalf("没有等待用户决定就应继续说话：%+v", m)
	}
	if call := <-asked; call.Identity != "" || call.Asker == nil || *call.Asker != (protocol.ChatAsker{RoomID: "r1", MessageID: id}) {
		t.Errorf("应指明是哪条消息提出的：%+v", call)
	}
	if seen := r.model.lastMessages(); !strings.Contains(seen, "还没有执行") || strings.Contains(seen, `"name":"my_orders"`) {
		t.Error("应知道操作尚未执行，且不能在群里读取私人数据")
	}

	orders := make([]toolUse, 4)
	for i := range orders {
		orders[i] = toolUse{"place_order", fmt.Sprintf(`{"sku":"snake","quantity":%d}`, i+1)}
	}
	r.model.script(reply{tools: orders}, reply{text: "先确认这些"})
	r.say("小红", "@Mofu 我要四盆", mention)
	r.next()
	if len(asked) != 3 {
		t.Errorf("一次最多提出 3 项，实际 %d 项", len(asked))
	}

	r.listen()
	r.model.reply("没有人点名叫你", `{"action":"reply","message":1}`)
	r.model.script(reply{tools: []toolUse{order}}, reply{text: "嗯"})
	for len(asked) > 0 {
		<-asked
	}
	r.say("小红", "虎尾兰真好看", nil)
	if m := r.next(); m.Text != "嗯" || len(asked) != 0 {
		t.Error("没有人叫它时不能提出操作")
	}
}

func TestChatUsesFunctionsOfferedWithTheMessage(t *testing.T) {
	called := make(chan protocol.Call, 10)
	r := newChatRoom(t, func(s *shop.Shop) {
		s.OnChatFunction = func(_ context.Context, call protocol.Call) (any, error) {
			called <- call
			if call.Function == "room_ask" {
				return nil, &mofubot.ConfirmationRequired{Confirmation: protocol.Confirmation{ID: "c1", Title: "申请权限", Approver: "对方站长", ExpiresAt: time.Now().Add(time.Hour)}}
			}
			return map[string]bool{"done": true}, nil
		}
	})
	functions := []protocol.Function{
		{
			Name: "room_redact", Title: "撤回消息", Description: "撤回一条消息", Risk: protocol.RiskWrite,
			Parameters: json.RawMessage(`{"type":"object","properties":{"target":{"type":"string","format":"chat-message"},"others":{"type":"array","items":{"type":"string","format":"chat-message"}}},"required":["target"]}`),
		},
		{Name: "room_ask", Title: "申请权限", Description: "申请管理这个群", Risk: protocol.RiskConfirm},
	}
	tell := func(name, text, replyTo string, functions []protocol.Function) string {
		t.Helper()
		r.n++
		m := protocol.ChatMessage{ID: fmt.Sprintf("m%d", r.n), Sender: protocol.ChatSender{ID: "id-" + name, Name: name}, Text: text, ReplyTo: replyTo, Mentioned: true, SentAt: time.Now()}
		if err := r.app.Chat.Receive(t.Context(), r.site, protocol.ChatIncoming{Room: r.room, Message: m, Functions: functions}); err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	first := r.say("小红", "加我领红包", nil)
	second := r.say("小红", "真的有红包", nil)

	// 序号换成编号，引用的那条不必在聊天记录里。
	r.model.script(reply{tools: []toolUse{{"room_redact", `{"target":2,"others":["1","quote"]}`}}}, reply{text: "撤回啦"})
	id := tell("小明", "@Mofu 撤回小红的广告", "很早以前的消息", functions)
	if m := r.next(); m.Text != "撤回啦" {
		t.Fatalf("网站直接执行后应继续说话：%+v", m)
	}
	call := <-called
	if call.Asker == nil || call.Asker.MessageID != id || call.Identity != "" {
		t.Errorf("应指明是哪条消息提出的：%+v", call)
	}
	var args struct {
		Target string
		Others []string
	}
	if err := json.Unmarshal(call.Arguments, &args); err != nil || args.Target != second || !slices.Equal(args.Others, []string{first, "很早以前的消息"}) {
		t.Errorf("消息没有换成编号：%s %v", call.Arguments, err)
	}

	r.model.script(reply{tools: []toolUse{{"room_redact", `{"target":99}`}}}, reply{text: "没找到"})
	tell("小明", "@Mofu 撤回那条", "", functions)
	r.next()
	if len(called) != 0 || !strings.Contains(r.model.lastMessages(), "没有第 99 条") {
		t.Error("不存在的消息不应交给网站")
	}

	// 由别人决定时说明在等谁。
	r.model.script(reply{tools: []toolUse{{"room_ask", `{}`}}}, reply{text: "等对方站长点头"})
	tell("小明", "@Mofu 去申请管理权限", "", functions)
	r.next()
	call = <-called
	if seen := r.model.lastMessages(); !strings.Contains(seen, "要等对方站长同意") {
		t.Errorf("应知道在等谁：%s", seen)
	}
	r.model.script(reply{text: "批下来了"})
	if err := r.client.Complete(t.Context(), call.ID, nil, nil); err != nil {
		t.Fatal(err)
	}
	r.next()
	if seen := r.model.lastMessages(); !strings.Contains(seen, "对方站长同意了，已经办好") || strings.Contains(seen, `"name":"room_redact"`) {
		t.Errorf("应知道是谁同意的，且不再提供功能：%s", seen)
	}

	// 别人没有同意时，提出的人也应当知道。
	r.model.script(reply{tools: []toolUse{{"room_ask", `{}`}}}, reply{text: "再问问看"})
	tell("小刚", "@Mofu 去申请管理权限", "", functions)
	r.next()
	call = <-called
	r.model.script(reply{text: "没批"})
	if err := r.client.Reject(t.Context(), call.ID); err != nil {
		t.Fatal(err)
	}
	r.next()
	if seen := r.model.lastMessages(); !strings.Contains(seen, "对方站长没有同意") {
		t.Errorf("应知道没有同意：%s", seen)
	}

	// 同一个调用先等站长授权，再等本人确认。重复或乱序回执不能改变审批人或重办一次。
	r.model.script(reply{tools: []toolUse{{"room_ask", `{}`}}}, reply{text: "站长先批准"})
	tell("小李", "@Mofu 处理这条广告", "", functions)
	r.next()
	call = <-called
	card := protocol.Confirmation{ID: "c2", Title: "请确认", ExpiresAt: time.Now().Add(30 * time.Minute)}
	wrong := card
	wrong.ID, wrong.Approver = "c1", "其他管理员"
	if err := r.client.AwaitAsker(t.Context(), call.ID, wrong); err == nil {
		t.Fatal("不允许用原卡编号改变审批人")
	}
	if err := r.client.AwaitAsker(t.Context(), call.ID, card); err != nil {
		t.Fatal(err)
	}
	if err := r.client.AwaitAsker(t.Context(), call.ID, card); err == nil {
		t.Fatal("不能重复进入本人确认")
	}
	r.quiet()
	r.model.script(reply{tools: []toolUse{{"room_ask", `{}`}}}, reply{text: "还要本人点卡片"})
	tell("小李", "@Mofu 处理好了吗", "", functions)
	r.next()
	if seen := r.model.lastMessages(); !strings.Contains(seen, "还在等他在卡片上答复") || len(called) != 0 {
		t.Fatalf("授权后应等本人，不得再次调用：%s", seen)
	}
	r.model.script(reply{text: "办好了"})
	if err := r.client.Complete(t.Context(), call.ID, map[string]bool{"done": true}, nil); err != nil {
		t.Fatal(err)
	}
	if m := r.next(); m.Text != "办好了" || !strings.Contains(r.model.lastMessages(), "他同意了，已经办好") {
		t.Fatal(m)
	}
	if err := r.client.AwaitAsker(t.Context(), call.ID, card); err == nil {
		t.Fatal("不能重新打开已结束的操作")
	}

	r.model.script(reply{tools: []toolUse{{"room_ask", `{}`}}}, reply{text: "卡片已发出"})
	tell("小王", "@Mofu 处理另一条广告", "", functions)
	r.next()
	call = <-called
	approval := protocol.Confirmation{ID: "c3", Title: "审批本次操作", Approver: "群管", ExpiresAt: time.Now().Add(time.Hour)}
	if err := r.client.AwaitAsker(t.Context(), call.ID, approval); err != nil {
		t.Fatalf("授权后允许等群管审批本次操作：%v", err)
	}
	approval.ID = "c4"
	if err := r.client.AwaitAsker(t.Context(), call.ID, approval); err == nil {
		t.Fatal("一次调用至多从授权切换到操作确认一次")
	}
	r.model.script(reply{text: "申请已撤回"})
	if err := r.client.Complete(t.Context(), call.ID, nil, errors.New("申请已撤回")); err != nil {
		t.Fatal(err)
	}
	r.next()
	if seen := r.model.lastMessages(); !strings.Contains(seen, "没有办成，原因：申请已撤回") || strings.Contains(seen, "同意了，但没有办成") {
		t.Errorf("操作审批终止不是同意：%s", seen)
	}
	// 只在回应附带它的那条消息时能用。
	r.model.script(reply{tools: []toolUse{{"room_redact", `{"target":1}`}}}, reply{text: "做不到"})
	tell("小刚", "@Mofu 撤回第一条", "", nil)
	r.next()
	if len(called) != 0 {
		t.Error("没有附带功能的消息不能使用它")
	}

	// 网站续办时应能读到最新限制，不能沿用首次发卡时的设置。
	if policy, err := r.client.ChatPolicy(t.Context()); err != nil || !policy.Enabled || policy.AdminsOnly {
		t.Fatalf("最初允许群内发起请求：%+v %v", policy, err)
	}
	config := settings.Default()
	config.Widget.Enabled, config.Chat.Typing, config.Chat.AdminsOnly = true, false, true
	if err := r.app.Assistant.Settings.Save(t.Context(), r.siteID, config); err != nil {
		t.Fatal(err)
	}
	if policy, err := r.client.ChatPolicy(t.Context()); err != nil || !policy.Enabled || !policy.AdminsOnly {
		t.Fatalf("续办前应读到只听管理员的限制：%+v %v", policy, err)
	}
	r.model.script(reply{tools: []toolUse{{"room_redact", `{"target":1}`}}}, reply{text: "要管理员来说"})
	tell("小刚", "@Mofu 撤回第一条广告", "", functions)
	r.next()
	if len(called) != 0 {
		t.Error("只听管理员的时候，其他人不能使用")
	}

	for name, change := range map[string]func(*protocol.Function){
		"只读": func(f *protocol.Function) { f.Risk = protocol.RiskRead },
		"页面": func(f *protocol.Function) { f.Target = protocol.TargetPage },
		"管理": func(f *protocol.Function) { f.Admin = true },
	} {
		f := functions[1]
		change(&f)
		err := r.app.Chat.Receive(t.Context(), r.site, protocol.ChatIncoming{
			Room: r.room, Functions: []protocol.Function{f},
			Message: protocol.ChatMessage{ID: "bad-" + name, Sender: protocol.ChatSender{ID: "x", Name: "x"}, Text: "x"},
		})
		if !errors.Is(err, chat.ErrInvalid) {
			t.Errorf("%s功能不应接受：%v", name, err)
		}
	}
}

func TestChatUsesOnlyTheCurrentMessagePeerPolicy(t *testing.T) {
	calls := make(chan protocol.Call, 4)
	r := newChatRoom(t, func(s *shop.Shop) {
		s.OnChatFunction = func(_ context.Context, call protocol.Call) (any, error) {
			calls <- call
			return "办好了", nil
		}
	})
	cfg := settings.Default()
	cfg.Chat.Typing, cfg.Chat.AdminsOnly = false, true
	cfg.Chat.PeerAdminsOnly = map[string]bool{"open.example": false, "strict.example": true}
	save := func() {
		t.Helper()
		raw, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if code := r.admin("PUT", "sites/"+r.siteID+"/settings", raw, nil); code != http.StatusOK {
			t.Fatalf("保存策略：%d", code)
		}
		policy, err := r.client.ChatPolicy(t.Context())
		if err != nil || policy.AdminsOnly != cfg.Chat.AdminsOnly || !policy.PeerAdminsOnly["strict.example"] {
			t.Fatalf("接入端没有读到当前策略：%+v %v", policy, err)
		}
		if value, ok := policy.PeerAdminsOnly["open.example"]; !ok || value {
			t.Fatalf("显式放开不能变成继承：%+v", policy)
		}
	}
	save()

	f := protocol.Function{Name: "manage_members", Title: "管理成员", Description: "管理当前群的成员", Risk: protocol.RiskWrite}
	tool := reply{tools: []toolUse{{f.Name, `{}`}}}
	send := func(sender, peer, notes string, admin, available bool) string {
		t.Helper()
		r.n++
		in := protocol.ChatIncoming{Room: r.room, Peer: peer, FunctionNotes: notes, Message: protocol.ChatMessage{
			ID: fmt.Sprintf("m%d", r.n), Sender: protocol.ChatSender{ID: sender, Name: sender, Admin: admin},
			Mentioned: true, Text: "请管理成员", SentAt: time.Now(),
		}}
		if available {
			in.Functions = []protocol.Function{f}
		}
		if err := r.client.Chat(t.Context(), in); err != nil {
			t.Fatal(err)
		}
		return in.Message.ID
	}
	assertCall := func(id string) {
		t.Helper()
		select {
		case call := <-calls:
			if call.Asker == nil || call.Asker.MessageID != id || call.Asker.RoomID != r.room.ID {
				t.Fatalf("不能借用其他消息的资格：%+v", call)
			}
		default:
			t.Fatal("当前消息应能调用")
		}
	}

	r.model.script(tool, reply{text: "开放的对端照常处理"})
	id := send("阿禾", "open.example", "", false, true)
	r.next()
	assertCall(id)

	r.model.script(tool, reply{text: "需本站管理员"})
	send("阿禾", "", "", false, true)
	r.next()
	if len(calls) != 0 || !strings.Contains(r.model.lastMessages(), "默认指挥设置只允许") {
		t.Fatal("本地聊天室应沿用默认限制，并说明原因")
	}

	cfg.Chat.AdminsOnly = false
	save()
	r.model.script(tool, reply{text: "对端限制"})
	send("阿禾", "strict.example", "对方已授权机器人但未委托给发话人", false, true)
	r.next()
	if seen := r.model.lastMessages(); len(calls) != 0 || !strings.Contains(seen, "当前对端的指挥设置只允许") ||
		!strings.Contains(seen, "对方已授权机器人但未委托给发话人") {
		t.Fatalf("当前对端的覆盖可以收紧本站默认；说明仍然只是资料：%s", seen)
	}

	// 等第一位发话人的模型请求进入，再把两个发话人和补充消息一起排队。
	hold := make(chan struct{})
	defer func() {
		if hold != nil {
			close(hold)
		}
	}()
	r.model.script(reply{text: "先回应第一位", hold: hold}, tool, reply{text: "当前不支持"}, tool, reply{text: "给管理员办好了"})
	send("小青", "open.example", "", false, false)
	waitUntil(t, "开始回应第一位", func() bool { return r.model.count() != 0 })
	send("阿禾", "open.example", "过早的限制说明", false, true)
	send("阿禾", "open.example", "持有方旧版不支持本次操作", false, false)
	id = send("小麦", "open.example", "", true, true)
	close(hold)
	hold = nil
	for _, want := range []string{"先回应第一位", "当前不支持", "给管理员办好了"} {
		if got := r.next(); got.Text != want {
			t.Fatalf("应依次处理同批发话：%+v", got)
		}
	}
	assertCall(id)
	if len(calls) != 0 {
		t.Fatal("只提供解释、没提供工具的消息不能借用先前发言或管理员的工具")
	}
	r.model.mu.Lock()
	captured, err := json.Marshal(r.model.requests[1])
	r.model.mu.Unlock()
	if err != nil || !strings.Contains(string(captured), "持有方旧版不支持本次操作") ||
		strings.Contains(string(captured), "过早的限制说明") || strings.Contains(string(captured), `"name":"manage_members"`) {
		t.Fatalf("模型只应读到当前消息的限制说明，不应取得工具：%s %v", captured, err)
	}
}

func TestChatReportsWhatWasDecided(t *testing.T) {
	asked := make(chan protocol.Call, 10)
	r := newChatRoom(t, func(s *shop.Shop) {
		s.OnAsk = func(_ context.Context, call protocol.Call, f protocol.Function) error {
			asked <- call
			return &mofubot.ConfirmationRequired{Confirmation: protocol.Confirmation{ID: "c1", Title: f.Title, ExpiresAt: time.Now().Add(time.Hour)}}
		}
	})
	order := reply{tools: []toolUse{{"place_order", `{"sku":"snake","quantity":1}`}}}
	ask := func() protocol.Call {
		t.Helper()
		r.model.script(order, reply{text: "点一下卡片"})
		r.say("小明", "@Mofu 帮我买一盆虎尾兰", mention)
		r.next()
		return <-asked
	}
	call := ask()

	r.model.script(reply{tools: []toolUse{{"place_order", `{"quantity":1,"sku":"snake"}`}}}, reply{text: "要点卡片上的按钮哦"})
	r.say("小明", "@Mofu 我同意了", mention)
	r.next()
	if len(asked) != 0 {
		t.Fatal("还在等确认时不应再发一张卡片")
	}
	if seen := r.model.lastMessages(); !strings.Contains(seen, "还在等他在卡片上答复") || !strings.Contains(seen, "没有再发一张") {
		t.Errorf("应知道卡片还没有处理：%s", seen)
	}

	r.model.script(reply{text: "下好单啦"})
	if err := r.client.Complete(t.Context(), call.ID, map[string]string{"order_id": "A-17"}, nil); err != nil {
		t.Fatal(err)
	}
	if m := r.next(); m.Text != "下好单啦" {
		t.Fatalf("同意之后应回来说一声：%+v", m)
	}
	if seen := r.model.lastMessages(); !strings.Contains(seen, "其余的都还没有做") {
		t.Errorf("应说明只办了卡片上的这一项：%s", seen)
	}
	if seen := r.model.lastMessages(); !strings.Contains(seen, "A-17") || strings.Contains(seen, `"name":"place_order"`) {
		t.Errorf("应知道结果，且不能再提出操作：%s", seen)
	}
	if err := r.client.Complete(t.Context(), call.ID, nil, nil); err == nil {
		t.Error("每张卡片只能提交一次结果")
	}
	r.model.script(reply{text: "不客气"})
	r.say("小明", "@Mofu 谢谢", mention)
	r.next()
	if seen := r.model.lastMessages(); !strings.Contains(seen, "替小明提出") || !strings.Contains(seen, "他同意了，已经办好") {
		t.Errorf("之后也应记得已经办好：%s", seen)
	}

	if err := r.client.Reject(t.Context(), ask().ID); err != nil {
		t.Fatal(err)
	}
	r.quiet()

	call = ask()
	r.model.script(reply{text: "没货了"})
	if err := r.client.Complete(t.Context(), call.ID, nil, errors.New("库存不足")); err != nil {
		t.Fatal(err)
	}
	if r.next(); !strings.Contains(r.model.lastMessages(), "没有办成") {
		t.Error("没办成时应说明")
	}

	// 暂停时不能说话，恢复后再说。
	call = ask()
	r.say("小明", "@Mofu /quiet 10", mention)
	r.next()
	if err := r.client.Complete(t.Context(), call.ID, map[string]string{"order_id": "B-42"}, nil); err != nil {
		t.Fatal(err)
	}
	r.quiet()
	r.model.script(reply{text: "刚才那单也下好了"})
	r.say("小明", "@Mofu /wake", mention)
	r.next()
	if m := r.next(); m.Text != "刚才那单也下好了" || !strings.Contains(r.model.lastMessages(), "B-42") {
		t.Fatalf("恢复后应补上结果：%+v", m)
	}
}

func TestChatPluginCommands(t *testing.T) {
	r := newChatRoom(t)
	toolboxManifest, err := os.ReadFile(filepath.Join("../../examples/plugin-toolbox", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	probeManifest := []byte(`{"id":"probe","name":"Probe","version":"1.0.0","author":"Test","protocol":1,"command":["./plugin"]}`)
	for id, archive := range map[string][]byte{
		"toolbox": pack(t, map[string][]byte{"p/plugin.json": toolboxManifest, "p/plugin": buildPlugin(t, "../../examples/plugin-toolbox")}),
		"probe":   pack(t, map[string][]byte{"p/plugin.json": probeManifest, "p/plugin": buildPlugin(t, "./testdata/probe")}),
	} {
		if code := r.admin("POST", "plugins", archive, nil); code != http.StatusOK {
			t.Fatal(code)
		}
		if code := r.admin("PUT", "plugins/"+id, []byte(`{"enabled":true,"access":"all"}`), nil); code != http.StatusOK {
			t.Fatal(code)
		}
		r.eventually("启动 "+id, func() bool { v, err := r.app.Plugins.Get(id); return err == nil && v.State == plugin.StateRunning })
	}

	id := r.say("小明", "/draw", nil)
	if m := r.next(); m.Text == "" || m.ReplyTo != id {
		t.Fatalf("不用 @ 也应回应命令：%+v", m)
	}
	r.say("小明", "/dice 3d1", nil)
	r.next()
	r.say("小明", "/memo 周六浇水", nil)
	if m := r.next(); m.Text != "已记下" {
		t.Fatalf("应记下：%+v", m)
	}
	r.say("小红", "/memo", nil)
	if m := r.next(); strings.Contains(m.Text, "浇水") {
		t.Fatalf("不应看到别人的备忘：%+v", m)
	}
	r.model.script(reply{tools: []toolUse{{"toolbox__add_note", `{"text":"买土"}`}}}, reply{text: "记好了"})
	r.say("小明", "@Mofu 帮我记一下买土", mention)
	r.next()
	r.say("小明", "/memo", nil)
	if m := r.next(); m.Text != "1. 周六浇水\n2. 买土" {
		t.Fatalf("在群里也应能记：%+v", m)
	}
	r.say("小明", "/memo del 1", nil)
	r.next()
	r.say("小明", "/抽签", nil)
	if m := r.next(); !strings.HasPrefix(m.Text, "你今天抽到了") {
		t.Fatalf("中文名也应能用：%+v", m)
	}
	r.say("小明", "@Mofu /help", mention)
	if m := r.next(); strings.Contains(m.Text, "`/") || !strings.Contains(m.Text, "**基础命令**") || !strings.Contains(m.Text, "/quiet · @ 我") || !strings.Contains(m.Text, "/changelog · ") || !strings.Contains(m.Text, "**百宝箱**") || !strings.Contains(m.Text, "/draw · 抽今天的签") || strings.Contains(m.Text, "/抽签") {
		t.Fatalf("应按来源分组列出英文命令和中文说明，不带多余反引号：%+v", m)
	}
	listed := func(in protocol.ChatCommandsRequest) map[string]protocol.ChatCommand {
		t.Helper()
		list, err := r.client.ChatCommands(t.Context(), in)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]protocol.ChatCommand{}
		for _, c := range list {
			out[c.Name] = c
		}
		return out
	}
	// 没有转交过消息的聊天室也能查。
	got := listed(protocol.ChatCommandsRequest{Room: protocol.ChatRoom{ID: "新群"}})
	if c := got["draw"]; c.Source != "百宝箱" || c.Description != "抽今天的签" || !slices.Equal(c.Aliases, []string{"抽签"}) || c.RequiresMention {
		t.Errorf("应说明命令的作用和来自哪个插件：%+v", c)
	}
	if !got["quiet"].RequiresMention || !got["help"].RequiresMention || got["quiet"].Source != "" || got["changelog"].RequiresMention {
		t.Errorf("自己的命令不对：%+v", got)
	}
	if _, ok := got["bind"]; ok {
		t.Error("没有接入平台时不应列出绑定")
	}
	if got := listed(protocol.ChatCommandsRequest{Room: protocol.ChatRoom{ID: "d", Direct: true}}); got["quiet"].RequiresMention || got["quiet"].Name == "" {
		t.Errorf("私聊里不用 @：%+v", got["quiet"])
	}
	if got := listed(protocol.ChatCommandsRequest{Room: protocol.ChatRoom{ID: "c", Comments: true}}); len(got) != 0 {
		t.Errorf("评论区没有命令：%+v", got)
	}
	if _, err := r.client.ChatCommands(t.Context(), protocol.ChatCommandsRequest{Room: protocol.ChatRoom{ID: "platform:x"}}); err == nil {
		t.Error("不能查其他平台的聊天室")
	}
	r.admin("PUT", "places/"+r.siteID+"/plugins", []byte(`{"plugins":["toolbox"],"on":false}`), nil)
	if got := listed(protocol.ChatCommandsRequest{Room: r.room}); got["draw"].Name != "" || got["ask"].Name == "" {
		t.Errorf("在这个渠道关掉的插件不应列出，别的照旧：%+v", got)
	}
	r.say("小明", "/抽签", nil)
	r.quiet()
	r.admin("PUT", "places/"+r.siteID+"/plugins", []byte(`{"plugins":["toolbox"],"on":true}`), nil)
	r.say("小明", "/没有这个命令", nil)
	r.say("别的助手", "/抽签", func(m *protocol.ChatMessage) { m.Sender.Automated = true })
	r.quiet()
	r.say("小明", "@Mofu /quiet 10", mention)
	r.next()
	r.say("小明", "/抽签", nil)
	r.quiet()
}

func TestChatDeletedMessageIsForgotten(t *testing.T) {
	r := newChatRoom(t)
	id := r.say("小明", "我的地址是秘密街 1 号", nil)
	r.say("小明", "", func(m *protocol.ChatMessage) { m.ID, m.Deleted = id, true })
	r.model.script(reply{text: "不知道"})
	r.say("小红", "@Mofu 他住哪", mention)
	r.next()
	if strings.Contains(r.model.lastMessages(), "秘密街") {
		t.Error("仍在使用已删除的消息")
	}
}

func TestChatComments(t *testing.T) {
	r := newChatRoom(t)
	r.room = protocol.ChatRoom{ID: "post:1", Name: "小红的动态", Comments: true}
	r.say("小红", "今天给虎尾兰换了盆", nil)
	r.model.script(reply{text: "换盆后先放阴凉处\n一周再浇水"})
	id := r.say("小明", "@Mofu 接下来怎么养", mention)
	m := r.next()
	if m.Text != "换盆后先放阴凉处\n一周再浇水" || m.ReplyTo != id {
		t.Fatalf("评论应合成一条并引用原文：%+v", m)
	}
	r.quiet()
	if seen := r.model.lastMessages(); !strings.Contains(seen, "今天给虎尾兰换了盆") || !strings.Contains(seen, "评论区") {
		t.Error("应带上正文")
	}
	if rooms, err := r.app.Chat.Rooms(t.Context(), r.siteID); err != nil || len(rooms) != 0 {
		t.Errorf("评论区不应出现在聊天室设置里：%v %v", rooms, err)
	}
}

func TestChatListening(t *testing.T) {
	r := newChatRoom(t)
	r.model.reply("没有人点名叫你", `{"action":"silent"}`)
	r.listen()
	r.say("小明", "晚上吃什么", nil)
	r.quiet()
	if r.model.heard("没有人点名叫你") == "" {
		t.Fatal("没有考虑是否插话")
	}

	r.model.reply("没有人点名叫你", `{"action":"reply","message":3,"mood":"期待"}`)
	r.model.script(reply{text: "虎尾兰好养"})
	id := r.say("小红", "有什么植物好养吗", nil)
	r.say("小红", "想买一盆", nil)
	if m := r.next(); m.Text != "虎尾兰好养" {
		t.Fatalf("没有插话：%+v", m)
	}
	if !strings.Contains(r.model.lastMessages(), "你想接第 3 条的话") {
		t.Errorf("没有针对选中的消息 %s", id)
	}
	// 刚参与过，对方接话不用再点名。
	r.model.reply("没有人点名叫你", `{"action":"reply","message":5}`)
	r.model.script(reply{text: "不客气"})
	r.say("小红", "谢谢", nil)
	if m := r.next(); m.Text != "不客气" {
		t.Fatalf("没有继续聊：%+v", m)
	}
	r.model.reply("没有人点名叫你", `{"action":"silent"}`)

	r.model.script(reply{text: "怎么啦"})
	r.say("小明", "Mofu 你觉得呢", nil)
	if m := r.next(); m.Text != "怎么啦" {
		t.Fatalf("提到名字应回复：%+v", m)
	}
}

// 没有被抽中的消息在聊天停下来之后再看一次，只看一次。
func TestChatLooksAgainWhenQuiet(t *testing.T) {
	r := newChatRoom(t)
	var rolls atomic.Int32
	r.app.Chat.Roll = func() float64 {
		if rolls.Add(1) == 1 {
			return 0.99
		}
		return 0
	}
	config := settings.Default()
	config.Chat.Typing = false
	if err := r.app.Assistant.Settings.Save(t.Context(), r.siteID, config); err != nil {
		t.Fatal(err)
	}
	r.model.reply("没有人点名叫你", `{"action":"reply","message":1}`)
	r.model.script(reply{text: "我在"})
	r.say("小明", "有人吗", nil)
	r.quiet()
	if r.model.heard("没有人点名叫你") != "" {
		t.Fatal("没有抽中时不应考虑")
	}
	if m := r.next(); m.Text != "我在" {
		t.Fatalf("冷场后没有接话：%+v", m)
	}
	if !strings.Contains(r.model.lastMessages(), "安静了一会儿") {
		t.Error("没有说明群里已经安静")
	}
	r.quiet()
}

// 决定先等等之后，对方不再说话也会接着看，不用重新碰运气。
func TestChatWaitsAndLooksAgain(t *testing.T) {
	r := newChatRoom(t)
	r.app.Chat.Scale = 0.02 // 先等等约 0.4 秒，冷场约 4.8 秒
	var rolls atomic.Int32
	r.app.Chat.Roll = func() float64 { return float64(rolls.Add(1)-1) * 0.99 }
	r.model.reply("没有人点名叫你", `{"action":"wait"}`)
	r.say("小明", "跟你们说个事", nil)
	r.eventually("看过一次", func() bool { return r.model.heard("没有人点名叫你") != "" })
	r.model.reply("没有人点名叫你", `{"action":"reply","message":1}`)
	r.model.script(reply{text: "什么事"})
	start := time.Now()
	if m := r.next(); m.Text != "什么事" || time.Since(start) > 3*time.Second {
		t.Fatalf("等过之后没有接话：%+v，用了 %s", m, time.Since(start))
	}
	if !strings.Contains(r.model.heard("没有人点名叫你"), "先等对方说完") {
		t.Error("没有说明刚才在等")
	}
}

func TestChatCircle(t *testing.T) {
	r := newChatRoom(t)
	second := *r
	second.room = protocol.ChatRoom{ID: "r2", Name: "花友群"}
	outside := *r
	outside.room = protocol.ChatRoom{ID: "r3", Name: "外人群"}
	r.model.reply("没有人点名叫你", `{"action":"silent"}`)
	r.say("小红", "周六一起去看花展", nil)
	second.say("小明", "早", nil)
	outside.say("小黑", "早", nil)
	ask := func(room *chatRoom) string {
		t.Helper()
		r.model.script(reply{text: "嗯"})
		room.say("小明", "@Mofu 花展是哪天", mention)
		r.next()
		return r.model.lastMessages()
	}
	if strings.Contains(ask(&second), "一起去看花展") {
		t.Fatal("没有互通的群不能知道彼此的内容")
	}
	for _, id := range []string{"r1", "r2"} {
		if _, err := r.app.Chat.SaveRoom(t.Context(), r.siteID, chat.Room{ID: id, Remember: true, Circle: "r1"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.app.Chat.SaveMemory(t.Context(), r.siteID, chat.RoomMemory{RoomID: "r1", Content: "花展在植物园", Importance: 3}); err != nil {
		t.Fatal(err)
	}
	if seen := ask(&second); !strings.Contains(seen, "「闲聊」小红：周六一起去看花展") || !strings.Contains(seen, "花展在植物园") {
		t.Errorf("互通之后应知道另一个群的内容：%s", seen)
	}
	if seen := ask(&outside); strings.Contains(seen, "一起去看花展") || strings.Contains(seen, "花展在植物园") {
		t.Error("其他群不受影响")
	}
}

// 不回应的消息也说明群里还没有安静下来。
func TestChatIgnoredMessagesPostponeTheSecondLook(t *testing.T) {
	r := newChatRoom(t)
	r.app.Chat.Scale = 0.005 // 冷场等待约 1.2 秒
	var rolls atomic.Int32
	r.app.Chat.Roll = func() float64 {
		if rolls.Add(1) == 1 {
			return 0.99
		}
		return 0
	}
	config := settings.Default()
	config.Chat.Typing = false
	if err := r.app.Assistant.Settings.Save(t.Context(), r.siteID, config); err != nil {
		t.Fatal(err)
	}
	r.model.reply("没有人点名叫你", `{"action":"reply","message":1}`)
	r.model.script(reply{text: "我在"})
	r.say("小明", "有人吗", nil)
	r.eventually("第一次没有抽中", func() bool { return rolls.Load() == 1 })
	time.Sleep(800 * time.Millisecond)
	r.say("别的助手", "整点报时", func(m *protocol.ChatMessage) { m.Sender.Automated = true })
	time.Sleep(700 * time.Millisecond)
	if rolls.Load() != 1 {
		t.Fatal("刚有人说过话，不算安静")
	}
	if m := r.next(); m.Text != "我在" {
		t.Fatalf("安静后没有接话：%+v", m)
	}
}

func TestChatRepliesToQuotesAndIgnoresEdits(t *testing.T) {
	r := newChatRoom(t)
	r.model.reply("没有人点名叫你", `{"action":"silent"}`)
	self := r.say("Mofu", "虎尾兰好养", func(m *protocol.ChatMessage) { m.Sender.Self = true })
	r.model.script(reply{text: "一周一次"}, reply{text: "不该再回"})
	id := r.say("小红", "多久浇水", func(m *protocol.ChatMessage) { m.ReplyTo = self })
	if m := r.next(); m.Text != "一周一次" {
		t.Fatalf("回复它的消息应当回应：%+v", m)
	}
	r.say("小红", "多久浇一次水", func(m *protocol.ChatMessage) { m.ID, m.ReplyTo = id, self })
	r.quiet()
}

// 两个机器人互相引用时，其中一个可能没有标记为自动账号。
func TestChatDoesNotTalkForever(t *testing.T) {
	r := newChatRoom(t)
	r.model.reply("没有人点名叫你", `{"action":"silent"}`)
	replies := make([]reply, 20)
	for i := range replies {
		replies[i] = reply{text: "是呀"}
	}
	r.model.script(replies...)
	self := r.say("Mofu", "你好", func(m *protocol.ChatMessage) { m.Sender.Self = true })
	quote := func(m *protocol.ChatMessage) { m.ReplyTo = self }
	for range 8 {
		r.say("别的助手", "对对", quote)
		r.next()
	}
	r.say("别的助手", "对对", quote)
	r.quiet()
	r.say("小明", "你们在聊什么", quote)
	r.next()
}

func TestChatAbsorbsNewMessages(t *testing.T) {
	r := newChatRoom(t)
	hold := make(chan struct{})
	r.model.script(reply{text: "过时的回答", hold: hold}, reply{text: "都看到了"})
	r.say("小明", "@Mofu 帮我看看", mention)
	r.eventually("开始思考", func() bool { return r.model.count() == 1 })
	r.say("小明", "@Mofu 我说的是虎尾兰", mention)
	r.eventually("重新思考", func() bool { return r.model.count() == 2 })
	close(hold)
	if m := r.next(); m.Text != "都看到了" {
		t.Fatalf("应合并回复：%+v", m)
	}
	if !strings.Contains(r.model.lastMessages(), "我说的是虎尾兰") {
		t.Error("没有考虑新消息")
	}
	r.quiet()
}

func TestChatLearning(t *testing.T) {
	r := newChatRoom(t)
	config := settings.Default()
	config.Chat.Typing, config.Chat.LearnExclude = false, []string{"小黑"}
	if err := r.app.Assistant.Settings.Save(t.Context(), r.siteID, config); err != nil {
		t.Fatal(err)
	}
	const marker = "学习这个聊天室的说话习惯"
	r.model.mu.Lock()
	r.model.background = map[string]string{marker: `{"expressions":[{"subject":"赞同别人","content":"确实，不吹不黑"},{"subject":"打招呼","content":"小明来啦"},{"subject":"留联系方式","content":"加我 13800138000"}],"terms":[{"subject":"开摆","content":"不管了，躺平"},{"subject":"没出现过的词","content":"编的"}]}`}
	r.model.mu.Unlock()
	fill := func(text string) {
		for range 40 {
			r.say("小明", text, nil)
		}
		r.say("小黑", "这句不要学", nil)
		r.app.Chat.Wait(t.Context())
	}
	fill("没有开启时说的话")
	if list, _ := r.app.Chat.Learned(t.Context(), r.siteID); len(list) != 0 {
		t.Fatalf("关闭学习时不应有记录：%+v", list)
	}
	if _, err := r.app.Chat.SaveRoom(t.Context(), r.siteID, chat.Room{ID: "r1", Learn: true}); err != nil {
		t.Fatal(err)
	}
	fill("今天开摆了")
	list, err := r.app.Chat.Learned(t.Context(), r.siteID)
	if err != nil || len(list) != 2 {
		t.Fatalf("应只留下合适的两条：%+v %v", list, err)
	}
	r.model.mu.Lock()
	seen := r.model.seen[marker]
	r.model.mu.Unlock()
	if strings.Contains(seen, "没有开启时说的话") || strings.Contains(seen, "这句不要学") || strings.Contains(seen, "小明") {
		t.Errorf("学习来源包含了不该学的内容：%s", seen)
	}

	ask := func(room protocol.ChatRoom) string {
		t.Helper()
		r.room = room
		r.model.script(reply{text: "好"})
		r.say("小红", "@Mofu 开摆是什么", mention)
		r.next()
		return r.model.lastMessages()
	}
	here := r.room
	if strings.Contains(ask(here), "躺平") {
		t.Error("没有审核的内容不应使用")
	}
	for _, v := range list {
		v.Status = "approved"
		if _, err := r.app.Chat.SaveLearned(t.Context(), r.siteID, v); err != nil {
			t.Fatal(err)
		}
	}
	if got := ask(here); !strings.Contains(got, "躺平") || !strings.Contains(got, "不吹不黑") {
		t.Error("审核后应当使用")
	}
	if strings.Contains(ask(protocol.ChatRoom{ID: "r2", Name: "别处"}), "躺平") {
		t.Error("没有共享时不应用在其他聊天室")
	}
	for _, v := range list {
		if err := r.app.Chat.DeleteLearned(t.Context(), r.siteID, v.ID); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Contains(ask(here), "躺平") {
		t.Error("删除后仍在使用")
	}
}

func TestChatNeverLearnsFromDirectMessages(t *testing.T) {
	r := newChatRoom(t)
	r.room = protocol.ChatRoom{ID: "d1", Name: "小明", Direct: true}
	r.model.script(reply{text: "在"})
	r.say("小明", "在吗", nil)
	r.next()
	room, err := r.app.Chat.SaveRoom(t.Context(), r.siteID, chat.Room{ID: "d1", Learn: true})
	if err != nil || room.Learn {
		t.Fatalf("私聊不能开启学习：%+v %v", room, err)
	}
}

func TestAdministratorsSeeWhyItSpokeOrStayedSilent(t *testing.T) {
	r := newChatRoom(t)
	r.model.reply("没有人点名叫你", `{"action":"silent","why":"他们在聊私事"}`)
	r.listen()
	r.say("小明", "晚上吃什么", nil)
	r.quiet()
	observe := func(room string) chat.Observation {
		t.Helper()
		var out chat.Observation
		if code := r.admin("GET", "sites/"+r.siteID+"/observation?room="+room, nil, &out); code != http.StatusOK {
			t.Fatal(code)
		}
		return out
	}
	got := observe("r1")
	if len(got.Messages) != 2 || got.Messages[1].Text != "晚上吃什么" || got.Messages[1].Name != "小明" {
		t.Fatalf("应按顺序看到最近的对话：%+v", got.Messages)
	}
	if len(got.Looks) == 0 || got.Looks[0].Spoke || got.Looks[0].Why != "他们在聊私事" {
		t.Fatalf("应看到不说话的理由：%+v", got.Looks)
	}
	rooms, err := r.app.Chat.Rooms(t.Context(), r.siteID)
	if err != nil || rooms[0].Last != "晚上吃什么" {
		t.Fatalf("应看到最近一条消息：%+v %v", rooms, err)
	}

	r.room = protocol.ChatRoom{ID: "d1", Name: "私聊", Direct: true}
	r.model.script(reply{text: "在呢"})
	r.say("小红", "悄悄话", nil)
	r.next()
	if got := observe("d1"); !got.Private || len(got.Messages) != 0 || len(got.Looks) != 0 {
		t.Fatalf("私聊的内容不给管理员看：%+v", got)
	}
	rooms, err = r.app.Chat.Rooms(t.Context(), r.siteID)
	for _, v := range rooms {
		if err != nil || (v.Direct && v.Last != "") {
			t.Fatalf("私聊的内容不给管理员看：%+v %v", v, err)
		}
	}
}

func TestRehearsingInARoomLeavesNoTrace(t *testing.T) {
	r := newChatRoom(t)
	r.model.reply("没有人点名叫你", `{"action":"silent"}`)
	r.listen()
	r.say("小明", "我家猫会开门", nil)
	r.quiet()
	try := func(text string) (out chat.Rehearsal) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"site": r.siteID, "room": "r1", "messages": []chat.Line{{Text: text}}})
		if code := r.admin("POST", "rehearsals", body, &out); code != http.StatusOK {
			t.Fatal(code)
		}
		return out
	}
	r.model.reply("没有人点名叫你", `{"action":"silent","why":"没什么可接的"}`)
	if out := try("哦"); !out.Silent || out.Why != "没什么可接的" || len(out.Texts) != 0 {
		t.Fatalf("不接话时应说明理由：%+v", out)
	}
	r.model.reply("没有人点名叫你", `{"action":"reply","message":3,"why":"想看猫"}`)
	r.model.script(reply{text: "求视频"})
	if out := try("猫呢"); out.Silent || !slices.Equal(out.Texts, []string{"求视频"}) || out.Why != "想看猫" {
		t.Fatalf("应当接话：%+v", out)
	}
	if seen := r.model.lastMessages(); !strings.Contains(seen, "我家猫会开门") {
		t.Fatalf("应参考群里最近的对话：%s", seen)
	}
	r.quiet()
	got, err := r.app.Chat.Observe(t.Context(), r.siteID, "r1")
	if err != nil || len(got.Messages) != 2 {
		t.Fatalf("试说的话不应留在群里：%+v %v", got, err)
	}
}
