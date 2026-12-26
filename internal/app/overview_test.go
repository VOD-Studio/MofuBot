package app

import (
	"net/http"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/overview"
	"github.com/VOD-Studio/mofubot/internal/platform"
)

// 首页按网站和平台账号分别汇总，私聊只说有过这件事。
func TestOverview(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	v := r.connect(tg, func(a *platform.Account) { a.Groups = true })
	r.model.script(reply{text: "私聊里的话"})
	tg.say(5, 5, "在吗")
	tg.next()
	r.model.script(reply{text: "群里的话"})
	tg.say(-100, 6, "@mofu_bot 你觉得呢", "entities", []map[string]any{{"type": "mention", "offset": 0, "length": 9}})
	tg.next()
	config, err := r.app.Assistant.Settings.Get(t.Context(), r.siteID)
	if err != nil {
		t.Fatal(err)
	}
	config.Widget.Enabled = true
	if err := r.app.Assistant.Settings.Save(t.Context(), r.siteID, config); err != nil {
		t.Fatal(err)
	}
	r.model.script(reply{text: "网站里的话"})
	r.user("alice").say("", "你好", nil)
	if _, err := r.app.Assistant.DB.Write.ExecContext(t.Context(), `INSERT INTO learned (id, site_id, room_id, kind, subject, content, updated_at) VALUES ('l1', ?, 'g', 'term', '开背', '叶子裂开', 0)`, r.siteID); err != nil {
		t.Fatal(err)
	}
	var out overview.Overview
	r.eventually("都记下来", func() bool {
		out = overview.Overview{}
		return r.admin(http.MethodGet, "overview?offset=480", nil, &out) == http.StatusOK && out.Said[v.ID] == 2 && out.Said[r.siteID] == 1
	})
	if len(out.Said) != 2 || out.Pending[r.siteID] != 1 || len(out.Recent) != 2 {
		t.Fatalf("汇总不正确：%+v", out)
	}
	for _, e := range out.Recent {
		if e.Place != v.ID || e.Kind != "said" || e.Text == "私聊里的话" {
			t.Errorf("不应出现这一条：%+v", e)
		}
	}
	if out.Recent[0].Text != "群里的话" && out.Recent[1].Text != "群里的话" {
		t.Errorf("应列出群里说的话：%+v", out.Recent)
	}
}
