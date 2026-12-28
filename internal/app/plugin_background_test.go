package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/plugin"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

func (r *chatRoom) installLaborer() {
	r.t.Helper()
	archive := pack(r.t, map[string][]byte{
		"plugin": buildPlugin(r.t, "./testdata/laborer"),
		"plugin.json": []byte(`{"id":"laborer","name":"Laborer","version":"1","protocol":1,"command":["./plugin"],"requires":["` + sdk.FeatureBackground + `","` + sdk.FeatureHealth + `"],
			"permissions":[{"id":"storage"},{"id":"notify"}]}`),
	})
	if code := r.admin("POST", "plugins", archive, nil); code != 200 {
		r.t.Fatal(code)
	}
	if code := r.admin("PUT", "plugins/laborer", []byte(`{"enabled":true,"access":"all"}`), nil); code != 200 {
		r.t.Fatal(code)
	}
	r.eventually("启动", r.laboring)
}

func (r *chatRoom) laboring() bool {
	v, _ := r.app.Plugins.Get("laborer")
	return v.State == plugin.StateRunning
}

func (r *chatRoom) laborerLog() string {
	lines, _ := r.app.Plugins.Logs("laborer")
	return strings.Join(lines, "\n")
}

// 返回以后还能读写本人的数据、通知本人，别人的碰不到。
func TestPluginBackground(t *testing.T) {
	r := newChatRoom(t)
	r.app.Plugins.SetNow(func() time.Time { return time.Date(2026, 12, 28, 4, 0, 0, 0, time.UTC) })
	r.installLaborer()
	said := func(u as, text string) string { t.Helper(); return last(t, u.say("", text, nil), "done").Text }
	alice := r.user("alice")
	if got := said(alice, "/later"); got != "开始做" {
		t.Fatal(got)
	}
	r.eventually("返回以后做完", func() bool { return said(alice, "/draft") == "草稿 做好了 1 <nil>" })
	if got := said(r.user("bob"), "/draft"); got != "草稿 " {
		t.Errorf("写进了别人的：%s", got)
	}
}

// 数据来源的检查只记变化，日志写进文件，重启后接着看，卸载后不留下。
func TestPluginHealthAndLogs(t *testing.T) {
	r := newChatRoom(t)
	r.installLaborer()
	checked := func(times int) func() bool {
		return func() bool {
			return r.laboring() && strings.Count(r.laborerLog(), "坏的来源 有问题：连不上") == times
		}
	}
	r.eventually("检查过", checked(1))
	if code := r.admin("POST", "plugins/laborer/restart", nil, nil); code != 200 {
		t.Fatal(code)
	}
	r.eventually("重启后又检查过", checked(2))
	if strings.Contains(r.laborerLog(), "好的来源") {
		t.Error("没有变化的不用写")
	}
	file := filepath.Join(r.dataDir, "plugin-logs", "laborer.log")
	if raw, err := os.ReadFile(file); err != nil || strings.Count(string(raw), "坏的来源") != 2 {
		t.Errorf("%s %v", raw, err)
	}
	if code := r.admin("DELETE", "plugins/laborer", nil, nil); code != 200 && code != 204 {
		t.Fatal(code)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("卸载后还留着日志", err)
	}
}

// 占用太多内存的插件会停下来重启，并说明原因。
func TestPluginMemory(t *testing.T) {
	r := newChatRoom(t)
	r.app.Plugins.Memory = 100
	r.installLaborer()
	alice := r.user("alice")
	go alice.say("", "/eat", nil)
	deadline := time.Now().Add(20 * time.Second)
	for !strings.Contains(r.laborerLog(), "占用的内存超过了 100 MB") {
		if time.Now().After(deadline) {
			t.Fatal(r.laborerLog())
		}
		time.Sleep(100 * time.Millisecond)
	}
	r.eventually("重启", r.laboring)
}
