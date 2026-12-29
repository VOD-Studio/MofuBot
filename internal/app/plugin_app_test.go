package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/examples/plant-shop/shop"
	"github.com/VOD-Studio/mofubot/internal/platform"
	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/protocol"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

// installKeeper 装上带着四种应用的测试插件。
func (r *chatRoom) installKeeper() {
	r.t.Helper()
	archive := pack(r.t, map[string][]byte{
		"plugin": buildPlugin(r.t, "./testdata/keeper"), "mode": nil,
		"web/app/index.html": []byte("<title>app</title>"), "web/app/main.js": []byte("1"), "web/art/cat.png": []byte("\x89PNG\r\n\x1a\n"),
		"plugin.json": []byte(`{"id":"keeper","name":"Keeper","version":"1","protocol":1,"command":["./plugin"],"requires":["ui.app/1"],"icon":"book","permissions":[{"id":"storage"}],"ui":[
			{"id":"home","at":"app","audience":"user","title":"Home"},{"id":"canvas","at":"app","audience":"site","title":"Canvas","view":"app","entry":"app/index.html"},{"id":"wall","at":"app","audience":"room","title":"Wall"},{"id":"keep","at":"message.menu","audience":"user","title":"Keep"}]}`),
	})
	if code := r.admin("POST", "plugins", archive, nil); code != 200 {
		r.t.Fatal(code)
	}
	if code := r.admin("PUT", "plugins/keeper", []byte(`{"enabled":true,"access":"all"}`), nil); code != 200 {
		r.t.Fatal(code)
	}
	r.eventually("启动", func() bool { v, _ := r.app.Plugins.Get("keeper"); return v.State == plugin.StateRunning })
}

// session 是登录了应用的浏览器，room 不为空时看聊天室的应用。
type session struct {
	*harness
	token, audience, room string
}

func (s session) call(method, path string, in, out any) int {
	s.t.Helper()
	raw, _ := json.Marshal(in)
	req, _ := http.NewRequestWithContext(s.t.Context(), method, s.url+"/v1/app"+path, bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Origin", "https://mofu.example")
	req.Header.Set("X-Mofubot-Audience", s.audience)
	req.Header.Set("X-Mofubot-Room", url.PathEscape(s.room))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ = io.ReadAll(resp.Body)
	if out != nil && resp.StatusCode < 300 {
		if err := json.Unmarshal(raw, out); err != nil {
			s.t.Fatalf("%v：%s", err, raw)
		}
	}
	return resp.StatusCode
}

func (s session) at(audience, room string) session {
	s.audience, s.room = audience, room
	return s
}

// signIn 用登录码换会话。
func (h *harness) signIn(code string) (session, int) {
	h.t.Helper()
	var out struct{ Token string }
	status := session{harness: h}.call("POST", "/session", map[string]string{"code": code}, &out)
	return session{harness: h, token: out.Token, audience: sdk.ForUser}, status
}

func (u as) enter() session {
	u.t.Helper()
	resp := u.request("POST", "/apps/code", map[string]string{"back": "https://plants.example/shelf"})
	defer func() { _ = resp.Body.Close() }()
	var out struct{ Code string }
	if _ = json.NewDecoder(resp.Body).Decode(&out); out.Code == "" {
		u.t.Fatal(resp.StatusCode)
	}
	s, _ := u.signIn(out.Code)
	if _, again := u.signIn(out.Code); again != 401 {
		u.t.Errorf("登录码只能用一次：%d", again)
	}
	return s
}

func shown(v plugin.Opened) string {
	if v.View == nil {
		return ""
	}
	out := []string{}
	for _, n := range v.View.Children {
		if t, ok := n.(ui.Text); ok {
			out = append(out, t.Text)
		}
	}
	return strings.Join(out, "|")
}

// 每个人看到自己的，同一个聊天室看到同一份，不在里面的人看不到。
func TestPluginApps(t *testing.T) {
	members := map[string]protocol.RoomResult{
		"r1/alice": {Access: true, Manage: true, Name: "花友群"}, "r1/bob": {Access: true, Name: "花友群"}, "r2/bob": {Access: true, Name: "别的群"},
	}
	r := newChatRoom(t, func(s *shop.Shop) {
		s.OnRoom = func(_ context.Context, in protocol.RoomRequest) (protocol.RoomResult, error) {
			return members[in.RoomID+"/"+in.UserID], nil
		}
	})
	r.app.Portal.Fresh = time.Nanosecond
	r.installKeeper()
	alice, bob, eve := r.user("alice").enter(), r.user("bob").enter(), r.user("eve").enter()
	open := func(s session, ui string) (int, string) {
		t.Helper()
		var out plugin.Opened
		code := s.call("POST", "/screens/open/keeper/"+ui, plugin.Screen{}, &out)
		return code, shown(out)
	}

	t.Run("外壳", func(t *testing.T) {
		var me struct {
			User, Robot, Site, Room map[string]any
			Back                    string
			Apps                    []plugin.Entry
		}
		if code := alice.at(sdk.ForRoom, "r1").call("GET", "/me", nil, &me); code != 200 || me.User["name"] != "alice" || me.Back != "https://plants.example/shelf" || me.Room["name"] != "花友群" || len(me.Apps) != 3 {
			t.Errorf("%d %+v", code, me)
		}
		if resp := r.guest("a").request("POST", "/apps/code", map[string]string{}); resp.StatusCode != 401 {
			t.Errorf("访客没有身份可以登录：%d", resp.StatusCode)
		}
		if _, code := r.signIn("猜一个"); code != 401 {
			t.Error(code)
		}
	})
	t.Run("聊天室", func(t *testing.T) {
		a, b := alice.at(sdk.ForRoom, "r1"), bob.at(sdk.ForRoom, "r1")
		var mine plugin.Opened
		if code := a.call("POST", "/screens/open/keeper/wall", plugin.Screen{}, &mine); code != 200 || shown(mine) != "r1 花友群 user:alice true " {
			t.Fatalf("%d %q", code, shown(mine))
		}
		if code := a.call("POST", "/screens/"+mine.Instance+"/act", plugin.Screen{Action: "put", Form: map[string]any{"text": "周六浇水"}}, nil); code != 200 {
			t.Fatal(code)
		}
		if _, got := open(b, "wall"); got != "r1 花友群 user:bob false 周六浇水" {
			t.Errorf("同一个聊天室看到同一份：%q", got)
		}
		if _, got := open(bob.at(sdk.ForRoom, "r2"), "wall"); got != "r2 别的群 user:bob false " {
			t.Errorf("另一个聊天室有自己的：%q", got)
		}
		if code, _ := open(eve.at(sdk.ForRoom, "r1"), "wall"); code != 403 {
			t.Errorf("不在里面的人：%d", code)
		}
		if code, _ := open(alice.at(sdk.ForRoom, "r2"), "wall"); code != 403 {
			t.Errorf("换成没加入的聊天室：%d", code)
		}
		if code := b.call("POST", "/screens/"+mine.Instance+"/act", plugin.Screen{Action: "put"}, nil); code != 404 {
			t.Errorf("用别人打开的界面：%d", code)
		}
		// 聊天室里的命令写的和应用里看的是同一份。
		r.say("小明", "/board 改成周日", nil)
		r.next()
		if _, got := open(b, "wall"); got != "r1 花友群 user:bob false 改成周日" {
			t.Errorf("命令写的应能看到：%q", got)
		}
		members["r1/alice"] = protocol.RoomResult{}
		if code := a.call("POST", "/screens/"+mine.Instance+"/act", plugin.Screen{Action: "put"}, nil); code != 403 {
			t.Errorf("被移出以后不能再操作：%d", code)
		}
	})
	t.Run("观众不能混用", func(t *testing.T) {
		if code, _ := open(alice, "wall"); code != 404 {
			t.Error(code)
		}
		if code, _ := open(alice.at(sdk.ForAdmin, ""), "home"); code != 403 {
			t.Errorf("自称管理员：%d", code)
		}
		if code, got := open(bob, "home"); code != 200 || got != "|/ 今天 user:bob" {
			t.Errorf("%d %q", code, got)
		}
		if code := r.admin("POST", "screens/open/keeper/wall", []byte(`{}`), nil); code != 404 {
			t.Errorf("后台不能打开聊天室的应用：%d", code)
		}
	})
	t.Run("独立前端", func(t *testing.T) {
		var out plugin.Opened
		s := bob.at(sdk.ForSite, "")
		if code := s.call("POST", "/screens/open/keeper/canvas", plugin.Screen{Base: "https://evil.example/"}, nil); code != 400 {
			t.Errorf("不能放进别的网站：%d", code)
		}
		if code := s.call("POST", "/screens/open/keeper/canvas", plugin.Screen{Base: "https://mofu.example/bot/"}, &out); code != 200 || out.App == nil {
			t.Fatalf("%d %+v", code, out)
		}
		rest, ok := strings.CutPrefix(out.App.Src, "https://mofu.example/bot/")
		if !ok || !strings.HasSuffix(rest, "/app/index.html") {
			t.Fatal(out.App.Src)
		}
		get := func(path string) *http.Response {
			req, _ := http.NewRequestWithContext(t.Context(), "GET", r.url+"/"+path, nil)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			return resp
		}
		page := get(rest)
		csp := page.Header.Get("Content-Security-Policy")
		for _, want := range []string{"sandbox allow-scripts allow-forms allow-downloads;", "default-src 'none'", "connect-src 'none'", "form-action 'none'", "frame-ancestors https://mofu.example", "script-src https://mofu.example/bot/plugin-web/"} {
			if !strings.Contains(csp, want) {
				t.Errorf("少了 %s：%s", want, csp)
			}
		}
		if page.StatusCode != 200 || strings.Contains(csp, "allow-same-origin") || page.Header.Get("Set-Cookie") != "" {
			t.Errorf("%d %s", page.StatusCode, csp)
		}
		root := strings.TrimSuffix(rest, "app/index.html")
		if get(root+"app/main.js").StatusCode != 200 {
			t.Error("读不到自己的脚本")
		}
		for _, bad := range []string{root + "../plugin.json", root + "%2e%2e/plugin.json", root + "app", strings.Replace(rest, ".", "x.", 1)} {
			if code := get(bad).StatusCode; code == 200 {
				t.Errorf("不能读 %s", bad)
			}
		}
		var reply struct {
			Result struct {
				Viewer sdk.Viewer
				Params map[string]any
				Cover  string
				List   []string
			}
		}
		if code := s.call("POST", "/screens/"+out.Instance+"/call", plugin.Call{Method: "who", Params: map[string]any{"user_id": "user:alice"}}, &reply); code != 200 {
			t.Fatal(code)
		}
		if v := reply.Result; v.Viewer.UserID != "user:bob" || v.Viewer.Audience != sdk.ForSite || v.Params["user_id"] != "user:alice" || v.List[1] != "asset 不是图片" || !strings.HasPrefix(v.List[0], "https://mofu.example/bot/v1/plugin-media/keeper/") {
			t.Errorf("身份由服务端填写，图片换成能用的地址：%+v", v)
		} else if get(strings.TrimPrefix(v.Cover, "https://mofu.example/bot/")).StatusCode != 200 {
			t.Error("图片取不到")
		}
		if code := s.call("POST", "/screens/"+out.Instance+"/act", plugin.Screen{Action: "add"}, nil); code != 404 {
			t.Errorf("独立前端没有组件树的操作：%d", code)
		}
		if code := s.call("POST", "/screens/"+out.Instance+"/call", plugin.Call{Method: "shout"}, nil); code != 200 {
			t.Errorf("推送给整个网站：%d", code)
		}
		if code := r.admin("PUT", "plugins/keeper", []byte(`{"enabled":false,"access":"all"}`), nil); code != 200 {
			t.Fatal(code)
		}
		if code := get(rest).StatusCode; code != 404 {
			t.Errorf("停用后读不到：%d", code)
		}
	})
	t.Run("网站撤销身份", func(t *testing.T) {
		u := r.user("dan")
		id, err := r.site.VerifyIdentity(u.token, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		dan := u.enter()
		if code := dan.call("GET", "/me", nil, nil); code != 200 {
			t.Fatal(code)
		}
		if err := r.client.RevokeIdentities(t.Context(), id.TokenID); err != nil {
			t.Fatal(err)
		}
		if code := dan.call("GET", "/me", nil, nil); code != 401 {
			t.Errorf("退出登录后应用也要重新登录：%d", code)
		}
	})
}

// 插件要到的网址：网站里经过网站的页面，不带任何凭据；没有接上核对聊天室的网站不给聊天室的应用。
func TestPluginAppLinks(t *testing.T) {
	r := newChatRoom(t)
	r.installKeeper()
	alice := r.user("alice")
	said := func(text string) string {
		t.Helper()
		return last(t, alice.say("", text, nil), "done").Text
	}
	want := "#mofubot-app=" + url.QueryEscape("/keeper/home/week?day="+url.QueryEscape("周六"))
	if got := said("/open home"); !strings.HasSuffix(got, want) || strings.Contains(got, "login") {
		t.Errorf("%q", got)
	}
	if got := said("/open wall"); strings.Contains(got, "http") {
		t.Errorf("不在聊天室里拿不到聊天室的应用：%q", got)
	}
	r.say("小明", "/open wall", nil)
	if got := r.next().Text; !strings.Contains(got, url.QueryEscape("/keeper/wall~r1/week")) {
		t.Errorf("%q", got)
	}
	if code := alice.enter().at(sdk.ForRoom, "r1").call("POST", "/screens/open/keeper/wall", plugin.Screen{}, nil); code != 409 {
		t.Errorf("网站没有说明谁在聊天室里：%d", code)
	}
}

// 聊天平台上：私聊里给本人的登录网址，群里给到私聊去打开的，不在群里的人看不了。
func TestPluginAppsOnPlatforms(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	tg.members = map[string]string{"5": "member", "6": "administrator"}
	r.app.Portal.Address = "https://mofu.example"
	r.app.Portal.Fresh = time.Nanosecond
	v := r.connect(tg, nil)
	r.installKeeper()
	login := func(address string) (*url.URL, url.Values) {
		t.Helper()
		u, err := url.Parse(address)
		if err != nil || u.Host != "mofu.example" || u.Path != "/app/" || u.Query().Has("login") {
			t.Fatalf("登录码只能放在门户片段里：%q", address)
		}
		q, err := url.ParseQuery(u.EscapedFragment())
		if err != nil || q.Get("login") == "" {
			t.Fatalf("没有登录码：%q", address)
		}
		return u, q
	}
	enter := func(q url.Values) session {
		t.Helper()
		s, code := r.signIn(q.Get("login"))
		if code != 201 {
			t.Fatal(code)
		}
		return s
	}
	tg.say(5, 5, "/note 私人的")
	tg.next()
	tg.say(5, 5, "/open home")
	u, entry := login(tg.next()["text"].(string))
	mine := enter(entry)
	if u.RawQuery != "" || entry.Get("to") != "/keeper/home/week?day="+url.QueryEscape("周六") {
		t.Error(u)
	}
	var out plugin.Opened
	if code := mine.call("POST", "/screens/open/keeper/home", plugin.Screen{}, &out); code != 200 || shown(out) != "私人的|/ 今天 telegram:5" {
		t.Errorf("和私聊里的命令是同一份：%d %q", code, shown(out))
	}
	if code := mine.at(sdk.ForSite, "").call("POST", "/screens/open/keeper/canvas", plugin.Screen{Base: "https://mofu.example/"}, nil); code != 404 {
		t.Errorf("没有绑定的人不是网站的用户：%d", code)
	}

	mention := []map[string]any{{"type": "bot_command", "offset": 0, "length": 5}}
	tg.say(-100, 5, "/apps", "entities", mention)
	group := tg.next()
	payload, ok := strings.CutPrefix(group["text"].(string), "Wall：https://t.me/mofu_bot?start=app-")
	if !ok || strings.ContainsAny(payload, "&?#\n") || len(tg.buttons(group)) != 0 {
		t.Fatalf("群里只能给去私聊的地址：%v", group)
	}
	start := "/start app-" + payload
	room := "platform:" + v.ID + ":-100"

	private := func(person int) (native, browser url.Values) {
		t.Helper()
		tg.say(person, person, start)
		msg := tg.next()
		buttons := tg.buttons(msg)
		if msg["chat_id"] != fmt.Sprint(person) || len(buttons) != 2 || buttons[0]["url"] != nil || buttons[1]["web_app"] != nil {
			t.Fatalf("只有私聊才发原生按钮和普通备用链接：%v", msg)
		}
		webApp, ok := buttons[0]["web_app"].(map[string]any)
		if !ok {
			t.Fatalf("没有 web_app：%v", buttons[0])
		}
		mini, native := login(webApp["url"].(string))
		plain, browser := login(buttons[1]["url"].(string))
		if mini.Query().Get("telegram") != "1" || plain.RawQuery != "" || mini.Fragment != plain.Fragment || native.Get("to") != "/keeper/wall~"+url.PathEscape(room) {
			t.Fatalf("两个入口应打开同一个群应用、共享一个票据：%s / %s", mini, plain)
		}
		return native, browser
	}

	for _, person := range []int{5, 6} {
		native, browser := private(person)
		s := enter(native)
		if person == 5 {
			if _, code := r.signIn(browser.Get("login")); code != 401 {
				t.Errorf("Mini App 已用过的票据不能在浏览器重放：%d", code)
			}
		}
		if code := s.at(sdk.ForRoom, room).call("POST", "/screens/open/keeper/wall", plugin.Screen{}, &out); code != 200 || shown(out) != fmt.Sprintf("%s 植物群 telegram:%d %t ", room, person, person == 6) {
			t.Errorf("%d %q", code, shown(out))
		}
		if code := s.at(sdk.ForRoom, "platform:"+v.ID+":-200").call("GET", "/me", nil, nil); code != 403 {
			t.Errorf("不能把同一个管理员的会话换到另一个群：%d", code)
		}
		if person == 6 {
			act := "/screens/" + out.Instance + "/act"
			change := plugin.Screen{Action: "set", Key: "tg-wall", Form: map[string]any{"text": "群里的值"}}
			if code := s.at(sdk.ForRoom, "platform:"+v.ID+":-200").call("POST", act, change, nil); code != 403 {
				t.Errorf("已打开的界面也不能在另一群执行操作：%d", code)
			}
			if code := s.at(sdk.ForRoom, room).call("POST", act, change, nil); code != 200 {
				t.Errorf("Mini App 可以在所属群操作：%d", code)
			}
		}
		if code := s.call("POST", "/screens/open/keeper/home", plugin.Screen{}, nil); code != 403 {
			t.Errorf("群应用会话不能变成其他用途：%d", code)
		}
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, r.url+"/v1/admin/sites", nil)
		req.Header.Set("Authorization", "Bearer "+s.token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Errorf("Telegram 用户不能拿门户会话进后台：%d", resp.StatusCode)
		}
	}

	// 两个 Telegram 用户即使绑定了同一个网站账号，也不能互相借用管理权。
	if _, err := r.app.db.Write.ExecContext(t.Context(), `
		INSERT INTO platform_links (platform_id, person, name, handle, owner, owner_name, created_at)
		VALUES (?, '5', '人5', '', 'user:alice', 'Alice', 0), (?, '6', '人6', '', 'user:alice', 'Alice', 0)
	`, v.ID, v.ID); err != nil {
		t.Fatal(err)
	}
	_, browser := private(5)
	s := enter(browser)
	if code := s.at(sdk.ForRoom, room).call("POST", "/screens/open/keeper/wall", plugin.Screen{}, &out); code != 200 || shown(out) != room+" 植物群 telegram:5 false 群里的值" {
		t.Errorf("群应用应收到实际的 Telegram 用户及其群角色，不是网站账号：%d %q", code, shown(out))
	}
	tg.say(5, 5, "/open home")
	_, personal := login(tg.next()["text"].(string))
	if code := enter(personal).call("POST", "/screens/open/keeper/home", plugin.Screen{}, &out); code != 200 || !strings.HasSuffix(shown(out), "user:alice") {
		t.Errorf("普通个人应用保留网站身份：%d %q", code, shown(out))
	}

	native, _ := private(8)
	s = enter(native)
	if code := s.at(sdk.ForRoom, room).call("POST", "/screens/open/keeper/wall", plugin.Screen{}, nil); code != 403 {
		t.Errorf("不在群里：%d", code)
	}
	other := newFakeTelegram(t)
	r.connect(other, func(a *platform.Account) { a.Config["token"] = "2:secret" })
	for _, request := range []struct {
		tg   *fakeTelegram
		text string
	}{{tg, "/start app-nothing"}, {other, start}} {
		request.tg.say(6, 6, request.text)
		if m := request.tg.next(); !strings.Contains(m["text"].(string), "过期") || len(request.tg.buttons(m)) != 0 {
			t.Errorf("非法载荷和跨账号启动不得签发票据：%v", m)
		}
	}

	r.app.Portal.Address = "http://mofu.example"
	tg.say(6, 6, start)
	buttons := tg.buttons(tg.next())
	if len(buttons) != 1 || buttons[0]["web_app"] != nil {
		t.Fatalf("HTTP 只给普通链接：%v", buttons)
	}
	plain, fallback := login(buttons[0]["url"].(string))
	if plain.Scheme != "http" || plain.RawQuery != "" {
		t.Fatalf("普通链接地址不对：%s", plain)
	}
	if code := enter(fallback).at(sdk.ForRoom, room).call("GET", "/me", nil, nil); code != 200 {
		t.Errorf("普通链接仍可打开群应用：%d", code)
	}
}

// 聊天窗口里的按钮：内容由服务端按本人的对话填写，别人的消息用不了，重复的请求只执行一次。
func TestPluginButtons(t *testing.T) {
	r := newChatRoom(t)
	r.installKeeper()
	alice, bob := r.user("alice"), r.user("bob")
	message := last(t, alice.say("", "/note 周六浇水", nil), "done").MessageID
	run := func(u as, ui string, message int64, key string) (int, plugin.Ran) {
		t.Helper()
		resp := u.request("POST", "/screens/run/keeper/"+ui, map[string]any{"message": message, "key": key, "text": "伪造的"})
		defer func() { _ = resp.Body.Close() }()
		var out plugin.Ran
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	for range 2 {
		if code, out := run(alice, "keep", message, "k1"); code != 200 || out.Toast == nil || out.Toast.Text != "run 1" || out.App != "home" || out.To != "/week" {
			t.Fatalf("同一个 key 只执行一次，结果相同：%d %+v", code, out)
		}
	}
	if got := last(t, alice.say("", "/note", nil), "done").Text; got != "true 好" {
		t.Errorf("记下的是那条消息的内容：%q", got)
	}
	if code, _ := run(bob, "keep", message, "k2"); code != 404 {
		t.Errorf("别人的消息：%d", code)
	}
	if code, _ := run(alice, "home", message, "k3"); code != 404 {
		t.Errorf("只有按钮能这样执行：%d", code)
	}
	if resp := alice.request("POST", "/screens/open/keeper/keep", plugin.Screen{}); resp.StatusCode != 404 {
		t.Errorf("按钮没有界面可以打开：%d", resp.StatusCode)
	}
	resp := alice.request("GET", "/screens", nil)
	defer func() { _ = resp.Body.Close() }()
	var list struct{ Screens []plugin.Entry }
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(list.Screens))
	for _, s := range list.Screens {
		ids = append(ids, s.ID)
	}
	if got := strings.Join(ids, " "); got != "home keep canvas" {
		t.Errorf("聊天窗口里能进的，不含聊天室的：%s", got)
	}
}

// 嵌入模式只放行已登记站点的来源，并能匿名读取应用的公开元信息。
func TestPluginAppEmbedAndInfo(t *testing.T) {
	r := newChatRoom(t)
	r.installKeeper()

	// 不带 site 时禁止被嵌入
	plainResp, err := http.Get(r.url + "/app/")
	if err != nil {
		t.Fatal(err)
	}
	_ = plainResp.Body.Close()
	if got := plainResp.Header.Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("默认 /app/ 应禁止嵌入，得到 X-Frame-Options=%q", got)
	}
	if csp := plainResp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("默认 /app/ CSP 应禁止嵌入：%q", csp)
	}

	miniResp, err := http.Get(r.url + "/app/?telegram=1&site=" + url.QueryEscape(r.site.ID))
	if err != nil {
		t.Fatal(err)
	}
	_ = miniResp.Body.Close()
	if csp := miniResp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors https://web.telegram.org;") || miniResp.Header.Get("X-Frame-Options") != "" {
		t.Errorf("Mini App 只能由 Telegram Web 嵌入，不借用站点的权限：%q", csp)
	}

	// 带有效已启用 site 时只放行该站点的 Origins
	embedResp, err := http.Get(r.url + "/app/?site=" + url.QueryEscape(r.site.ID) + "&embed=1")
	if err != nil {
		t.Fatal(err)
	}
	_ = embedResp.Body.Close()
	if got := embedResp.Header.Get("X-Frame-Options"); got != "" {
		t.Errorf("嵌入模式不应设 X-Frame-Options：%q", got)
	}
	if csp := embedResp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'self' https://plants.example") {
		t.Errorf("嵌入模式应允许站点来源：%q", csp)
	}

	// 未知站点仍拒绝嵌入
	badResp, err := http.Get(r.url + "/app/?site=unknown&embed=1")
	if err != nil {
		t.Fatal(err)
	}
	_ = badResp.Body.Close()
	if got := badResp.Header.Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("未知站点仍应禁止嵌入：%q", got)
	}

	// 独立前端 /plugin-web/ 也向该站点来源开放 frame-ancestors，才能在两层 iframe 里正常加载
	alice := r.user("alice").enter()
	var opened plugin.Opened
	if code := alice.at(sdk.ForSite, "").call("POST", "/screens/open/keeper/canvas", plugin.Screen{Base: "https://mofu.example/bot/"}, &opened); code != 200 || opened.App == nil {
		t.Fatalf("打开独立前端失败：%d %+v", code, opened)
	}
	rest, ok := strings.CutPrefix(opened.App.Src, "https://mofu.example/bot/")
	if !ok {
		t.Fatalf("意外的独立前端地址：%s", opened.App.Src)
	}
	webResp, err := http.Get(r.url + "/" + rest)
	if err != nil {
		t.Fatal(err)
	}
	_ = webResp.Body.Close()
	if csp := webResp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "https://plants.example") || strings.Contains(csp, "https://web.telegram.org") {
		t.Errorf("普通独立前端 CSP 只允许已登记站点：%q", csp)
	}

	miniFrame, err := http.Get(r.url + "/" + rest + "?telegram=1")
	if err != nil {
		t.Fatal(err)
	}
	_ = miniFrame.Body.Close()
	if csp := miniFrame.Header.Get("Content-Security-Policy"); !strings.HasSuffix(csp, "frame-ancestors https://mofu.example https://web.telegram.org") || !strings.Contains(csp, "sandbox allow-scripts") {
		t.Errorf("Mini App 的独立前端仍需隔离，且只允许门户及 Telegram：%q", csp)
	}

	// /apps/info 无需登录即可返回应用的公开元信息（受站点 Origin 保护）
	getInfo := func(path string) (int, plugin.AppMeta) {
		t.Helper()
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, r.url+"/v1/widget/"+r.site.ID+"/apps/info?path="+url.QueryEscape(path), nil)
		req.Header.Set("Origin", "https://plants.example")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var meta plugin.AppMeta
		if resp.StatusCode == 200 {
			_ = json.NewDecoder(resp.Body).Decode(&meta)
		}
		return resp.StatusCode, meta
	}
	if code, meta := getInfo("/keeper/wall~r1/draw"); code != 200 || meta.Plugin != "keeper" || meta.ID != "wall" || meta.Title != "Wall" || meta.Audience != sdk.ForRoom || meta.Icon != "book" {
		t.Errorf("群聊应用元信息不对：%d %+v", code, meta)
	}
	if code, meta := getInfo("/keeper/canvas"); code != 200 || meta.Audience != sdk.ForSite || meta.View != sdk.ViewApp {
		t.Errorf("站内应用元信息不对：%d %+v", code, meta)
	}
	if code, _ := getInfo("/keeper/wall"); code != 404 {
		t.Errorf("聊天室应用缺少房间号应返回 404：%d", code)
	}
	if code, _ := getInfo("/keeper/keep"); code != 404 {
		t.Errorf("非 app 界面不应返回：%d", code)
	}
	if code := r.admin("PUT", "places/"+r.site.ID+"/plugins", []byte(`{"plugins":["keeper"],"on":false}`), nil); code != http.StatusOK {
		t.Fatalf("关闭站点插件失败：%d", code)
	}
	if code, _ := getInfo("/keeper/canvas"); code != 404 {
		t.Errorf("站点关闭插件后不应返回应用元信息：%d", code)
	}
}
