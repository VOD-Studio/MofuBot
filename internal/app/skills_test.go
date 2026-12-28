package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/connect"
)

func TestConversationSkills(t *testing.T) {
	r := newChatRoom(t)
	const steps = "先列确定的决定，再写还没解决的问题。"
	v := connect.Skill{
		Audience: assistant.Audience{Access: assistant.AccessUsers, Rooms: []string{r.siteID + "/" + r.room.ID}}, Enabled: true,
		Markdown: "---\nname: digest\ndescription: 会议提要\n---\n" + steps,
	}
	body, _ := json.Marshal(map[string][]connect.Skill{"skills": {v}})
	var out struct{ Settings connect.Settings }
	if code := r.admin("PUT", "connections/skills", body, &out); code != http.StatusOK || len(out.Settings.Skills) != 2 || out.Settings.Skills[1].Name != "digest" {
		t.Fatalf("导入技能失败：%d", code)
	}
	alice := r.user("alice")
	for _, run := range []func(){
		func() { alice.say("", "把这段讨论整理一下", nil) },
		func() { r.say("小明", "@Mofu 用 digest 整理刚才的讨论", mention); r.next() },
	} {
		r.model.script(reply{tools: []toolUse{{"mofu_use_skill", `{"name":"digest"}`}}}, reply{text: "今天的决定是去爬山"})
		run()
		if r.model.count() != 2 {
			t.Fatalf("没有完成一次技能读取：%d", r.model.count())
		}
		r.model.mu.Lock()
		first, _ := json.Marshal(r.model.requests[0])
		r.model.mu.Unlock()
		if strings.Contains(string(first), steps) || !strings.Contains(string(first), "会议提要") || !strings.Contains(r.model.lastMessages(), steps) {
			t.Error("模型应先看到目录，选中后才收到正文")
		}
	}
	r.say("小明", "@Mofu /技能", mention)
	if got := r.next().Text; !strings.Contains(got, "digest") || strings.Contains(got, steps) {
		t.Fatalf("技能目录：%s", got)
	}
	r.model.script(reply{text: "好"})
	r.guest("a").say("", "帮我整理", nil)
	if strings.Contains(r.model.lastMessages(), "会议提要") {
		t.Fatal("登录用户技能不应出现在访客的工具列表里")
	}
	if code := r.admin("PUT", "connections/skills", []byte(`{"skills":[]}`), nil); code != http.StatusOK {
		t.Fatal(code)
	}
	if strings.Contains(r.asks("小明", "再整理一次"), "mofu_use_skill") {
		t.Fatal("撤下后不应再提供技能工具")
	}
}
