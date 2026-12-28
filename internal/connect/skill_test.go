package connect

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/protocol"
)

func TestSkillAudienceAndRevocation(t *testing.T) {
	s, db, box := open(t)
	ctx := t.Context()
	admin := assistant.Scope{SiteID: "east", Identity: &protocol.Identity{Subject: "owner", Admin: true}}
	member := assistant.Scope{SiteID: "east", Identity: &protocol.Identity{Subject: "a"}}
	room := assistant.Scope{SiteID: "east", Room: true, RoomID: "r", MessageID: "m"}
	tool := func(scope assistant.Scope) *assistant.Tool { return find(t, s.Tools(ctx, scope), "mofu_use_skill") }
	if tool(admin) != nil || len(s.Commands(ctx, admin)) != 0 {
		t.Fatal("内置技能未启用时，即使是管理员也不能调用")
	}
	v := Skill{
		Enabled: true, Audience: assistant.Audience{Access: assistant.AccessAdmins, Sites: []string{"east"}, People: []string{"user:a"}, Rooms: []string{"east/r"}},
		Markdown: "\ufeff---\r\nname: digest\r\ndescription: >-\r\n  总结\r\n  会议\r\nallowed-tools: shell\r\n---\r\n先找出分歧。\r\n",
	}
	save := func(skills ...Skill) {
		t.Helper()
		if err := s.SaveSkills(ctx, skills); err != nil {
			t.Fatal(err)
		}
	}
	save(v)
	for _, scope := range []assistant.Scope{
		{SiteID: "east"},
		{SiteID: "east", Identity: &protocol.Identity{Subject: "b"}},
		{SiteID: "west", Identity: admin.Identity},
		{SiteID: "east", Room: true, RoomID: "r"},
		{SiteID: "east", Room: true, RoomID: "r", MessageID: "m", Comments: true},
		{SiteID: "east", Room: true, RoomID: "other", MessageID: "m"},
	} {
		if tool(scope) != nil {
			t.Errorf("不应给这里提供技能：%+v", scope)
		}
	}
	args := json.RawMessage(`{"name":"digest"}`)
	for _, scope := range []assistant.Scope{admin, member, room} {
		use := tool(scope)
		if use == nil || !use.ReadOnly || !use.External || !strings.Contains(use.Description, "总结 会议") || strings.Contains(use.Description, "分歧") || strings.Contains(string(use.Parameters), "mofubot-persona") {
			t.Fatalf("调用前仅公开允许的目录：%+v", use)
		}
		if got, err := use.Run(ctx, args); err != nil || got != "先找出分歧。" {
			t.Fatalf("正文：%q %v", got, err)
		}
		if _, err := use.Run(ctx, json.RawMessage(`{"name":"mofubot-persona"}`)); err == nil {
			t.Fatal("不能猜名字读取未开放的技能")
		}
	}
	commands := s.Commands(ctx, room)
	if len(commands) != 1 || commands[0].Name != "skills" {
		t.Fatalf("群里应能查看目录：%+v", commands)
	}
	if text, err := commands[0].Run(ctx, ""); err != nil || !strings.Contains(text, "digest：总结 会议") || strings.Contains(text, "分歧") || strings.Contains(text, "mofubot-persona") {
		t.Fatalf("越权或不完整的目录：%s %v", text, err)
	}
	old := tool(room)
	for _, change := range []func(*Skill){func(x *Skill) { x.Enabled = false }, func(x *Skill) { x.Rooms = []string{} }, func(x *Skill) { x.Markdown += "已修改" }} {
		changed := v
		change(&changed)
		save(changed)
		if _, err := old.Run(ctx, args); err == nil {
			t.Fatal("保存前拿到的工具不能读取已撤权或替换的技能")
		}
	}
	builtin := personaSkill
	builtin.Enabled, builtin.Markdown = true, "伪造内置文档"
	save(builtin, v)
	legacy := s.Settings()
	legacy.Skills = nil
	if _, err := s.Save(ctx, legacy); err != nil {
		t.Fatal(err)
	}
	reopened := New(db, box)
	defer reopened.Close()
	if err := reopened.Open(ctx); err != nil {
		t.Fatal(err)
	}
	list := reopened.Settings().Skills
	if len(list) != 2 || !list[0].Enabled || list[0].Markdown != personaSkill.Markdown || !list[1].available(room) || list[1].Name != "digest" {
		t.Fatal("旧客户端更新连接、重启后应保留自定义技能和内置开关，不接收伪造正文")
	}
}

func TestSkillValidationIsAtomic(t *testing.T) {
	s, _, _ := open(t)
	ctx := t.Context()
	doc := func(name string) Skill {
		return Skill{Enabled: true, Audience: assistant.Audience{Access: assistant.AccessUsers}, Markdown: "---\nname: " + name + "\ndescription: 校对\n---\n找错字"}
	}
	valid := doc("proofread")
	if err := s.SaveSkills(ctx, []Skill{valid}); err != nil {
		t.Fatal(err)
	}
	reject := func(reason string, list ...Skill) {
		t.Helper()
		if err := s.SaveSkills(ctx, list); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s 应拒绝：%v", reason, err)
		}
	}
	reject("未提供列表")
	for _, name := range []string{"../x", "a--b", strings.Repeat("x", 65), "mofubot-persona"} {
		reject("技能名 "+name, doc(name))
	}
	reject("重名", valid, valid)
	reject("重复内置技能", personaSkill, personaSkill)
	reject("未知范围", Skill{Markdown: valid.Markdown, Audience: assistant.Audience{Access: "unknown"}})
	for i, text := range []string{"纯文本", "---\nname: abc\n---\n正文", "---\nname: abc\ndescription: test\n---\n  ", valid.Markdown + strings.Repeat("a", 32<<10), valid.Markdown + "\x00", valid.Markdown + "\xff"} {
		v := valid
		v.Markdown = text
		reject(fmt.Sprintf("非法文档 %d", i), v)
	}
	many := make([]Skill, maxSkills)
	for i := range many {
		many[i] = doc(fmt.Sprintf("task-%d", i))
	}
	reject("加上内置技能后超出数量上限", many...)
	if got := s.Settings().Skills; len(got) != 2 || got[1].Markdown != valid.Markdown {
		t.Fatal("一次错误的导入不能清空已有技能")
	}
}
