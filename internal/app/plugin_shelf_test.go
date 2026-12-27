package app

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/plugin"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

const tinyPNG = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"

// 图片、上传、入口的摆放、安装前的检查和导出，都用真正的安装包走一遍。
func TestPluginShelf(t *testing.T) {
	h := newHarness(t)
	program := buildPlugin(t, "./testdata/keeper")
	manifest := func(version, extra, mode string) []byte {
		return pack(t, map[string][]byte{"plugin": program, "mode": []byte(mode), "web/art/cat.png": []byte(tinyPNG), "plugin.json": []byte(`{"id":"keeper","name":"Keeper","version":"` + version + `","protocol":1,"command":["./plugin"],
			"requires":["ui.tree/1"],"permissions":[{"id":"storage"},{"id":"uploads","optional":true}],"ui":[{"id":"home","at":"app","audience":"user","title":"Home"},{"id":"sources","at":"settings","audience":"admin","title":"Sources"}]` + extra + `}`)})
	}
	first := manifest("1.0.0", "", "")
	var found plugin.Package
	if code := h.admin("POST", "plugins?check=1", first, &found); code != 200 || found.Manifest.ID != "keeper" || found.Size != int64(len(first)) || found.Installed != nil {
		t.Fatalf("%d %+v", code, found)
	}
	if _, err := h.app.Plugins.Get("keeper"); err == nil {
		t.Fatal("只是看看，不应安装")
	}
	var v plugin.View
	if code := h.admin("POST", "plugins?granted=uploads,made-up", first, &v); code != 200 || len(v.Settings.Granted) != 1 {
		t.Fatalf("%d %+v", code, v.Settings)
	}
	if code := h.admin("PUT", "plugins/keeper", []byte(`{"enabled":true,"access":"all"}`), nil); code != 200 {
		t.Fatal(code)
	}
	h.eventually("启动", func() bool { v, _ := h.app.Plugins.Get("keeper"); return v.State == plugin.StateRunning })

	alice, bob := h.user("alice"), h.user("bob")
	call := func(u as, method, path string, in, out any) int {
		t.Helper()
		resp := u.request(method, path, in)
		defer func() { _ = resp.Body.Close() }()
		raw, _ := io.ReadAll(resp.Body)
		if out != nil && resp.StatusCode < 300 && json.Unmarshal(raw, out) != nil {
			t.Fatalf("%s", raw)
		}
		return resp.StatusCode
	}
	var opened plugin.Opened
	if code := call(alice, "POST", "/screens/open/keeper/home", plugin.Screen{Route: sdk.Route{Path: "/pictures"}}, &opened); code != 200 {
		t.Fatal(code)
	}

	t.Run("图片", func(t *testing.T) {
		get := func(src string) (int, string) {
			path, ok := strings.CutPrefix(src, "media:")
			if !ok {
				t.Fatalf("没有换成能取的写法：%s", src)
			}
			req, _ := http.NewRequestWithContext(t.Context(), "GET", h.url+"/v1/plugin-media/"+path, nil)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			return resp.StatusCode, resp.Header.Get("Content-Type")
		}
		list := opened.View.Children[0].(ui.Stack).Children
		src := string(list[0].(ui.Image).Src)
		if code, kind := get(src); code != 200 || kind != "image/png" {
			t.Errorf("%d %s", code, kind)
		}
		if code, _ := get(string(list[1].(ui.Image).Src)); code != 404 {
			t.Errorf("安装包里不是图片的不给：%d", code)
		}
		if code, _ := get(strings.Replace(src, "keeper/", "other/", 1)); code != 404 {
			t.Errorf("签名只对这个插件有效：%d", code)
		}
		if text := list[2].(ui.Markdown).Text; !strings.Contains(text, "![猫]("+src+")") {
			t.Errorf("文章里的图片：%s", text)
		}
	})
	t.Run("上传", func(t *testing.T) {
		upload := func(u as, name, body string) (int, sdk.Upload) {
			req, _ := http.NewRequestWithContext(t.Context(), "POST", u.url+"/v1/widget/"+u.siteID+"/screens/"+opened.Instance+"/files?name="+name, strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+u.token)
			req.Header.Set("Origin", "https://plants.example")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			var out sdk.Upload
			_ = json.NewDecoder(resp.Body).Decode(&out)
			return resp.StatusCode, out
		}
		code, file := upload(alice, "a.txt", "你好")
		if code != 200 || file.Path != "" || file.Name != "a.txt" || file.Size != 6 {
			t.Fatalf("%d %+v", code, file)
		}
		var out ui.Reply
		if code := call(alice, "POST", "/screens/"+opened.Instance+"/act", plugin.Screen{Action: "upload", Form: map[string]any{"picture": file.ID}}, &out); code != 200 || out.Toast.Text != "a.txt 你好" {
			t.Errorf("%d %+v", code, out)
		}
		if code := call(alice, "POST", "/screens/"+opened.Instance+"/act", plugin.Screen{Action: "upload", Form: map[string]any{"picture": "file_x"}}, nil); code != 400 {
			t.Errorf("编造的编号没有文件：%d", code)
		}
		if code, _ := upload(bob, "b.txt", "x"); code != 404 {
			t.Errorf("不能传到别人的界面里：%d", code)
		}
	})
	t.Run("摆放", func(t *testing.T) {
		if code := h.admin("PUT", "plugin-shelf", []byte(`{"pinned":["keeper/a","keeper/b","keeper/c","keeper/d"]}`), nil); code != 400 {
			t.Errorf("最多固定 3 个：%d", code)
		}
		var shelf plugin.Shelf
		if code := h.admin("PUT", "plugin-shelf", []byte(`{"pinned":["keeper/home","gone/x"],"closed":["keeper/home"]}`), &shelf); code != 200 || len(shelf.Pinned) != 1 {
			t.Fatalf("%d %+v", code, shelf)
		}
		if code := call(alice, "POST", "/screens/open/keeper/home", plugin.Screen{}, nil); code != 404 {
			t.Errorf("关掉后打不开：%d", code)
		}
		if code := call(alice, "POST", "/screens/"+opened.Instance+"/act", plugin.Screen{Action: "upload"}, nil); code != 404 {
			t.Errorf("已经打开的也收起来：%d", code)
		}
		if code := h.admin("PUT", "plugin-shelf", []byte(`{}`), nil); code != 200 {
			t.Fatal(code)
		}
	})
	t.Run("数据", func(t *testing.T) {
		if code := call(alice, "POST", "/screens/open/keeper/home", plugin.Screen{}, &opened); code != 200 {
			t.Fatal(code)
		}
		if code := call(alice, "POST", "/screens/"+opened.Instance+"/act", plugin.Screen{Action: "add", Form: map[string]any{"text": "浇水"}}, nil); code != 200 {
			t.Fatal(code)
		}
		var facts struct{ Records, People int }
		if h.admin("GET", "plugins/keeper/data", nil, &facts); facts.Records != 1 || facts.People != 1 {
			t.Errorf("%+v", facts)
		}
		var saved struct {
			Records []struct {
				Owner string
				Value string
			}
		}
		if h.admin("GET", "plugins/keeper/data/export", nil, &saved); len(saved.Records) != 1 || saved.Records[0].Value != "浇水" {
			t.Errorf("%+v", saved)
		}
	})
	t.Run("升级和换回", func(t *testing.T) {
		next := manifest("2.0.0", `,"data_version":1`, "bad-start")
		var found plugin.Package
		if h.admin("POST", "plugins?check=1", next, &found); found.Installed == nil || found.Installed.Version != "1.0.0" || found.Migrate != 1 {
			t.Errorf("%+v", found)
		}
		if code := h.admin("POST", "plugins", next, nil); code != 400 {
			t.Errorf("起不来的不换：%d", code)
		}
		v, _ := h.app.Plugins.Get("keeper")
		if v.Setback == nil || v.Setback.Version != "2.0.0" || !strings.Contains(v.Setback.Reason, "起不来") || v.Manifest.Version != "1.0.0" {
			t.Errorf("要说明为什么换回：%+v", v.Setback)
		}
		if code := h.admin("DELETE", "plugins/keeper/setback", nil, nil); code != 204 {
			t.Errorf("%d", code)
		}
		if code := h.admin("POST", "plugins", manifest("2.0.1", `,"data_version":1`, ""), nil); code != 200 {
			t.Fatal(code)
		}
		h.eventually("启动", func() bool { v, _ := h.app.Plugins.Get("keeper"); return v.State == plugin.StateRunning })
		found = plugin.Package{}
		if h.admin("POST", "plugins?check=1", first, &found); !found.Unreadable || time.Since(time.UnixMilli(found.Backup)).Abs() > time.Minute {
			t.Errorf("%+v", found)
		}
		found = plugin.Package{}
		h.app.Plugins.Version = "0.2.24"
		if h.admin("POST", "plugins?check=1", manifest("9.0.0", `,"min_mofubot":"99.0.0","requires":["future/1"]`, ""), &found); found.Needs != "99.0.0" {
			t.Errorf("%+v", found)
		}
	})
}
