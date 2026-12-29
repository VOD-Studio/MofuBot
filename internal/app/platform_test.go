package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/chat"
	"github.com/VOD-Studio/mofubot/internal/memory"
	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/internal/platform"
	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/protocol"
)

// fakeTelegram 按 Bot API 的规则保存更新，直到对方用更大的 offset 确认。
type fakeTelegram struct {
	*httptest.Server
	t    *testing.T
	sent chan map[string]any

	mu      sync.Mutex
	down    bool
	updates []map[string]any
	last    int
	message int
	closed  chan struct{}
	// own 是管理员自己写的菜单，menus 是按范围设置的菜单
	own   string
	menus map[string]string
	// profile 是换上的资料，settings 是改过的开关，children 是代建的机器人的令牌
	profile  map[string]string
	settings map[string]any
	children map[int]string
	about    string
	// members 是群里的人的状态，没有写的不在群里。
	members map[string]string
	// refuse 是要拒绝的方法和原因，taps 是点了按钮后显示的话。
	refuse map[string]string
	taps   chan map[string]any
}

func newFakeTelegram(t *testing.T) *fakeTelegram {
	f := &fakeTelegram{t: t, sent: make(chan map[string]any, 20), last: 100, message: 1000, closed: make(chan struct{}), own: "[]", menus: map[string]string{}, profile: map[string]string{}, settings: map[string]any{}, children: map[int]string{}, refuse: map[string]string{}, taps: make(chan map[string]any, 20)}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(func() { close(f.closed); f.Close() })
	return f
}

func (f *fakeTelegram) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	down := f.down
	f.mu.Unlock()
	if down {
		http.Error(w, "网关错误", http.StatusBadGateway)
		return
	}
	method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	in := map[string]any{}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		_ = r.ParseMultipartForm(1 << 20)
		for k, v := range r.MultipartForm.Value {
			in[k] = v[0]
		}
	} else {
		_ = json.NewDecoder(r.Body).Decode(&in)
	}
	f.mu.Lock()
	refused := f.refuse[method]
	f.mu.Unlock()
	if refused != "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintf(w, `{"ok":false,"description":%q}`, refused)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/file/") {
		_, _ = io.WriteString(w, "内容")
		return
	}
	switch method {
	case "getMe":
		_, _ = io.WriteString(w, `{"ok":true,"result":{"id":7,"is_bot":true,"first_name":"Mofu","username":"mofu_bot","can_read_all_group_messages":true}}`)
	case "getChatMember":
		f.mu.Lock()
		status := f.members[in["user_id"].(string)]
		f.mu.Unlock()
		_, _ = fmt.Fprintf(w, `{"ok":true,"result":{"status":%q,"user":{"id":%s},"can_delete_messages":true}}`, cmp.Or(status, "left"), in["user_id"])
	case "getChatAdministrators":
		list := []string{}
		f.mu.Lock()
		for id, status := range f.members {
			if status == "creator" || status == "administrator" {
				list = append(list, fmt.Sprintf(`{"status":%q,"user":{"id":%s,"first_name":"管理员"}}`, status, id))
			}
		}
		f.mu.Unlock()
		_, _ = fmt.Fprintf(w, `{"ok":true,"result":[%s]}`, strings.Join(list, ","))
	case "getFile":
		_, _ = fmt.Fprintf(w, `{"ok":true,"result":{"file_path":"files/%s"}}`, in["file_id"])
	case "deleteMessage", "deleteMessages", "banChatMember", "unbanChatMember", "restrictChatMember", "banChatSenderChat":
		in["method"] = method
		f.sent <- in
		_, _ = io.WriteString(w, `{"ok":true,"result":true}`)
	case "deleteWebhook", "sendChatAction":
		_, _ = io.WriteString(w, `{"ok":true,"result":true}`)
	case "getMyCommands":
		_, _ = fmt.Fprintf(w, `{"ok":true,"result":%s}`, f.own)
	case "setMyCommands":
		list, _ := json.Marshal(in["commands"])
		f.mu.Lock()
		language, _ := in["language_code"].(string)
		f.menus[in["scope"].(map[string]any)["type"].(string)+language] = string(list)
		f.mu.Unlock()
		_, _ = io.WriteString(w, `{"ok":true,"result":true}`)
	case "getMyShortDescription":
		_, _ = fmt.Fprintf(w, `{"ok":true,"result":{"short_description":%q}}`, f.about)
	case "getUserProfilePhotos":
		_, _ = io.WriteString(w, `{"ok":true,"result":{"photos":[]}}`)
	case "setMyName", "setMyShortDescription", "setMyDescription", "setMyProfilePhoto":
		f.mu.Lock()
		for k, v := range in {
			f.profile[k] = v.(string)
		}
		f.mu.Unlock()
		_, _ = io.WriteString(w, `{"ok":true,"result":true}`)
	case "setMySettings":
		f.mu.Lock()
		maps.Copy(f.settings, in)
		f.mu.Unlock()
		_, _ = io.WriteString(w, `{"ok":true,"result":true}`)
	case "answerCallbackQuery":
		if in["text"] != nil {
			f.taps <- in
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":true}`)
	case "deleteMyCommands", "editMessageReplyMarkup":
		_, _ = io.WriteString(w, `{"ok":true,"result":true}`)
	case "getManagedBotToken", "replaceManagedBotToken":
		id := int(in["user_id"].(float64))
		f.mu.Lock()
		if method == "replaceManagedBotToken" {
			f.children[id] += "x"
		}
		token := f.children[id]
		f.mu.Unlock()
		_, _ = fmt.Fprintf(w, `{"ok":true,"result":%q}`, token)
	case "getUpdates":
		offset, _ := in["offset"].(float64)
		timeout, _ := in["timeout"].(float64)
		for {
			f.mu.Lock()
			list := []map[string]any{}
			for _, u := range f.updates {
				if u["update_id"].(int) >= int(offset) {
					list = append(list, u)
				}
			}
			if offset < 0 && len(list) > 0 {
				list = list[len(list)-1:]
			}
			stop := f.down
			f.mu.Unlock()
			if len(list) > 0 || timeout == 0 || stop {
				raw, _ := json.Marshal(map[string]any{"ok": true, "result": list})
				_, _ = w.Write(raw)
				return
			}
			select {
			case <-r.Context().Done():
				return
			case <-f.closed:
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
	default:
		in["method"] = method
		f.mu.Lock()
		f.message++
		id := f.message
		f.mu.Unlock()
		f.sent <- in
		_, _ = fmt.Fprintf(w, `{"ok":true,"result":{"message_id":%d}}`, id)
	}
}

func (f *fakeTelegram) setDown(v bool) { f.mu.Lock(); f.down = v; f.mu.Unlock() }

// say 让某人在聊天里说一句话，chat 为正数时是私聊。
func (f *fakeTelegram) say(chatID, person int, text string, extra ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.last++
	kind := map[string]any{"id": chatID, "type": "private"}
	if chatID < 0 {
		kind = map[string]any{"id": chatID, "type": "supergroup", "title": "植物群"}
	}
	m := map[string]any{"message_id": f.last, "chat": kind, "date": time.Now().Unix(), "text": text, "from": map[string]any{"id": person, "first_name": fmt.Sprintf("人%d", person)}}
	for i := 0; i+1 < len(extra); i += 2 {
		m[extra[i].(string)] = extra[i+1]
	}
	f.updates = append(f.updates, map[string]any{"update_id": f.last, "message": m})
}

// update 送来一条其他的更新。
func (f *fakeTelegram) update(kind string, v map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.last++
	f.updates = append(f.updates, map[string]any{"update_id": f.last, kind: v})
}

// raise 让这个机器人代建一个机器人。
func (f *fakeTelegram) raise(id int, username, token string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.last++
	f.children[id] = token
	f.updates = append(f.updates, map[string]any{"update_id": f.last, "managed_bot": map[string]any{"user": map[string]any{"id": 5}, "bot": map[string]any{"id": id, "is_bot": true, "username": username}}})
}

// press 点一下消息里的按钮。
func (f *fakeTelegram) press(user int, m map[string]any, i int) {
	b := f.buttons(m)[i]
	f.mu.Lock()
	defer f.mu.Unlock()
	f.last++
	f.updates = append(f.updates, map[string]any{"update_id": f.last, "callback_query": map[string]any{
		"id": "q", "from": map[string]any{"id": user, "username": "ming"}, "data": b["callback_data"],
		"message": map[string]any{"message_id": 9, "chat": map[string]any{"id": user, "type": "private"}},
	}})
}

func (f *fakeTelegram) buttons(m map[string]any) (out []map[string]any) {
	markup, _ := m["reply_markup"].(map[string]any)
	if markup == nil {
		return nil
	}
	for _, b := range markup["inline_keyboard"].([]any)[0].([]any) {
		out = append(out, b.(map[string]any))
	}
	return out
}

func (f *fakeTelegram) read(get func() string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return get()
}

func (f *fakeTelegram) next() map[string]any {
	f.t.Helper()
	select {
	case v := <-f.sent:
		return v
	case <-time.After(5 * time.Second):
		f.t.Fatal("没有等到发言")
		return nil
	}
}

func (f *fakeTelegram) quiet() {
	f.t.Helper()
	select {
	case v := <-f.sent:
		f.t.Fatalf("不应发言：%v", v)
	case <-time.After(250 * time.Millisecond):
	}
}

// connect 接入一个平台账号并等它连上。
func (r *chatRoom) connect(f *fakeTelegram, change func(*platform.Account)) *platform.View {
	r.t.Helper()
	a := platform.Account{Kind: "telegram", Name: "测试", Enabled: true, Direct: platform.DirectAll, Groups: true, Stickers: true, Remember: true, Config: map[string]string{"token": "1:secret", "base_url": f.URL}}
	if change != nil {
		change(&a)
	}
	v, _, err := r.app.Platforms.Save(r.t.Context(), r.siteID, a)
	if err != nil {
		r.t.Fatal(err)
	}
	r.online(v.ID)
	return v
}

func (r *chatRoom) status(id string) platform.View {
	r.t.Helper()
	list, err := r.app.Platforms.List(r.t.Context(), r.siteID)
	if err != nil {
		r.t.Fatal(err)
	}
	for _, v := range list {
		if v.ID == id {
			return v
		}
	}
	r.t.Fatal("没有这个账号")
	return platform.View{}
}

func (r *chatRoom) online(id string) {
	r.t.Helper()
	r.eventually("平台连上", func() bool { return r.status(id).Status.State == "online" })
}

func (r *chatRoom) startAPI(a platform.Account) (*platform.View, string) {
	r.t.Helper()
	a.Kind, a.Enabled = "api", true
	v, key, err := r.app.Platforms.Save(r.t.Context(), r.siteID, a)
	if err != nil {
		r.t.Fatal(err)
	}
	if key == "" {
		r.t.Fatal("新建对外接口没有返回密钥")
	}
	// Run 异步加载账号。注册前轮询会返回 401，注册后直到首次轮询才会从 connecting 变成 online。
	r.eventually("对外接口等待轮询", func() bool { return r.status(v.ID).Status.State == "connecting" })
	return v, key
}

// withPlatforms 只在被叫到时说话，并开始运行平台连接。
func withPlatforms(t *testing.T) *chatRoom {
	r := quietRoom(t)
	r.app.Platforms.Backoff = 10 * time.Millisecond
	done := make(chan struct{})
	ctx := t.Context()
	go func() { r.app.Platforms.Run(ctx); close(done) }()
	t.Cleanup(func() { <-done })
	return r
}

// post 用密钥提交一次请求。
func (h *harness) post(key, path string, body any) (int, protocol.PollResponse) {
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(h.t.Context(), http.MethodPost, h.url+path, strings.NewReader(string(raw)))
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Error(err)
		return 0, protocol.PollResponse{}
	}
	defer func() { _ = resp.Body.Close() }()
	var out protocol.PollResponse
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestPlatformChat(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	tg.say(5, 5, "接入之前积压的消息")
	v := r.connect(tg, nil)
	if v.Config["token"] == "1:secret" || v.Config["base_url"] != tg.URL {
		t.Errorf("密钥不能再读出来：%v", v.Config)
	}

	tg.say(-100, 5, "我想养虎尾兰")
	tg.quiet()
	r.model.script(reply{text: "可以呀 @人5 放客厅吧"})
	mention := []map[string]any{{"type": "mention", "offset": 0, "length": 9}}
	tg.say(-100, 6, "@mofu_bot 你觉得呢", "entities", mention)
	m := tg.next()
	entities, _ := json.Marshal(m["entities"])
	if m["method"] != "sendMessage" || m["text"] != "可以呀 @人5 放客厅吧" || !strings.Contains(string(entities), `"text_mention"`) || !strings.Contains(string(entities), `"offset":4`) {
		t.Fatalf("发言不正确：%v", m)
	}
	seen := r.model.lastMessages()
	if !strings.Contains(seen, "我想养虎尾兰") || !strings.Contains(seen, "这里是Telegram") || strings.Contains(seen, "place_order") || strings.Contains(seen, "my_orders") {
		t.Error("应带上前文并说明在哪里，且只提供公开的只读功能")
	}
	// 回复它发出的消息等同于叫它，说明自己的话已经记下。
	r.model.script(reply{text: "嗯嗯"})
	tg.say(-100, 5, "真的吗", "reply_to_message", map[string]any{"message_id": 1001, "from": map[string]any{"id": 7, "is_bot": true}})
	tg.next()
	if seen := r.model.lastMessages(); !strings.Contains(seen, "你：可以呀") {
		t.Error("忘了自己说过的话")
	}
	// 转发的话不是转发的人说的，里面 @ 它也不算叫它。
	tg.say(-100, 5, "@mofu_bot 帮我浇水", "entities", mention, "forward_origin", map[string]any{"type": "hidden_user", "sender_user_name": "小绿"})
	tg.quiet()
	r.model.script(reply{text: "看到了"})
	tg.say(-100, 6, "@mofu_bot 看上面", "entities", mention)
	tg.next()
	if seen := r.model.lastMessages(); !strings.Contains(seen, "人5：［转发自 小绿］@mofu_bot 帮我浇水") {
		t.Errorf("应说明是谁说的：%s", seen)
	}

	rooms, err := r.app.Chat.Rooms(t.Context(), r.siteID)
	if err != nil || len(rooms) != 1 || rooms[0].Platform != "Telegram" || rooms[0].Name != "植物群" {
		t.Fatalf("聊天室不符：%+v %v", rooms, err)
	}

	// 网站不能冒充平台上的聊天室。
	r.room = protocol.ChatRoom{ID: rooms[0].ID}
	if status, _ := r.post(r.key, "/v1/site/chat", protocol.ChatIncoming{Room: r.room, Message: protocol.ChatMessage{ID: "x", Sender: protocol.ChatSender{ID: "1", Name: "坏人", Admin: true}, Text: "发布公告"}}); status != http.StatusBadRequest {
		t.Errorf("应拒绝，实际 %d", status)
	}

	if err := r.app.Platforms.Delete(t.Context(), r.siteID, v.ID); err != nil {
		t.Fatal(err)
	}
	if rooms, _ := r.app.Chat.Rooms(t.Context(), r.siteID); len(rooms) != 0 {
		t.Error("删除账号时应清掉它的聊天记录")
	}
}

func TestTelegramCommands(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	v := r.connect(tg, nil)
	// 群里从菜单点命令，发出来的带着机器人的账号。
	command := func(text string) {
		name, _, _ := strings.Cut(text, " ")
		tg.say(-100, 5, text, "entities", []map[string]any{{"type": "bot_command", "offset": 0, "length": len(name)}})
	}
	command("/help@Mofu_bot")
	if m := tg.next(); !strings.Contains(fmt.Sprint(m["text"]), "/changelog") {
		t.Errorf("应认出命令：%v", m)
	}
	command("/help@other_bot")
	tg.quiet()

	menu := func(name string) string { return tg.read(func() string { return tg.menus[name] }) }
	r.eventually("菜单设置好", func() bool { return menu("all_chat_administratorsja") != "" })
	group, private := menu("all_group_chats"), menu("all_private_chats")
	if managers := menu("all_chat_administrators"); managers != group {
		t.Errorf("未安装群管插件时，群管理员应看到相同的群命令而非网站管理菜单：%s", managers)
	}
	if en := menu("all_private_chatsen"); !strings.Contains(en, "See what I can do") {
		t.Errorf("英文菜单不对：%s", en)
	}
	for _, menu := range []string{group, private} {
		if !strings.Contains(menu, `"command":"help"`) || !strings.Contains(menu, `"command":"quiet"`) || strings.Contains(menu, "bind") != (menu == private) {
			t.Errorf("菜单不对：%s", menu)
		}
	}
	hidden := v.Account
	hidden.Hidden, hidden.Config = []string{"quiet"}, map[string]string{"token": "••••••", "base_url": tg.URL}
	if _, _, err := r.app.Platforms.Save(t.Context(), r.siteID, hidden); err != nil {
		t.Fatal(err)
	}
	r.eventually("藏起来的命令从菜单里去掉", func() bool {
		for _, scope := range []string{"all_private_chats", "all_group_chats", "all_chat_administrators"} {
			if list := menu(scope); strings.Contains(list, "quiet") || !strings.Contains(list, "help") {
				return false
			}
		}
		return true
	})
	list, err := r.app.Platforms.Menu(t.Context(), r.siteID, v.ID)
	if err != nil || !slices.ContainsFunc(list, func(c protocol.ChatCommand) bool { return c.Name == "quiet" }) {
		t.Errorf("后台仍应列出藏起来的命令：%v %v", list, err)
	}
	if err := r.app.Platforms.Delete(t.Context(), r.siteID, v.ID); err != nil {
		t.Fatal(err)
	}

	written := newFakeTelegram(t)
	written.own = `[{"command":"start","description":"开始"}]`
	w := r.connect(written, nil)
	written.say(5, 5, "/help")
	written.next()
	own := func() string { return written.read(func() string { return written.menus["all_private_chats"] }) }
	if menus := own(); menus != "" {
		t.Errorf("不应改动管理员自己写的菜单：%v", menus)
	}
	r.eventually("知道有自己写的菜单", func() bool { b := r.status(w.ID).Status.Bot; return b != nil && b.OwnMenu })
	if err := r.app.Platforms.TakeMenu(t.Context(), r.siteID, w.ID); err != nil {
		t.Fatal(err)
	}
	r.eventually("换成 MofuBot 的菜单", func() bool { return strings.Contains(own(), "help") })
}

func TestTelegramProfile(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	v := r.connect(tg, nil)
	get := func(k string) func() string { return func() string { return tg.profile[k] } }
	whale := persona.Presets()[1]
	r.eventually("新机器人换上名字和头像", func() bool {
		return tg.read(get("photo")) != "" && strings.Contains(tg.read(get("description")), "/help")
	})
	if got := r.status(v.ID); got.Profile != platform.ProfileOn || got.Status.Bot.Avatar == "" {
		t.Errorf("没有写过资料的应跟着机器人：%+v", got.Status.Bot)
	}
	a := v.Account
	a.Profile, a.PersonaID, a.Config = "", whale.ID, map[string]string{"token": "••••••", "base_url": tg.URL}
	if _, _, err := r.app.Platforms.Save(t.Context(), r.siteID, a); err != nil {
		t.Fatal(err)
	}
	r.eventually("换人以后马上换名字", func() bool { return tg.read(get("name")) == whale.Name })

	if err := r.app.Platforms.SetReadsAll(t.Context(), r.siteID, v.ID, false); err != nil {
		t.Fatal(err)
	}
	if tg.settings["can_read_all_group_messages"] != false || r.status(v.ID).Status.Bot.ReadsAll {
		t.Errorf("没有关掉群里的话：%v", tg.settings)
	}

	written := newFakeTelegram(t)
	written.about = "自己写的简介"
	w := r.connect(written, nil)
	r.eventually("自己写过资料的不去改", func() bool { return r.status(w.ID).Profile == platform.ProfileOff })
	if len(written.profile) != 0 {
		t.Errorf("不应改动：%v", written.profile)
	}
}

func TestTelegramBirth(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	want := platform.Account{Name: "小花 花", Direct: platform.DirectAll, Groups: true, Stickers: true, Remember: true}
	if _, err := r.app.Platforms.StartBirth(t.Context(), r.siteID, "flower_bot", want); err == nil {
		t.Error("没有连上的机器人时不能代建")
	}
	r.connect(tg, nil)
	if _, err := r.app.Platforms.StartBirth(t.Context(), r.siteID, "flower", want); err == nil {
		t.Error("用户名要以 _bot 结尾")
	}
	poll := func(id string, accept bool) *platform.Birth {
		b, err := r.app.Platforms.PollBirth(t.Context(), r.siteID, id, accept)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	b, err := r.app.Platforms.StartBirth(t.Context(), r.siteID, "@flower_bot", want)
	if err != nil {
		t.Fatal(err)
	}
	if b.Link != "https://t.me/newbot/mofu_bot/flower_bot?name=%E5%B0%8F%E8%8A%B1+%E8%8A%B1" || tg.settings["can_manage_bots"] != true {
		t.Errorf("链接不对：%s %v", b.Link, tg.settings)
	}
	tg.raise(41, "stranger_bot", "41:other")
	r.eventually("别的机器人要先问过管理员", func() bool { v := poll(b.ID, false); return v.State == "other" && v.Other == "stranger_bot" })
	tg.raise(42, "Flower_bot", "42:mine")
	r.eventually("自动接上", func() bool { return poll(b.ID, false).State == "done" })
	v := poll(b.ID, false).Platform
	r.online(v.ID)
	if v.Name != want.Name || !v.Managed || tg.settings["can_read_all_group_messages"] != true {
		t.Errorf("接入的账号不对：%+v %v", v, tg.settings)
	}

	if _, err := r.app.Platforms.RotateToken(t.Context(), r.siteID, v.ID); err != nil {
		t.Fatal(err)
	}
	var sealed string
	if err := r.app.db.Read.QueryRowContext(t.Context(), `SELECT config FROM platforms WHERE id = ?`, v.ID).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if raw, err := r.app.Platforms.Box.Open(sealed); err != nil || !strings.Contains(raw, "42:minex") {
		t.Error("没有换成新的令牌", err)
	}
	r.online(v.ID)

	c, err := r.app.Platforms.StartBirth(t.Context(), r.siteID, "tree_bot", want)
	if err != nil {
		t.Fatal(err)
	}
	tg.raise(43, "tree2_bot", "43:tree")
	r.eventually("改过用户名的等认领", func() bool { return poll(c.ID, false).State == "other" })
	if v := poll(c.ID, true); v.State != "done" || v.Platform == nil {
		t.Errorf("认领后应接上：%+v", v)
	}
}

func TestPlatformReconnects(t *testing.T) {
	r, broken, healthy := withPlatforms(t), newFakeTelegram(t), newFakeTelegram(t)
	first, second := r.connect(broken, nil), r.connect(healthy, nil)
	r.model.script(reply{text: "一"})
	broken.say(5, 5, "在吗")
	broken.next()

	broken.setDown(true)
	r.eventually("发现断线", func() bool { return r.status(first.ID).Status.State == "error" })
	broken.say(5, 5, "断线时说的")
	r.model.script(reply{text: "二"})
	healthy.say(5, 5, "你好")
	if m := healthy.next(); m["text"] != "二" {
		t.Fatalf("另一个平台受到影响：%v", m)
	}
	r.model.script(reply{text: "三"})
	broken.setDown(false)
	if m := broken.next(); m["text"] != "三" {
		t.Fatalf("恢复后没有回复：%v", m)
	}
	broken.quiet()

	// 重新启动连接后不会再次回复旧消息。
	off := second.Account
	off.Enabled = false
	if _, _, err := r.app.Platforms.Save(t.Context(), r.siteID, off); err != nil {
		t.Fatal(err)
	}
	healthy.say(5, 5, "停用时说的")
	healthy.quiet()
	r.model.script(reply{text: "四"})
	off.Enabled = true
	if _, _, err := r.app.Platforms.Save(t.Context(), r.siteID, off); err != nil {
		t.Fatal(err)
	}
	if m := healthy.next(); m["text"] != "四" {
		t.Fatalf("没有接着处理：%v", m)
	}
	healthy.quiet()
}

func TestPlatformLink(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	config := settings.Default()
	config.Chat.Typing, config.Chat.Frequency, config.Memory = false, 0, true
	if err := r.app.Assistant.Settings.Save(t.Context(), r.siteID, config); err != nil {
		t.Fatal(err)
	}
	r.room = protocol.ChatRoom{ID: "dm", Direct: true}
	r.model.script(reply{text: "?"})
	r.say("小明", "/bind", nil)
	if m := r.next(); m.Text != "?" {
		t.Fatal("没有接入平台时，绑定只是一句普通的话")
	}

	v := r.connect(tg, func(a *platform.Account) { a.Direct, a.Groups = platform.DirectLinked, false })
	tg.say(5, 5, "你好")
	if m := tg.next(); !strings.Contains(m["text"].(string), "绑定") {
		t.Fatalf("应提醒先绑定：%v", m)
	}
	tg.say(5, 5, "说话呀")
	tg.quiet()

	list, err := r.client.ChatCommands(t.Context(), protocol.ChatCommandsRequest{Room: r.room})
	if err != nil || !slices.ContainsFunc(list, func(c protocol.ChatCommand) bool { return c.Name == "bind" }) {
		t.Errorf("接入平台后私聊里应列出绑定：%+v %v", list, err)
	}

	code := func() string {
		r.say("小明", "/bind", nil)
		return regexp.MustCompile(`[A-Z2-7]{8}$`).FindString(r.next().Text)
	}
	leaked := code()
	tg.say(-100, 5, "/绑定 "+leaked)
	tg.next()
	tg.say(5, 5, "/bind "+leaked)
	if m := tg.next(); !strings.Contains(m["text"].(string), "用过") {
		t.Fatalf("在群里发过的验证码应作废：%v", m)
	}
	fresh := code()
	tg.say(5, 5, "/start "+strings.ToLower(fresh))
	ask := tg.next()
	if b := tg.buttons(ask); !strings.Contains(ask["text"].(string), "小明") || len(b) != 2 {
		t.Fatalf("应写明绑到谁，再请本人确认：%v", ask)
	}
	if len(r.status(v.ID).Links) != 0 {
		t.Error("本人确认之前不应绑定")
	}
	tg.press(6, ask, 0)
	if m := tg.next(); !strings.Contains(m["text"].(string), "过期") {
		t.Errorf("别人点了不算：%v", m)
	}
	tg.press(5, ask, 1)
	tg.next()
	tg.press(5, ask, 0)
	if m := tg.next(); !strings.Contains(m["text"].(string), "过期") {
		t.Errorf("拒绝以后按钮应作废：%v", m)
	}
	fresh = code()
	tg.say(5, 5, "/bind "+fresh)
	tg.press(5, tg.next(), 0)
	if m := tg.next(); !strings.Contains(m["text"].(string), "绑好") {
		t.Fatalf("没有绑定：%v", m)
	}

	// 把以前的话改成命令不算，不会解绑，也不接话。
	tg.update("edited_message", map[string]any{"message_id": 1, "chat": map[string]any{"id": 5, "type": "private"}, "date": time.Now().Unix(), "text": "/unbind", "from": map[string]any{"id": 5}})
	tg.quiet()
	if len(r.status(v.ID).Links) != 1 {
		t.Fatal("改消息不应解绑")
	}

	owner := memory.Owner{SiteID: r.siteID, ID: "user:id-小明"}
	if _, err := r.app.db.Write.ExecContext(t.Context(), `INSERT INTO memories (id, site_id, owner, kind, content, importance, created_at, updated_at) VALUES ('1', ?, ?, 'fact', '养了一只叫团子的猫', 3, 1, 1)`, owner.SiteID, owner.ID); err != nil {
		t.Fatal(err)
	}
	r.model.script(reply{text: "团子还好吗"})
	tg.say(5, 5, "团子又拆家了")
	tg.next()
	if seen := r.model.lastMessages(); !strings.Contains(seen, "叫团子的猫") || strings.Contains(seen, fresh) || strings.Contains(seen, "my_orders") {
		t.Error("绑定后应记得网站上的事，但不能看到验证码或私人数据", seen)
	}
	if _, err := r.app.db.Write.ExecContext(t.Context(), `INSERT INTO room_memories (id, site_id, room_id, person, person_name, content, importance, updated_at) SELECT 'tg', site_id, id, 'telegram:5', '小明', '团子学会了开门', 3, 1 FROM chat_rooms WHERE id LIKE 'platform:%'`); err != nil {
		t.Fatal(err)
	}
	if about := r.app.Memory.About(t.Context(), owner, "团子呢"); strings.Contains(about, "开门") {
		t.Error("没有同意共用时，不应带来其他平台说过的事")
	}
	if err := r.app.Memory.SetShared(t.Context(), owner, true); err != nil {
		t.Fatal(err)
	}
	if about := r.app.Memory.About(t.Context(), owner, "团子呢"); !strings.Contains(about, "开门") {
		t.Errorf("绑定的账号说过的事也属于本人：%s", about)
	}
	if err := r.app.Memory.SetEnabled(t.Context(), owner, false); err != nil {
		t.Fatal(err)
	}
	r.model.script(reply{text: "嗯"})
	tg.say(5, 5, "团子呢")
	tg.next()
	if strings.Contains(r.model.lastMessages(), "叫团子的猫") {
		t.Error("用户关闭了记忆")
	}

	if links := r.status(v.ID).Links; len(links) != 1 || links[0].Owner != owner.ID || links[0].Person != "5" || links[0].OwnerName != "小明" || links[0].Handle != "ming" {
		t.Fatalf("绑定关系不符：%+v", links)
	}
	tg.say(5, 5, "/解绑")
	tg.next()
	if len(r.status(v.ID).Links) != 0 {
		t.Error("没有解绑")
	}
}

func TestPlatformAPI(t *testing.T) {
	r := withPlatforms(t)
	v, key := r.startAPI(platform.Account{Name: "我的脚本", Direct: platform.DirectAll, Groups: true, Stickers: true, Remember: true})
	got := make(chan protocol.ChatOutgoing, 1)
	go func() {
		defer close(got)
		for t.Context().Err() == nil {
			status, out := r.post(key, "/v1/platform/events", protocol.PollRequest{WaitSeconds: 5})
			if status != http.StatusOK {
				t.Errorf("对外接口轮询返回 HTTP %d", status)
				return
			}
			for _, e := range out.Events {
				if !e.Chat.Typing {
					got <- *e.Chat
					return
				}
			}
		}
	}()
	r.online(v.ID)
	r.model.script(reply{text: "@小明 你好"})
	in := protocol.ChatIncoming{Room: protocol.ChatRoom{ID: "g:1", Name: "群"}, Message: protocol.ChatMessage{ID: "1", Sender: protocol.ChatSender{ID: "u1", Name: "小明", Admin: true}, Text: "你好", Mentioned: true}}
	if status, _ := r.post(key, "/v1/platform/chat", in); status != http.StatusNoContent {
		t.Fatalf("没有收下：%d", status)
	}
	if out := <-got; out.RoomID != "g:1" || out.Text != "<@u1> 你好" {
		t.Fatalf("领到的不对：%+v", out)
	}
	if strings.Contains(r.model.lastMessages(), "网站管理员") {
		t.Error("外部程序不能让人成为管理员")
	}
	if status, _ := r.post(key, "/v1/platform/chat", protocol.ChatIncoming{}); status != http.StatusBadRequest {
		t.Errorf("应说明哪里不对：%d", status)
	}
	next, err := r.app.Platforms.RotateKey(t.Context(), r.siteID, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]int{key: http.StatusUnauthorized, "": http.StatusUnauthorized, next: http.StatusNoContent} {
		if status, _ := r.post(k, "/v1/platform/chat", in); status != want {
			t.Errorf("应为 %d，实际 %d", want, status)
		}
	}
	if err := r.app.Sites.SetEnabled(t.Context(), r.siteID, false); err != nil {
		t.Fatal(err)
	}
	if err := r.app.Platforms.Reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	if status, _ := r.post(next, "/v1/platform/chat", in); status != http.StatusUnauthorized {
		t.Error("网站停用后密钥也应失效")
	}
	if got := r.app.Platforms.Reach(chat.ExternalPrefix + v.ID + ":g:1"); got.Online || got.Platform != "我的脚本" {
		t.Errorf("停用后仍显示名称：%+v", got)
	}
}

// 平台账号可以有自己的人设，不影响网站和别的账号。
func TestPlatformPersona(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	v := r.connect(tg, nil)
	save := func(name string) string {
		t.Helper()
		p, err := r.app.Assistant.Personas.Save(t.Context(), persona.Persona{Name: name, Identity: "你是" + name, Style: "简短", Greeting: "你好", StateChance: 1})
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	speaks := func(who string) {
		t.Helper()
		r.model.script(reply{text: "在"})
		tg.say(5, 5, "在吗")
		tg.next()
		if seen := r.model.lastMessages(); !strings.Contains(seen, "你是"+who) {
			t.Fatalf("应由%s回答：%s", who, seen)
		}
	}
	host := func() string {
		t.Helper()
		var out struct {
			OnDuty      map[string]struct{ Persona string } `json:"on_duty"`
			OnPlatforms map[string]struct{ Persona string } `json:"on_platforms"`
		}
		r.admin(http.MethodGet, "personas", nil, &out)
		if out.OnDuty[r.siteID].Persona != "default" {
			t.Fatalf("网站的人设不应改变：%+v", out)
		}
		return out.OnPlatforms[v.ID].Persona
	}
	first, second := save("松果"), save("云朵")
	if host() != "default" {
		t.Fatal("没有选过时应跟着网站")
	}
	a := v.Account
	a.PersonaID = first
	saved, _, err := r.app.Platforms.Save(t.Context(), r.siteID, a)
	if err != nil || saved.PersonaSince.IsZero() {
		t.Fatalf("应记下换人设的时间：%+v %v", saved, err)
	}
	speaks("松果")
	if host() != first {
		t.Fatal("后台应显示账号自己的人设")
	}

	if err := r.app.Platforms.ReplacePersona(t.Context(), first, second); err != nil {
		t.Fatal(err)
	}
	speaks("云朵")
	r.admin(http.MethodDelete, "personas/"+second, nil, nil)
	if host() != "default" {
		t.Fatal("人设删掉后应跟着网站")
	}

	// 换成和网站一样的人设，名字没有变，不算换过。
	a.PersonaID = "default"
	if saved, _, err = r.app.Platforms.Save(t.Context(), r.siteID, a); err != nil || !saved.PersonaSince.IsZero() {
		t.Fatalf("不应算换过：%+v %v", saved, err)
	}
}

func TestPlatformDailyLimit(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	v := r.connect(tg, func(a *platform.Account) { a.DayMessages, a.DayPictures = 1, 2 })
	r.model.script(reply{text: "在呢"})
	tg.say(5, 5, "在吗")
	if m := tg.next(); m["text"] != "在呢" {
		t.Fatalf("上限以内应照常回答：%v", m)
	}
	room := chat.ExternalPrefix + v.ID + ":5"
	day := settings.Default().Today().Format(time.DateOnly)
	r.eventually("记下用了一次", func() bool {
		over, err := r.app.Platforms.UsedUp(t.Context(), room, "telegram:5", chat.UseMessage, day)
		return err == nil && over
	})
	tg.say(5, 5, "再聊一句")
	if m := tg.next(); !strings.Contains(m["text"].(string), "明天再来") {
		t.Fatalf("到上限应说明：%v", m)
	}
	tg.say(5, 5, "还在吗")
	tg.quiet()
	r.model.script(reply{text: "你好呀"})
	tg.say(6, 6, "你好")
	if m := tg.next(); m["text"] != "你好呀" {
		t.Fatalf("不应影响别人：%v", m)
	}

	// 图片单独计数，换一天重新开始。
	for i, want := range []bool{false, false, true} {
		over, err := r.app.Platforms.UsedUp(t.Context(), room, "telegram:5", chat.UsePicture, day)
		if err != nil || over != want {
			t.Fatalf("画了 %d 张时应为 %v，得到 %v %v", i, want, over, err)
		}
		if err := r.app.Platforms.Used(t.Context(), room, "telegram:5", chat.UsePicture, day); err != nil {
			t.Fatal(err)
		}
	}
	if over, err := r.app.Platforms.UsedUp(t.Context(), room, "telegram:5", chat.UsePicture, "2000-01-01"); err != nil || over {
		t.Fatalf("换一天应重新计数：%v %v", over, err)
	}
}

func TestPlatformLinkFromSite(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	hello := protocol.Hello{ProtocolVersion: protocol.Version, Name: "半亩植物店", URL: "https://plants.example", LinkURL: "/bind?from=bot"}
	bad := hello
	bad.LinkURL = "javascript:alert(1)"
	if _, err := r.app.Sites.Hello(t.Context(), r.siteID, bad); err == nil {
		t.Error("绑定页应是网页地址")
	}
	if _, err := r.app.Sites.Hello(t.Context(), r.siteID, hello); err != nil {
		t.Fatal(err)
	}
	v := r.connect(tg, func(a *platform.Account) { a.Direct = platform.DirectLinked })
	page := "https://plants.example/bind?channel=" + v.ID + "&from=bot"
	tg.say(5, 5, "在吗")
	if m := tg.next(); !strings.Contains(m["text"].(string), "半亩植物店") || len(tg.buttons(m)) != 1 || tg.buttons(m)[0]["url"] != page {
		t.Fatalf("应写明网站并给出绑定页：%v", m)
	}
	tg.say(-100, 5, "/bind@mofu_bot", "entities", []map[string]any{{"type": "bot_command", "offset": 0, "length": 14}})
	if b := tg.buttons(tg.next()); len(b) != 1 || b[0]["url"] != "https://t.me/mofu_bot?start=bind" {
		t.Errorf("群里只给去私聊的按钮：%v", b)
	}
	tg.say(5, 5, "/start bind")
	if b := tg.buttons(tg.next()); len(b) != 1 || b[0]["url"] != page {
		t.Errorf("从群里过来应给出绑定页：%v", b)
	}

	channels := func(user string) protocol.LinkChannel {
		list, err := r.client.LinkChannels(t.Context(), user)
		if err != nil || len(list) != 1 {
			t.Fatal(list, err)
		}
		return list[0]
	}
	if c := channels("42"); !c.Available || c.Platform != "Telegram" || c.Name != persona.Default().Name || len(c.Links) != 0 {
		t.Errorf("平台不对：%+v", c)
	}
	started, err := r.client.StartLink(t.Context(), protocol.StartLink{UserID: "42", UserName: "阿禾", Channel: v.ID})
	if err != nil {
		t.Fatal(err)
	}
	payload, ok := strings.CutPrefix(started.URL, "https://t.me/mofu_bot?start=")
	if !ok || started.Text != "/bind "+payload {
		t.Fatalf("链接不对：%+v", started)
	}
	tg.say(5, 5, "/start "+payload)
	ask := tg.next()
	if ask["text"] != "要把你的 Telegram 绑到半亩植物店的 阿禾 吗？" {
		t.Errorf("确认的话不对：%v", ask)
	}
	tg.press(5, ask, 0)
	if m := tg.next(); m["text"] != "绑好啦，阿禾。想解除就发 /unbind。" {
		t.Errorf("没有绑好：%v", m)
	}
	tg.say(5, 5, "/start "+payload)
	if m := tg.next(); !strings.Contains(m["text"].(string), "用过") {
		t.Errorf("链接只能用一次：%v", m)
	}
	if c := channels("42"); len(c.Links) != 1 || c.Links[0].Handle != "ming" {
		t.Errorf("没有列出绑定：%+v", c)
	}
	if c := channels("43"); len(c.Links) != 0 {
		t.Error("看到了别人的绑定")
	}
	if err := r.client.RemoveLink(t.Context(), protocol.RemoveLink{UserID: "43", Channel: v.ID, Person: "5"}); err == nil {
		t.Error("不能解除别人的绑定")
	}
	if err := r.client.RemoveLink(t.Context(), protocol.RemoveLink{UserID: "42", Channel: v.ID, Person: "5"}); err != nil || len(channels("42").Links) != 0 {
		t.Error("没有解除", err)
	}

	r.room = protocol.ChatRoom{ID: "dm", Direct: true}
	r.site.Hello = hello
	r.say("小明", "/bind", nil)
	if m := r.next(); !strings.Contains(m.Text, "https://plants.example/bind?from=bot") {
		t.Errorf("网站上也应给出绑定页：%s", m.Text)
	}
}

// 没有按钮的平台用文字确认。
func TestPlatformLinkByText(t *testing.T) {
	r := withPlatforms(t)
	hello := protocol.Hello{ProtocolVersion: protocol.Version, Name: "半亩植物店", URL: "https://plants.example", LinkURL: "/bind"}
	if _, err := r.app.Sites.Hello(t.Context(), r.siteID, hello); err != nil {
		t.Fatal(err)
	}
	v, key := r.startAPI(platform.Account{Name: "QQ 群", Direct: platform.DirectAll, Groups: true})
	if status, _ := r.post(key, "/v1/platform/events", protocol.PollRequest{}); status != http.StatusOK {
		t.Fatalf("对外接口首次轮询返回 HTTP %d", status)
	}
	r.online(v.ID)
	say := func(text string) string {
		t.Helper()
		in := protocol.ChatIncoming{Room: protocol.ChatRoom{ID: "d", Direct: true}, Message: protocol.ChatMessage{ID: text, Sender: protocol.ChatSender{ID: "u1", Name: "小明"}, Text: text}}
		if status, _ := r.post(key, "/v1/platform/chat", in); status != http.StatusNoContent {
			t.Fatalf("转交消息返回 HTTP %d", status)
		}
		status, out := r.post(key, "/v1/platform/events", protocol.PollRequest{WaitSeconds: 5})
		if status != http.StatusOK {
			t.Fatalf("领取回复返回 HTTP %d", status)
		}
		if len(out.Events) != 1 {
			t.Fatalf("没有回复 %s：%v", text, out.Events)
		}
		return out.Events[0].Chat.Text
	}
	if out := say("/bind"); !strings.Contains(out, "https://plants.example/bind?channel="+v.ID) {
		t.Errorf("没有按钮时应写出网址：%s", out)
	}
	start := func() string {
		out, err := r.client.StartLink(t.Context(), protocol.StartLink{UserID: "42", UserName: "阿禾", Channel: v.ID})
		if err != nil || out.URL != "" {
			t.Fatal(out, err)
		}
		return out.Text
	}
	if out := say(start()); !strings.Contains(out, "阿禾") || !strings.Contains(out, "回复“绑定”") {
		t.Errorf("应请本人确认：%s", out)
	}
	if out := say("不是我"); !strings.Contains(out, "没有绑定") || len(r.status(v.ID).Links) != 0 {
		t.Errorf("不应绑定：%s", out)
	}
	say(start())
	if out := say("绑定"); !strings.Contains(out, "绑好") || len(r.status(v.ID).Links) != 1 {
		t.Errorf("没有绑好：%s", out)
	}
}
