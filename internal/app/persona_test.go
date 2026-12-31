package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/chat"
	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/protocol"
)

func TestPresetPersonas(t *testing.T) {
	h := newHarness(t)
	var out struct {
		Presets []struct{ ID, Name string } `json:"presets"`
	}
	if code := h.admin("GET", "personas", nil, &out); code != http.StatusOK || len(out.Presets) < 5 {
		t.Fatalf("缺少内置人设：%d %+v", code, out)
	}
	for _, p := range out.Presets {
		got, err := h.app.Assistant.Personas.Get(t.Context(), p.ID)
		if err != nil || got.Name != p.Name {
			t.Fatalf("内置人设不能选用：%+v %v", got, err)
		}
		if _, err := h.app.Assistant.Personas.Save(t.Context(), got); err == nil {
			t.Fatal("内置人设不应能改写")
		}
		got.ID = ""
		if _, err := h.app.Assistant.Personas.Save(t.Context(), got); err != nil {
			t.Fatalf("内置人设 %s 复制后不能保存：%v", got.Name, err)
		}
	}
}

func TestDraftPersona(t *testing.T) {
	h := newHarness(t)
	h.model.background = map[string]string{"编写人设卡": `{"name":"阿喵","identity":"你是猫娘","style":"毒舌","humor":"给物件起古怪的收件人名","familiarity":"不把刚认识的人叫熟客","states":[" ","炸毛"],"state_chance":3,"suggestions":["1","2","3","4","5","6","7"]}`}
	var p persona.Persona
	if code := h.admin("POST", "persona-drafts", []byte(`{"idea":"毒舌猫娘"}`), &p); code != http.StatusOK {
		t.Fatal(code)
	}
	if p.Name != "阿喵" || p.ID != "" || len(p.States) != 1 || p.StateChance != 1 || len(p.Suggestions) != 6 {
		t.Fatalf("没有整理模型的输出：%+v", p)
	}
	if p.Humor != "给物件起古怪的收件人名" || p.Familiarity != "不把刚认识的人叫熟客" {
		t.Fatalf("新卡没有保留相处设定：%+v", p)
	}
	p = persona.Persona{}
	h.model.background["编写人设卡"] = `{"humor":"给人起外号","familiarity":[]}`
	h.model.during = func() {
		h.model.background["编写人设卡"] = `{"id":"other","style":"温柔","avatar":"fake","sticker_groups":["fake"],"voice_ids":{"m":"fake"},"reactions":"被纠正会道谢","examples":"正例：这次是我看错了。","familiarity":"","participation":{"listen":"","selective":"收到新邮票时"}}`
	}
	if code := h.admin("POST", "persona-drafts", []byte(`{"idea":"说话温柔一点，改成被纠正会道谢并配一句示例，换一个有补充才接的话题，清空通常只听和熟悉过程","base":{"id":"p1","name":"阿喵","avatar":"data:image/png;base64,AA==","identity":"你是猫娘","interests":"收集邮票","perspective":"先看邮戳","participation":{"eager":"纪念封","listen":"旅游"},"humor":"给物件起怪名","familiarity":"只在对方先认出你时回指上次","voice":"软软的","voice_ids":{"m":"voc_secret"},"sticker_groups":["pack_secret"]}}`), &p); code != http.StatusOK {
		t.Fatal(code)
	}
	if p.ID != "p1" || p.Name != "阿喵" || p.Avatar == "" || p.Identity != "你是猫娘" || p.Style != "温柔" || p.Voice != "软软的" || p.VoiceIDs["m"] != "voc_secret" {
		t.Fatalf("修改时丢了原来的内容：%+v", p)
	}
	if p.Perspective != "先看邮戳" || p.Participation != (persona.Participation{Eager: "纪念封", Selective: "收到新邮票时"}) {
		t.Fatalf("局部改写不能丢失未改的偏好，也不能复活已清空的偏好：%+v", p.Participation)
	}
	if p.Humor != "给物件起怪名" || p.Familiarity != "" {
		t.Fatalf("改写失败的第一次回答不能覆盖原有幽默，明确清空的熟悉过程也不能保留：%+v", p)
	}
	if p.Interests != "收集邮票" || p.Reactions != "被纠正会道谢" || !strings.Contains(p.Examples, "看错") || p.Avatar == "fake" || len(p.StickerGroups) != 1 || p.StickerGroups[0] != "pack_secret" {
		t.Fatalf("改写应保留未改动的字段、本机素材绑定：%+v", p)
	}
	if seen := h.model.seen["编写人设卡"]; !strings.Contains(seen, `\"state_chance\":0`) || !strings.Contains(seen, `\"sticker_chance\":0`) {
		t.Fatal("禁用心情或表情时，原卡的零值不能在改写前丢失")
	}
	if seen := h.model.seen["编写人设卡"]; strings.Contains(seen, "base64") || strings.Contains(seen, "voc_secret") || strings.Contains(seen, "pack_secret") || !strings.Contains(seen, "收集邮票") {
		t.Fatal("应提供原有的人设，不应把头像、音色编号或素材地址发给模型")
	}
	if code := h.admin("POST", "persona-drafts", []byte(`{"idea":" "}`), nil); code != http.StatusBadRequest {
		t.Fatal(code)
	}
}

func TestRehearsal(t *testing.T) {
	r := newChatRoom(t)
	send := func(body string, out any) int {
		return r.admin("POST", "rehearsals", []byte(body), out)
	}
	r.model.script(reply{text: "哼，才不是等你\n坐吧"})
	var out chat.Rehearsal
	body := `{"site":"` + r.siteID + `","persona":{"name":"阿喵","identity":"你是猫娘","style":"毒舌","interests":"翻旧相册","perspective":"总看照片里谁缺席","participation":{"avoid":"不参与晒图"},"reactions":"害羞就岔开话题","examples":"正例：先喝杯热茶吧。","group":"在群里不打招呼","private":"单聊先问好"},"messages":[{"text":"我回来了"},{"self":true,"text":"谁啊"},{"text":"是我"}]}`
	if code := send(body, &out); code != http.StatusOK || len(out.Texts) != 2 {
		t.Fatalf("%d %+v", code, out)
	}
	seen := r.model.lastMessages()
	if !strings.Contains(seen, "你是猫娘") || !strings.Contains(seen, "你：谁啊") || strings.Contains(seen, "place_order") || strings.Contains(seen, "在群里不打招呼") {
		t.Fatalf("应使用未保存的人设和前文，且只有公开的只读功能：%s", seen)
	}
	if strings.Contains(seen, "不参与晒图") {
		t.Fatal("群聊选择不插话的话题不该限制私聊")
	}
	for _, phrase := range []string{"翻旧相册", "总看照片里谁缺席", "害羞就岔开话题", "先喝杯热茶吧", "单聊先问好"} {
		if !strings.Contains(seen, phrase) {
			t.Errorf("试聊应使用一对一场景和新卡的%s", phrase)
		}
	}
	r.quiet()
	if rooms, _ := r.app.Chat.Rooms(t.Context(), r.siteID); len(rooms) != 0 {
		t.Fatalf("试聊不应留下聊天室：%+v", rooms)
	}
	for _, bad := range []string{
		`{"site":"` + r.siteID + `","persona":{"name":"阿喵","identity":"x","style":"y"},"messages":[]}`,
		`{"site":"` + r.siteID + `","persona":{"name":"阿喵","identity":"x","style":"y"},"messages":[{"self":true,"text":"我"}]}`,
		`{"site":"` + r.siteID + `","persona":{},"messages":[{"text":"在吗"}]}`,
	} {
		if code := send(bad, nil); code != http.StatusBadRequest {
			t.Fatalf("应当拒绝 %s：%d", bad, code)
		}
	}
}

func TestJudgeDraftWithoutSwitching(t *testing.T) {
	r := newChatRoom(t)
	path := "sites/" + r.siteID + "/judgements"
	const draft = `{"persona":{"name":"阿喵","participation":{"listen":"出门旅行"}},"lines":[{"name":"小红","text":"周六去海边，还有"}]}`
	r.model.reply("没有人点名叫你", `{"action":"wait","why":"她还没说完"}`)
	var out chat.Judgement
	if status := r.admin("POST", path, []byte(draft), &out); status != http.StatusOK || !out.Wait || out.Speak || out.Why != "她还没说完" {
		t.Fatalf("等待不应算主动接话或无效结果：%d %+v", status, out)
	}
	p, err := r.app.Chat.Persona(t.Context(), r.siteID, "")
	if err != nil || p.ID != persona.Default().ID {
		t.Fatalf("旁听草稿不应切换在岗角色：%s %v", p.ID, err)
	}
	if status := r.admin("POST", path, []byte(strings.Replace(draft, "阿喵", "", 1)), nil); status != http.StatusBadRequest {
		t.Fatalf("不应把无名草稿当作在岗角色：%d", status)
	}
	for _, invalid := range []string{`{}`, `{"action":"reply","message":2}`} {
		r.model.reply("没有人点名叫你", invalid)
		if status := r.admin("POST", path, []byte(draft), nil); status != http.StatusBadGateway {
			t.Fatalf("模型给出无效判断时不能冒充沉默：%d", status)
		}
	}
}

// TestSwitchPersona 换人设后马上生效，网站上的账号跟着改名。
func TestSwitchPersona(t *testing.T) {
	r := newChatRoom(t)
	introduced := func(want string) {
		t.Helper()
		select {
		case p := <-r.profiles:
			if p.Name != want || !strings.HasPrefix(p.Avatar, "data:image/webp;base64,") {
				t.Fatalf("应改名为 %s 并附带内置头像：%+v", want, p)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("没有通知网站改名")
		}
	}
	self := func(name, text string) {
		r.say(name, text, func(m *protocol.ChatMessage) { m.Sender.Self, m.Sender.Automated = true, true })
	}
	r.say("旧我", "哼，懒得理你", func(m *protocol.ChatMessage) { m.Sender.Self, m.SentAt = true, time.Now().Add(-time.Hour) })
	id := persona.Presets()[0].ID
	if code := r.admin("PUT", "sites/"+r.siteID+"/persona", []byte(`{"persona_id":"`+id+`"}`), nil); code != http.StatusOK {
		t.Fatal(code)
	}
	introduced(persona.Presets()[0].Name)

	// 改内置人设会另存一份，由它接着当值，拉满情绪起伏马上看得出来。
	copied := persona.Presets()[0]
	copied.ID, copied.StateChance, copied.States = "", 1, []string{"饿得走不动"}
	raw, _ := json.Marshal(struct {
		persona.Persona
		Replaces string `json:"replaces"`
	}{copied, id})
	if code := r.admin("PUT", "personas", raw, nil); code != http.StatusOK {
		t.Fatal(code)
	}
	introduced(copied.Name)
	var library struct {
		OnDuty map[string]struct {
			Persona string
			Mood    struct{ Text string }
		} `json:"on_duty"`
	}
	if code := r.admin("GET", "personas", nil, &library); code != http.StatusOK || library.OnDuty[r.siteID].Persona == id || library.OnDuty[r.siteID].Mood.Text != "饿得走不动" {
		t.Fatalf("应由另存的人设当值：%d %+v", code, library)
	}

	time.Sleep(time.Second) // 消息时间只精确到秒
	self("旧账号名", "来了来了")
	r.model.reply("此刻的心情", `{"mood":"被夸了，有点得意"}`)
	r.model.script(reply{text: "在"}, reply{text: "嗯哼"})
	r.say("小明", "你今天真厉害", mention)
	r.next()
	seen := r.model.lastMessages()
	for _, want := range []string{"你（换人设之前）：哼，懒得理你", "你：来了来了", "饿得走不动", "你在这里的账号名是「旧账号名」", "你的名字是" + copied.Name} {
		if !strings.Contains(seen, want) {
			t.Errorf("提示里缺少 %s：%s", want, seen)
		}
	}
	r.app.Chat.Wait(t.Context())
	r.say("小明", "再说一句听听", mention)
	r.next()
	if !strings.Contains(r.model.lastMessages(), "被夸了，有点得意") {
		t.Error("心情应随聊天变化")
	}
}

// 人设写在很长的规则之前，开口前再提一次说话方式。
func TestPersonaIsRepeatedRightBeforeSpeaking(t *testing.T) {
	r := newChatRoom(t)
	r.model.script(reply{text: "在呀"})
	r.say("小明", "在吗", mention)
	r.next()
	seen := r.model.lastMessages()
	if rules, last := strings.LastIndex(seen, "在叫你"), strings.LastIndex(seen, "的说话方式："); last < rules {
		t.Fatalf("说话方式应在这次情况的后面：%s", seen)
	}
}
