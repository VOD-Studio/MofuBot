package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/protocol"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

// installTicker 装上在后台做事的测试插件，optional 是没有给的权限。
func (r *chatRoom) installTicker(optional ...string) {
	r.t.Helper()
	permissions := []string{sdk.PermissionStorage, sdk.PermissionSchedule, sdk.PermissionNotify, sdk.PermissionRooms}
	for n, id := range permissions {
		permissions[n] = `{"id":"` + id + `"` + map[bool]string{true: `,"optional":true`}[slices.Contains(optional, id)] + `}`
	}
	archive := pack(r.t, map[string][]byte{
		"plugin": buildPlugin(r.t, "./testdata/ticker"),
		"plugin.json": []byte(`{"id":"ticker","name":"Ticker","version":"1","protocol":1,"command":["./plugin"],"requires":["tasks/1"],"permissions":[` + strings.Join(permissions, ",") + `],"ui":[
			{"id":"home","at":"app","audience":"user","title":"Home"}]}`),
	})
	if code := r.admin("POST", "plugins", archive, nil); code != 200 {
		r.t.Fatal(code)
	}
	if code := r.admin("PUT", "plugins/ticker", []byte(`{"enabled":true,"access":"all"}`), nil); code != 200 {
		r.t.Fatal(code)
	}
	r.eventually("启动", func() bool { v, _ := r.app.Plugins.Get("ticker"); return v.State == plugin.StateRunning })
}

func (r *chatRoom) tickerLog() string {
	lines, _ := r.app.Plugins.Logs("ticker")
	return strings.Join(lines, "\n")
}

// 定时任务到时间才做，重启不会多做；返回以后还能接着写本人的数据；检查结果和日志重启后还在。
func TestPluginSchedules(t *testing.T) {
	r := newChatRoom(t)
	r.installTicker()
	alice := r.user("alice")
	said := func(text string) string { t.Helper(); return last(t, alice.say("", text, nil), "done").Text }
	r.eventually("第一次马上做", func() bool { return said("/runs") == "执行过 1 次" })
	if code := r.admin("POST", "plugins/ticker/restart", nil, nil); code != 200 {
		t.Fatal(code)
	}
	r.eventually("重启", func() bool {
		v, _ := r.app.Plugins.Get("ticker")
		return v.State == plugin.StateRunning && strings.Count(r.tickerLog(), "坏的来源 有问题：连不上") == 2
	})
	if got := said("/runs"); got != "执行过 1 次" {
		t.Errorf("还没到时间：%s", got)
	}
	if strings.Contains(r.tickerLog(), "好的来源") {
		t.Error("没有变化的不用写")
	}
	if got := said("/later"); got != "开始做" {
		t.Error(got)
	}
	r.eventually("返回以后做完", func() bool { return said("/draft") == "草稿 做好了" })
	if got := last(t, r.user("bob").say("", "/draft", nil), "done").Text; got != "草稿 " {
		t.Errorf("写进了别人的：%s", got)
	}
}

// 没有给的权限用不了，也不影响别的功能。
func TestPluginTasksWithoutPermission(t *testing.T) {
	r := newChatRoom(t)
	r.installTicker(sdk.PermissionSchedule, sdk.PermissionNotify, sdk.PermissionRooms)
	alice := r.user("alice")
	if got := last(t, alice.say("", "/runs", nil), "done").Text; got != "执行过 0 次" || !strings.Contains(r.tickerLog(), "没有 schedule 权限") {
		t.Errorf("%s %s", got, r.tickerLog())
	}
	if got := last(t, alice.say("", "/tell", nil), "done").Text; !strings.Contains(got, "没有 notify 权限") {
		t.Error(got)
	}
	r.say("小明", "随便说说", nil)
	r.say("小明", "/lines", nil)
	if got := r.next().Text; got != "听到" {
		t.Errorf("%q", got)
	}
}

// 群里每句话按先后交给插件，私聊、机器人和其他程序说的不算，别的群看不到。
func TestPluginHearsRooms(t *testing.T) {
	r := newChatRoom(t)
	r.installTicker()
	r.say("小明", "早", nil)
	r.say("小红", "早呀", nil)
	r.say("通知程序", "部署好了", func(m *protocol.ChatMessage) { m.Sender.Automated = true })
	r.eventually("都听到了", func() bool {
		r.say("小明", "/lines", nil)
		return r.next().Text == "听到 小明：早|小红：早呀|"
	})
	r.room = protocol.ChatRoom{ID: "r2", Name: "别的群"}
	r.say("小明", "/lines", nil)
	if got := r.next().Text; got != "听到" {
		t.Errorf("%q", got)
	}
}

// 只能通知用过的人，本人能关掉，每天有上限，通知带着打开应用的网址。
func TestPluginNotices(t *testing.T) {
	r := newChatRoom(t)
	r.installTicker()
	alice, bob := r.user("alice"), r.user("bob")
	said := func(u as, text string) string { t.Helper(); return last(t, u.say("", text, nil), "done").Text }
	unread := func(u as) (text string) {
		t.Helper()
		var out struct {
			ID string `json:"conversation_id"`
		}
		_ = json.NewDecoder(u.request("GET", "/notices", nil).Body).Decode(&out)
		if out.ID == "" {
			return ""
		}
		var page struct{ Messages []struct{ Text string } }
		_ = json.NewDecoder(u.request("GET", "/conversations/"+out.ID, nil).Body).Decode(&page)
		for _, m := range page.Messages {
			text += m.Text + "|"
		}
		return text
	}
	if got := said(alice, "/tell user "+r.siteID+" user:bob"); got != "结果 false unknown" {
		t.Errorf("没有用过的人不能打扰：%s", got)
	}
	if got := said(alice, "/tell"); got != "结果 true" {
		t.Fatal(got)
	}
	got := unread(alice)
	if !strings.HasPrefix(got, "该看了\nhttps://plants.example") || !strings.Contains(got, "/notify off ticker") {
		t.Errorf("%q", got)
	}
	said(bob, "/runs")
	if got := said(alice, "/tell user "+r.siteID+" user:bob"); got != "结果 true" {
		t.Errorf("用过以后可以：%s", got)
	}
	if got := said(bob, "/notify"); !strings.HasPrefix(got, "Ticker：开着") {
		t.Error(got)
	}
	if got := said(bob, "/notify off ticker"); got != "Ticker不会再通知你了" {
		t.Error(got)
	}
	if got := said(alice, "/tell user "+r.siteID+" user:bob"); got != "结果 false off" {
		t.Error(got)
	}
	if got := said(bob, "/tell"); got != "结果 false off" {
		t.Error(got)
	}
	for range 19 {
		if got := said(alice, "/tell"); got != "结果 true" {
			t.Fatal(got)
		}
	}
	if got := said(alice, "/tell"); got != "结果 false limit" {
		t.Error(got)
	}
	if n := strings.Count(unread(alice), "该看了"); n != 20 {
		t.Errorf("都写在同一段对话里：%d", n)
	}
	if got := last(t, r.guest("a").say("", "/tell", nil), "done").Text; got != "结果 false unknown" {
		t.Errorf("访客换了浏览器就找不到了：%s", got)
	}

	r.say("小明", "/tell room", nil)
	if a, b := r.next().Text, r.next().Text; a != "该看了" && b != "该看了" {
		t.Errorf("%q %q", a, b)
	}
	if got := said(alice, "/tell room "+r.siteID+" room:r9"); got != "结果 false unknown" {
		t.Errorf("没有用过的群：%s", got)
	}
	if err := r.app.Plugins.TurnAt(t.Context(), r.siteID, []string{"ticker"}, false); err != nil {
		t.Fatal(err)
	}
}

// 在平台的私聊里用过的，通知也发到那里，打开应用要经过机器人，不会带着很快过期的登录网址。
func TestPluginNoticesOnPlatforms(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	r.app.Portal.Address = "https://mofu.example"
	r.connect(tg, nil)
	r.installTicker()
	tg.say(5, 5, "/tell")
	first, second := tg.next()["text"].(string), tg.next()["text"].(string)
	if strings.HasPrefix(first, "结果") {
		first, second = second, first
	}
	if !strings.HasPrefix(first, "该看了\nhttps://t.me/mofu_bot?start=app-") || second != "结果 true" {
		t.Errorf("%q %q", first, second)
	}
	tg.say(5, 5, "/notify off ticker")
	if got := tg.next()["text"]; got != "Ticker不会再通知你了" {
		t.Error(got)
	}
	tg.say(5, 5, "/tell")
	if got := tg.next()["text"]; got != "结果 false off" {
		t.Error(got)
	}
}

// 占用太多内存的插件会停下来重启，并说明原因。
func TestPluginMemory(t *testing.T) {
	r := newChatRoom(t)
	r.app.Plugins.Memory = 100
	r.installTicker()
	alice := r.user("alice")
	go alice.say("", "/eat", nil)
	deadline := time.Now().Add(20 * time.Second)
	for !strings.Contains(r.tickerLog(), "占用的内存超过了 100 MB") {
		if time.Now().After(deadline) {
			t.Fatal(r.tickerLog())
		}
		time.Sleep(100 * time.Millisecond)
	}
	r.eventually("重启", func() bool { v, _ := r.app.Plugins.Get("ticker"); return v.State == plugin.StateRunning })
}
