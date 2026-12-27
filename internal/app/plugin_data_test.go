package app

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/internal/pluginstore"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

// 保存的数据按人分开，权限由 MofuBot 执行，换版本不成时程序、设置和数据都回到原样。
func TestPluginData(t *testing.T) {
	h := newHarness(t)
	program := buildPlugin(t, "./testdata/keeper")
	build := func(version, extra, mode string) []byte {
		return pack(t, map[string][]byte{"plugin": program, "mode": []byte(mode), "plugin.json": []byte(`{"id":"keeper","name":"Keeper","version":"` + version + `","author":"A","protocol":1,"command":["./plugin"]` + extra + `}`)})
	}
	storage := `,"permissions":[{"id":"storage"},{"id":"users.read","optional":true},{"id":"from-the-future","optional":true}]`
	install := func(path string, archive []byte) (int, plugin.View) {
		t.Helper()
		var v plugin.View
		return h.admin("POST", path, archive, &v), v
	}
	save := func(s plugin.Settings) {
		t.Helper()
		s.Enabled, s.Access = true, assistant.AccessAll
		raw, _ := json.Marshal(s)
		if code := h.admin("PUT", "plugins/keeper", raw, nil); code != 200 {
			t.Fatal(code)
		}
		h.eventually("启动", func() bool { v, _ := h.app.Plugins.Get("keeper"); return v.State == plugin.StateRunning })
	}
	alice, bob := h.user("alice"), h.user("bob")
	run := func(u as, command string) string {
		t.Helper()
		h.model.script(reply{text: "模型的话"})
		return last(t, u.say("", command, nil), assistant.EventDone).Text
	}
	expect := func(u as, command, want string) {
		t.Helper()
		if got := run(u, command); !strings.Contains(got, want) {
			t.Errorf("%s：想要 %q，得到 %q", command, want, got)
		}
	}
	version := func(want string) {
		t.Helper()
		if v, _ := h.app.Plugins.Get("keeper"); v.Manifest.Version != want || v.State != plugin.StateRunning || !v.Settings.Enabled {
			t.Errorf("应运行版本 %s：%s %s %s", want, v.Manifest.Version, v.State, v.Error)
		}
	}

	for extra, why := range map[string]string{
		`,"requires":["ui.hologram/9"]`: "缺少离不开的能力", `,"permissions":[{"id":"root"}]`: "不认识的权限",
		`,"data_version":1`: "没有申请保存数据", `,"permissions":[{"id":"storage"},{"id":"storage"}]`: "重复的权限",
	} {
		if code, _ := install("plugins", build("1", extra, "")); code != 400 {
			t.Errorf("%s 时不应安装：%d", why, code)
		}
	}

	if code, v := install("plugins", build("1.0.0", `,"requires":["storage/1"],"data_version":1`+storage, "")); code != 200 || len(v.Settings.Granted) != 0 {
		t.Fatalf("%d %+v", code, v)
	}
	save(plugin.Settings{})
	t.Run("数据按人分开", func(t *testing.T) {
		expect(alice, "/note 浇水", "好")
		expect(alice, "/note", "true 浇水")
		expect(bob, "/note", "false")
		expect(bob, "/forge", "只有更新数据格式时才能指定归属")
		expect(alice, "/note", "true 浇水")
		expect(alice, "/board 公告", "不在聊天室里")
		expect(alice, "/late", "记住了")
		expect(bob, "/late", "这次调用已经结束")
	})
	t.Run("只能用得到同意的权限", func(t *testing.T) {
		expect(alice, "/think", "插件没有 models 权限")
		expect(alice, "/everyone", "需要 users.read 权限")
		save(plugin.Settings{Granted: []string{"users.read", "from-the-future", "models"}})
		expect(bob, "/note 买菜", "好")
		expect(alice, "/everyone", "2 [storage users.read]")
		save(plugin.Settings{})
		expect(alice, "/everyone", "2 [storage users.read]")
	})

	t.Run("备份里有完整的数据", func(t *testing.T) {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, h.url+"/v1/admin/backup", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		zip, err := gzip.NewReader(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		for r := tar.NewReader(zip); ; {
			entry, err := r.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if raw, err := io.ReadAll(r); entry.Name == "plugin-store/keeper/data.db" {
				if err = errors.Join(err, os.MkdirAll(filepath.Join(dir, "keeper"), 0o750), os.WriteFile(filepath.Join(dir, "keeper", "data.db"), raw, 0o600)); err != nil {
					t.Fatal(err)
				}
			}
		}
		saved := pluginstore.New(dir)
		defer func() { _ = saved.Close() }()
		out, err := saved.List(t.Context(), "keeper", nil, sdk.StorageListParams{StorageRef: sdk.StorageRef{Scope: sdk.PerUser}, Collection: "notes"})
		if err != nil || len(out.Entries) != 2 || string(out.Entries[0].Value) != `"浇水"` {
			t.Errorf("%+v %v", out, err)
		}
	})

	next := `,"data_version":2` + storage
	t.Run("升级不成时换回去", func(t *testing.T) {
		for _, mode := range []string{"bad-start", "bad-migrate"} {
			if code, _ := install("plugins", build("2.0.0", next, mode)); code != 400 {
				t.Errorf("%s 应说明没有换成：%d", mode, code)
			}
			version("1.0.0")
			expect(alice, "/note", "true 浇水")
			if got := run(alice, "/note"); strings.Contains(got, "更新") {
				t.Errorf("%s 数据没有换回去：%s", mode, got)
			}
		}
		if lines, _ := h.app.Plugins.Logs("keeper"); !strings.Contains(strings.Join(lines, "\n"), "版本 2.0.0 没有启动成功，已换回") {
			t.Errorf("日志里应说明换回去了：%v", lines)
		}
	})
	t.Run("升级更新数据，换回旧版要先同意", func(t *testing.T) {
		if code, _ := install("plugins", build("2.0.0", next, "")); code != 200 {
			t.Fatal(code)
		}
		version("2.0.0")
		expect(alice, "/note", "浇水（从 1 更新）")
		expect(alice, "/note ！", "好")
		old := build("1.0.0", `,"data_version":1`+storage, "")
		if code, _ := install("plugins", old); code != 400 {
			t.Errorf("旧版读不了新的数据，应先问：%d", code)
		}
		version("2.0.0")
		if code, _ := install("plugins?restore=1", build("1.0.0", `,"data_version":1`+storage, "bad-start")); code != 400 {
			t.Errorf("旧版起不来时也应换回去：%d", code)
		}
		version("2.0.0")
		expect(alice, "/note", "浇水（从 1 更新）！")
		if code, _ := install("plugins?restore=1", old); code != 200 {
			t.Fatal(code)
		}
		version("1.0.0")
		if got := run(alice, "/note"); got != "true 浇水" {
			t.Errorf("应回到升级前：%q", got)
		}
	})
}
