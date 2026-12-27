package app

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/plugin"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

func sdkRoute(path string, query ...string) sdk.Route {
	out := sdk.Route{Path: path, Query: map[string]string{}}
	for i := 0; i+1 < len(query); i += 2 {
		out.Query[query[i]] = query[i+1]
	}
	return out
}

// 界面按认证过的身份打开，每个人只看到自己的，停用后立即收起来。
func TestPluginScreens(t *testing.T) {
	h := newHarness(t)
	program := buildPlugin(t, "./testdata/keeper")
	manifest := func(ui string) []byte {
		return pack(t, map[string][]byte{"plugin": program, "mode": nil, "plugin.json": []byte(`{"id":"keeper","name":"Keeper","version":"1","protocol":1,"command":["./plugin"],"permissions":[{"id":"storage"}],"ui":[` + ui + `]}`)})
	}
	for _, bad := range []string{
		`{"id":"a","at":"settings","audience":"user","title":"A"}`, `{"id":"a","at":"sidebar","audience":"admin","title":"A"}`, `{"id":"a","at":"app","audience":"user"}`, `{"id":"a","at":"app","audience":"user","title":"A","view":"canvas"}`, `{"id":"a","at":"settings","audience":"room","title":"A"}`,
		`{"id":"a","at":"app","audience":"user","title":"A","view":"app"}`, `{"id":"a","at":"app","audience":"user","title":"A","view":"app","entry":"../plugin.html"}`,
		`{"id":"a","at":"app","audience":"user","title":"A"},{"id":"b","at":"app","audience":"user","title":"B"}`,
	} {
		if code := h.admin("POST", "plugins", manifest(bad), nil); code != 400 {
			t.Errorf("不应接受 %s：%d", bad, code)
		}
	}
	if code := h.admin("POST", "plugins", manifest(`{"id":"home","at":"app","audience":"user","title":"Home"},{"id":"sources","at":"settings","audience":"admin","title":"Sources"}`), nil); code != 200 {
		t.Fatal(code)
	}
	save := func(body string) {
		t.Helper()
		if code := h.admin("PUT", "plugins/keeper", []byte(body), nil); code != 200 {
			t.Fatal(code)
		}
	}
	save(`{"enabled":true,"access":"all"}`)
	h.eventually("启动", func() bool { v, _ := h.app.Plugins.Get("keeper"); return v.State == plugin.StateRunning })
	seen := func(name string) bool {
		_, err := os.Stat(filepath.Join(h.dataDir, "plugins/keeper", name))
		return err == nil
	}

	alice, bob := h.user("alice"), h.user("bob")
	call := func(u as, method, path string, in, out any) int {
		t.Helper()
		resp := u.request(method, path, in)
		defer func() { _ = resp.Body.Close() }()
		raw, _ := io.ReadAll(resp.Body)
		if out != nil && resp.StatusCode < 300 {
			if err := json.Unmarshal(raw, out); err != nil {
				t.Fatalf("%v：%s", err, raw)
			}
		}
		return resp.StatusCode
	}
	open := func(u as, in plugin.Screen) plugin.Opened {
		t.Helper()
		var out plugin.Opened
		if code := call(u, "POST", "/screens/open/keeper/home", in, &out); code != 200 {
			t.Fatal(code)
		}
		return out
	}
	texts := func(v ui.View) string {
		var out []string
		for _, n := range v.Children {
			if text, ok := n.(ui.Text); ok {
				out = append(out, text.Text)
			}
		}
		return strings.Join(out, "|")
	}
	act := func(u as, instance string, in plugin.Screen) (int, ui.Reply) {
		t.Helper()
		var out ui.Reply
		return call(u, "POST", "/screens/"+instance+"/act", in, &out), out
	}

	mine := open(alice, plugin.Screen{Lang: "zh"})
	t.Run("每个人只看到自己的", func(t *testing.T) {
		in := plugin.Screen{Action: "add", Form: map[string]any{"text": "浇水"}, Key: "k1"}
		for range 2 {
			if code, out := act(alice, mine.Instance, in); code != 200 || !out.Reload || out.Toast.Text != "第 1 次" {
				t.Errorf("同一个 key 只执行一次：%d %+v", code, out)
			}
		}
		again := open(alice, plugin.Screen{Instance: mine.Instance, Route: sdkRoute("/week", "day", "周六")})
		if again.Instance != mine.Instance || texts(*again.View) != "浇水|/week 周六 user:alice" {
			t.Errorf("换路径时应是同一个界面：%+v", again)
		}
		theirs := open(bob, plugin.Screen{Instance: mine.Instance})
		if theirs.Instance == mine.Instance || texts(*theirs.View) != "|/ 今天 user:bob" {
			t.Errorf("不能接着用别人的界面：%+v", theirs)
		}
		if code, _ := act(bob, mine.Instance, in); code != 404 {
			t.Errorf("不能操作别人的界面：%d", code)
		}
		if code := call(bob, "DELETE", "/screens/"+mine.Instance, nil, nil); code != 404 {
			t.Errorf("不能关掉别人的界面：%d", code)
		}
	})
	t.Run("谁能打开", func(t *testing.T) {
		if code := call(h.guest("a"), "POST", "/screens/open/keeper/home", plugin.Screen{}, nil); code != 401 {
			t.Errorf("访客要先登录：%d", code)
		}
		if code := call(alice, "POST", "/screens/open/keeper/sources", plugin.Screen{}, nil); code != 404 {
			t.Errorf("用户看不到管理员的界面：%d", code)
		}
		if code := h.admin("POST", "screens/open/keeper/home", []byte(`{}`), nil); code != 404 {
			t.Errorf("管理员看不到个人的界面：%d", code)
		}
		var out plugin.Opened
		if code := h.admin("POST", "screens/open/keeper/sources", []byte(`{"viewer":{"audience":"user","user_id":"user:alice"}}`), &out); code != 200 || texts(*out.View) != "admin" {
			t.Errorf("自报的身份不算数：%d %+v", code, out)
		}
		if code := h.admin("POST", "screens/open/keeper/sources", []byte(`{"route":{"path":"/peek"}}`), nil); code != 400 {
			t.Errorf("后台读不到个人数据：%d", code)
		}
		var list struct{ Screens []plugin.Entry }
		if call(alice, "GET", "/screens", nil, &list); len(list.Screens) != 1 || list.Screens[0].ID != "home" || list.Screens[0].Plugin != "keeper" {
			t.Errorf("%+v", list)
		}
	})
	t.Run("出错时", func(t *testing.T) {
		if code := call(alice, "POST", "/screens/open/keeper/home", plugin.Screen{Route: sdkRoute("/broken")}, nil); code != 502 {
			t.Errorf("写得不对的界面不显示：%d", code)
		}
		if lines, _ := h.app.Plugins.Logs("keeper"); !strings.Contains(strings.Join(lines, "\n"), "button 没有写 id") {
			t.Errorf("日志里应说明哪里不对：%v", lines)
		}
		in := plugin.Screen{Action: "add", Key: "k2"}
		if code, _ := act(alice, mine.Instance, in); code != 400 {
			t.Errorf("插件拒绝：%d", code)
		}
		in.Form = map[string]any{"text": "！"}
		if code, _ := act(alice, mine.Instance, in); code != 200 {
			t.Errorf("改好后可以用同一个 key 再来：%d", code)
		}
		if code := call(alice, "POST", "/screens/open/keeper/home", plugin.Screen{Route: sdkRoute("https://example.com")}, nil); code != 400 {
			t.Errorf("路径不对：%d", code)
		}
	})
	t.Run("换路径时取消上一次", func(t *testing.T) {
		done := make(chan int)
		go func() {
			done <- alice.request("POST", "/screens/open/keeper/home", plugin.Screen{Instance: mine.Instance, Route: sdkRoute("/slow")}).StatusCode
		}()
		h.eventually("开始打开", func() bool { return seen("slow") })
		open(alice, plugin.Screen{Instance: mine.Instance})
		if code := <-done; code != 409 {
			t.Errorf("被换掉的一次应说明结果不用了：%d", code)
		}
		h.eventually("取消", func() bool { return seen("canceled") })
	})

	watch := func(u as, instance string) (<-chan string, context.CancelFunc) {
		t.Helper()
		ctx, cancel := context.WithCancel(t.Context())
		resp := u.requestWith(ctx, "GET", "/screens/"+instance+"/events", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatal(resp.StatusCode)
		}
		out := make(chan string, 10)
		go func() {
			defer close(out)
			defer func() { _ = resp.Body.Close() }()
			for lines := bufio.NewScanner(resp.Body); lines.Scan(); {
				if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
					out <- data
				}
			}
		}()
		return out, cancel
	}
	next := func(c <-chan string) string {
		t.Helper()
		select {
		case v := <-c:
			return v
		case <-time.After(5 * time.Second):
			t.Fatal("没有等到更新")
			return ""
		}
	}
	t.Run("推送只给本人", func(t *testing.T) {
		theirs := open(bob, plugin.Screen{})
		a, stopA := watch(alice, mine.Instance)
		defer stopA()
		b, stopB := watch(bob, theirs.Instance)
		defer stopB()
		if code, _ := act(alice, mine.Instance, plugin.Screen{Action: "push", Args: map[string]any{"everyone": true}}); code != 400 {
			t.Errorf("不能把同样的内容推给所有人：%d", code)
		}
		if code, _ := act(alice, mine.Instance, plugin.Screen{Action: "push"}); code != 200 {
			t.Fatal(code)
		}
		if got := next(a); got != `{"ops":[{"op":"remove","id":"note"}]}` {
			t.Error(got)
		}
		save(`{"enabled":true,"access":"admins","people":["alice"]}`)
		if got := next(b); got != `{"closed":true}` {
			t.Errorf("不能再用的人应收起来，且没有收到别人的更新：%s", got)
		}
		if code := call(bob, "POST", "/screens/open/keeper/home", plugin.Screen{}, nil); code != 404 {
			t.Errorf("不在名单里：%d", code)
		}
		h.eventually("告诉插件界面关了", func() bool { return seen("closed") })
		save(`{"enabled":false,"access":"all"}`)
		if got := next(a); got != `{"closed":true}` {
			t.Errorf("停用后应收起来：%s", got)
		}
		if code, _ := act(alice, mine.Instance, plugin.Screen{Action: "push"}); code != 404 {
			t.Errorf("停用后不能操作：%d", code)
		}
	})
}
