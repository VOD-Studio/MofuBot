package app

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/protocol"
)

// 同一个网站下的平台账号和网站自己分开决定用哪些插件。
func TestPluginsTurnedOffInOnePlace(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	archive := pack(t, map[string][]byte{"probe/plugin.json": []byte(probeManifest), "probe/plugin": buildPlugin(t, "./testdata/probe")})
	if code := r.admin("POST", "plugins", archive, nil); code != http.StatusOK {
		t.Fatal(code)
	}
	r.configurePlugin(plugin.Settings{Enabled: true, Config: map[string]any{"key": "k"}})
	r.pluginState(plugin.StateRunning)
	v := r.connect(tg, nil)
	menu := func() string { return tg.read(func() string { return tg.menus["all_private_chats"] }) }
	r.eventually("菜单里有插件的命令", func() bool { return strings.Contains(menu(), `"card"`) })

	turn := func(place, on string) int {
		return r.admin("PUT", "places/"+place+"/plugins", []byte(`{"plugins":["my-probe"],"on":`+on+`}`), nil)
	}
	if code := turn("没有这个渠道", "false"); code != http.StatusNotFound {
		t.Errorf("不存在的渠道应报告找不到：%d", code)
	}
	if code := turn(v.ID, "false"); code != http.StatusOK {
		t.Fatal(code)
	}
	r.eventually("命令马上从菜单里去掉", func() bool { return !strings.Contains(menu(), `"card"`) && strings.Contains(menu(), `"help"`) })
	room := assistant.Scope{SiteID: r.siteID, Room: true, RoomID: "platform:" + v.ID + ":5"}
	if tools := r.app.Plugins.Tools(t.Context(), room); len(tools) != 0 {
		t.Errorf("关掉后也不应提供工具：%+v", tools)
	}
	here := func() bool {
		list, err := r.client.ChatCommands(t.Context(), protocol.ChatCommandsRequest{Room: r.room})
		return err == nil && slices.ContainsFunc(list, func(c protocol.ChatCommand) bool { return c.Name == "card" })
	}
	if !here() {
		t.Error("网站自己的聊天室不受影响")
	}
	turn(r.siteID, "false")
	turn(v.ID, "true")
	r.eventually("重新打开后回到菜单里", func() bool { return strings.Contains(menu(), `"card"`) })
	if here() {
		t.Error("在网站关掉后，网站的聊天室不应再列出")
	}

	// 删掉的渠道、卸载的插件不留下记录，重新安装后默认能用。
	turn(v.ID, "false")
	if err := r.app.Platforms.Delete(t.Context(), r.siteID, v.ID); err != nil {
		t.Fatal(err)
	}
	left := func() (n int) {
		if err := r.app.db.Read.QueryRow(`SELECT count(*) FROM plugin_places_off`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := left(); n != 1 {
		t.Errorf("应只剩网站那一条，还有 %d 条", n)
	}
	if err := r.app.Plugins.Remove(t.Context(), "my-probe"); err != nil {
		t.Fatal(err)
	}
	if n, off := left(), r.app.Plugins.OffAt(r.siteID); n != 0 || len(off) != 0 {
		t.Errorf("卸载后不应留下记录：%d %v", n, off)
	}
}
