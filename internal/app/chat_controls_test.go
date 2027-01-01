package app

import (
	"encoding/base64"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/connect"
	"github.com/VOD-Studio/mofubot/protocol"
)

func controlled(t *testing.T) *chatRoom {
	r := newChatRoom(t)
	r.site.Hello.ChatProcess, r.site.Hello.ChatControls = true, true
	return r
}

func byAdmin(m *protocol.ChatMessage) { m.Mentioned, m.Sender.Admin = true, true }

func TestRoomShowsPlanChoicesAndPicks(t *testing.T) {
	r := controlled(t)
	config, err := r.app.Assistant.Settings.Get(t.Context(), r.siteID)
	if err != nil {
		t.Fatal(err)
	}
	config.Usage = true
	if err := r.app.Assistant.Settings.Save(t.Context(), r.siteID, config); err != nil {
		t.Fatal(err)
	}
	plan := func(a, b string) toolUse {
		return toolUse{"mofu_plan", `{"steps":[{"title":"查资料","status":"` + a + `"},{"title":"整理","status":"` + b + `"}]}`}
	}
	r.model.script(
		reply{tools: []toolUse{plan("doing", "todo")}},
		reply{tools: []toolUse{{"mofu_search", `{"query":"龟背竹"}`}, plan("done", "doing")}},
		reply{tools: []toolUse{{"mofu_ask", `{"choices":[{"title":"客厅","detail":"光线好"},{"title":"卧室"},{"title":"客厅"}]}`}}},
		reply{text: "想放在哪里？\n我好挑合适的"},
	)
	r.say("小明", "帮我挑一盆", mention)
	m, _ := r.final()
	if c := m.Process.Choices; len(c) != 2 || c[0].Detail != "光线好" || !strings.Contains(m.Text, "\n") {
		t.Errorf("应带上不重复的答案，话不拆成几条：%+v", m)
	}
	first := m.Process.Steps[0]
	if first.Icon != protocol.IconPlan || len(first.Plan) != 2 || first.Plan[0].Status != "ok" || first.Plan[1].Status != "" {
		t.Errorf("计划应只有一步，没说做完的不算做完：%+v", m.Process.Steps)
	}
	if m.Process.Model == "" || m.Process.Tokens == 0 || m.Process.MS == 0 {
		t.Errorf("应写明模型和用量：%+v", m.Process)
	}
	r.app.Chat.Wait(t.Context())

	config.Usage = false
	if err := r.app.Assistant.Settings.Save(t.Context(), r.siteID, config); err != nil {
		t.Fatal(err)
	}
	r.model.script(
		reply{tools: []toolUse{{"mofu_recommend", `{"compare":["价格","大小"],"items":[{"kind":"thing","title":"虎尾兰","reason":"耐旱","url":"https://made-up.example/1","values":["29"]},{"kind":"plant","title":"龟背竹","reason":"好养"}]}`}}},
		reply{text: "挑了两盆"},
	)
	r.say("小明", "推荐两盆", mention)
	m, _ = r.final()
	if p := m.Process.Picks; p == nil || len(p.Items) != 2 || p.Items[0].URL != "" || len(p.Items[0].Values) != 2 || p.Items[1].Kind != "thing" {
		t.Errorf("编的网址要去掉，项数要对齐：%+v", p)
	}
	if m.Process.Model != "" || m.Process.Tokens != 0 {
		t.Errorf("没有打开时不写模型和用量：%+v", m.Process)
	}
}

func TestRoomStops(t *testing.T) {
	r := controlled(t)
	long := strings.Repeat("浇水要看土。", 20)
	hold := make(chan struct{})
	defer close(hold)
	r.model.script(reply{text: long, hold: hold}, reply{text: "在呢"})
	r.say("小明", "详细讲讲浇水", mention)
	m := r.next()
	for m.Process.State == protocol.ProcessWorking {
		m = r.next()
	}
	if err := r.client.StopChat(t.Context(), protocol.ChatStop{RoomID: "r1", ID: "别的"}); err == nil {
		t.Error("编号不对时不能停下")
	}
	if err := r.client.StopChat(t.Context(), protocol.ChatStop{RoomID: "r1", ID: m.ID}); err != nil {
		t.Fatal(err)
	}
	end, _ := r.final()
	if end.Process.State != protocol.ProcessStopped || !end.Process.StoppedByUser || end.Process.Problem != "" || end.Text == "" {
		t.Errorf("应留下写出的部分并说明是有人停下的：%+v", end)
	}
	if err := r.client.StopChat(t.Context(), protocol.ChatStop{RoomID: "r1", ID: m.ID}); err == nil {
		t.Error("停过的不能再停")
	}
	r.app.Chat.Wait(t.Context())
	r.say("小明", "还在吗", mention)
	if m, _ := r.final(); m.Text != "在呢" {
		t.Errorf("停下后应能继续聊：%+v", m)
	}
}

func TestRoomAsksForApproval(t *testing.T) {
	r := controlled(t)
	r.addAgent(connect.Agent{Command: []string{os.Args[0]}, Env: map[string]string{fakeAgent: "1"}, Audience: assistant.Audience{Rooms: []string{assistant.AnyRoom}}})
	work := []reply{{tools: []toolUse{{"mofu_run_agent", `{"agent":"小码","task":"跑测试"}`}}}, {text: "跑完了"}}

	// 依次答复，返回问过的事和最后的样子。
	ask := func(who func(*protocol.ChatMessage), decisions ...protocol.Decision) (titles []string, last protocol.ChatOutgoing) {
		t.Helper()
		r.model.script(work...)
		r.say("小明", "跑一下测试", who)
		for {
			last = r.next()
			if a := last.Process.Approval; a != nil && (len(titles) == 0 || titles[len(titles)-1] != a.Title+a.Command) {
				titles = append(titles, a.Title+a.Command)
				in := protocol.ChatDecision{RoomID: "r1", UserID: "别人", Decision: decisions[len(titles)-1]}
				if r.client.DecideChat(t.Context(), a.ID, in) == nil {
					t.Error("别人不能代为答复")
				}
				in.UserID = "id-小明"
				if err := r.client.DecideChat(t.Context(), a.ID, in); err != nil {
					t.Fatal(err)
				}
			}
			if s := last.Process.State; s == protocol.ProcessDone || s == protocol.ProcessStopped {
				r.app.Chat.Wait(t.Context())
				return titles, last
			}
		}
	}
	titles, last := ask(byAdmin, protocol.DecideOnce, protocol.DecideAlways)
	if len(titles) != 2 || !strings.Contains(titles[1], "make test") {
		t.Fatalf("应先问要不要交给它，再问它要做的事：%v", titles)
	}
	got := map[string]protocol.Step{}
	for _, s := range last.Process.Steps {
		got[s.Icon] = s
	}
	if s := got[protocol.IconRun]; s.Output != "ok 全部通过" || s.Detail != "make test" || s.Status != "ok" {
		t.Errorf("应展示命令和输出：%+v", s)
	}
	if s := got[protocol.IconPlan]; len(s.Plan) != 2 || s.Plan[0].Status != "ok" || s.Plan[1].Status != "" {
		t.Errorf("应展示计划：%+v", s)
	}
	if s := got[protocol.IconEdit]; len(s.Files) != 1 || s.Files[0].Path != "a.go" || s.Files[0].Diff != " 一\n-二\n+三" || s.Files[0].Added != 1 {
		t.Errorf("应展示改动，不带完整路径：%+v", s)
	}
	if last.Process.Approval != nil {
		t.Error("有了决定后不再显示")
	}
	if titles, _ := ask(byAdmin, protocol.DecideReject); len(titles) != 1 {
		t.Errorf("同意过一直做的不再问，只同意一次的照样问：%v", titles)
	}
	if titles, _ := ask(mention); len(titles) != 0 {
		t.Errorf("不是管理员时不能用：%v", titles)
	}
}

// queued 收下排队的变化，直到 want 成立。其余更新交给 seen。
func (r *chatRoom) queued(want []string, seen func(protocol.ChatOutgoing)) {
	r.t.Helper()
	for {
		m := r.next()
		if m.Queue == nil {
			if seen != nil {
				seen(m)
			}
			continue
		}
		if slices.Equal(m.Queue.MessageIDs, want) {
			return
		}
	}
}

func TestRoomQueuesAndJumps(t *testing.T) {
	r := controlled(t)
	r.site.Hello.ChatQueue = true
	long := strings.Repeat("浇水要看土。", 20)
	hold := make(chan struct{})
	defer close(hold)
	r.model.script(reply{text: long, hold: hold}, reply{text: "三升"}, reply{text: "白色的"})
	first := r.say("小明", "详细讲讲浇水", mention)
	m := r.next()
	for m.Process == nil || m.Process.State == protocol.ProcessWorking {
		m = r.next()
	}
	// 已经在写了，后面的问题排队，不打断。
	second := r.say("小明", "盆要什么颜色", mention)
	r.queued([]string{second}, nil)
	third := r.say("小明", "一次浇多少", mention)
	r.queued([]string{second, third}, nil)
	other := r.say("小红", "有虎尾兰吗", mention)
	r.queued([]string{second, third, other}, nil)

	for _, id := range []string{first, other, "没有"} {
		if err := r.client.NextChat(t.Context(), protocol.ChatNext{RoomID: "r1", MessageID: id}); err == nil {
			t.Errorf("%s 不能插到前面", id)
		}
	}
	if err := r.client.NextChat(t.Context(), protocol.ChatNext{RoomID: "r1", MessageID: third}); err != nil {
		t.Fatal(err)
	}
	stopped := false
	r.queued([]string{second, other}, func(m protocol.ChatOutgoing) {
		stopped = stopped || m.Process != nil && m.Process.State == protocol.ProcessStopped && m.Process.StoppedByUser
	})
	if !stopped {
		t.Error("正在写的应停下")
	}
	answer := func() protocol.ChatOutgoing {
		for {
			if m := r.next(); m.Process != nil && m.Process.State == protocol.ProcessDone {
				return m
			}
		}
	}
	if m := answer(); m.Text != "三升" || m.ReplyTo != third {
		t.Errorf("应先回应插到前面的一条：%+v", m)
	}
	if m := answer(); m.Text != "白色的" || m.ReplyTo != second {
		t.Errorf("再按顺序回应：%+v", m)
	}
}

func TestRoomSaysWhyItEnded(t *testing.T) {
	r := controlled(t)
	r.model.script(reply{text: strings.Repeat("浇水要看土。", 20) + "然后", truncated: true}, reply{status: 500}, reply{status: 500}, reply{status: 500}, reply{status: 500})
	r.say("小明", "详细讲讲浇水", mention)
	if m, _ := r.final(); m.Process.State != protocol.ProcessStopped || m.Process.Reason != protocol.ReasonLength || !strings.HasSuffix(m.Text, "然后") {
		t.Errorf("写到上限时应留下写出的部分并说明：%+v", m)
	}
	r.app.Chat.Wait(t.Context())
	r.say("小明", "虎尾兰呢", mention)
	if m, _ := r.final(); m.Process.State != protocol.ProcessStopped || m.Process.Reason != protocol.ReasonModel {
		t.Errorf("模型没有响应时应说明：%+v", m)
	}
	r.app.Chat.Wait(t.Context())

	config, err := r.app.Assistant.Settings.Get(t.Context(), r.siteID)
	if err != nil {
		t.Fatal(err)
	}
	config.Limits.Tokens = 1
	if err := r.app.Assistant.Settings.Save(t.Context(), r.siteID, config); err != nil {
		t.Fatal(err)
	}
	r.say("小明", "还在吗", mention)
	if m, _ := r.final(); m.Process.State != protocol.ProcessStopped || m.Process.Reason != protocol.ReasonQuota || m.Process.ResetsAt == nil {
		t.Errorf("用量到上限时应说明什么时候恢复：%+v", m)
	}
}

func TestRoomShowsWhatItReads(t *testing.T) {
	r := controlled(t)
	r.model.script(reply{text: "看过了"})
	pdf := "data:application/pdf;base64," + base64.StdEncoding.EncodeToString([]byte("%PDF-1.4\n<</Type/Pages/Count 12>>"))
	asked := r.say("小明", "看看清单", func(m *protocol.ChatMessage) {
		m.Mentioned = true
		m.Files = []protocol.ChatFile{{Name: "清单.pdf", Data: pdf}, {Name: "备注.txt", Data: "data:text/plain;base64,aGk="}}
	})
	m, _ := r.final()
	i := slices.IndexFunc(m.Process.Steps, func(s protocol.Step) bool { return s.Icon == protocol.IconFile })
	want := []protocol.Attachment{{MessageID: asked, Name: "清单.pdf", Pages: 12}, {MessageID: asked, Name: "备注.txt"}}
	if i < 0 || !slices.Equal(m.Process.Steps[i].Attachments, want) {
		t.Errorf("应写明在读哪些文件、一共几页：%+v", m.Process.Steps)
	}
}

func TestRoomApprovalExpires(t *testing.T) {
	r := controlled(t)
	r.app.Chat.Scale = 0.0005
	r.addAgent(connect.Agent{Command: []string{os.Args[0]}, Env: map[string]string{fakeAgent: "1"}, Audience: assistant.Audience{Rooms: []string{assistant.AnyRoom}}})
	r.model.script(reply{tools: []toolUse{{"mofu_run_agent", `{"agent":"小码","task":"跑测试"}`}}}, reply{text: "没跑成"})
	r.say("小明", "跑一下测试", byAdmin)
	asked := ""
	for {
		m := r.next()
		if a := m.Process.Approval; a != nil {
			asked = a.UserID
		}
		if m.Process.State == protocol.ProcessStopped {
			if m.Process.Reason != protocol.ReasonApproval || m.Process.StoppedByUser {
				t.Errorf("没人同意时应说明：%+v", m.Process)
			}
			break
		}
	}
	if asked != "id-小明" {
		t.Errorf("应写明由谁决定：%q", asked)
	}
	r.app.Chat.Wait(t.Context())
	r.quiet()
}
