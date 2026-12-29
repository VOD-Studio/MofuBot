package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/protocol"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

const guardManifest = `{"id":"guard","name":"Guard","version":"1","protocol":1,"command":["./plugin"],"requires":["chat/1","moderation/1"],"permissions":[%s]}`

// guard 装好管群的测试插件，permissions 是给它的权限。
func (r *chatRoom) guard(permissions ...string) {
	r.t.Helper()
	list := make([]string, 0, len(permissions))
	for _, p := range permissions {
		list = append(list, `{"id":"`+p+`"}`)
	}
	archive := pack(r.t, map[string][]byte{"plugin.json": fmt.Appendf(nil, guardManifest, strings.Join(list, ",")), "plugin": buildPlugin(r.t, "./testdata/guard")})
	if code := r.admin("POST", "plugins", archive, nil); code != 200 {
		r.t.Fatal(code)
	}
	if code := r.admin("PUT", "plugins/guard", []byte(`{"enabled":true,"access":"all","sites":[],"people":[],"config":{}}`), nil); code != 200 {
		r.t.Fatal(code)
	}
	r.eventually("插件启动", func() bool {
		v, err := r.app.Plugins.Get("guard")
		return err == nil && v.State == plugin.StateRunning
	})
}

func TestTelegramPluginModeration(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	tg.members = map[string]string{"1": "creator", "5": "member", "6": "member", "7": "administrator"}
	v := r.connect(tg, nil)
	r.guard(sdk.PermissionChatRead, sdk.PermissionChatSend, sdk.PermissionChatModerate)
	menu, err := r.app.Platforms.Menu(t.Context(), r.siteID, v.ID)
	if err != nil || slices.ContainsFunc(menu, func(c protocol.ChatCommand) bool { return c.Name == "do" }) {
		t.Fatalf("有群管理权限的命令不应出现在点选即发送的菜单里：%+v %v", menu, err)
	}
	const group = -1001
	text := func(want string) {
		t.Helper()
		if m := tg.next(); m["text"] != want {
			t.Fatalf("应回复 %q，实际 %v", want, m)
		}
	}
	do := func(m map[string]any, method, person string) {
		t.Helper()
		if m["method"] != method || fmt.Sprint(m["user_id"]) != person || m["chat_id"] != "-1001" {
			t.Fatalf("应执行 %s，实际 %v", method, m)
		}
	}

	// 广告在被回应之前删掉，@ 了也不接话，聊天记录里也不留。
	mention := []map[string]any{{"type": "mention", "offset": 0, "length": 9}}
	tg.say(group, 5, "@mofu_bot 加我领红包", "entities", mention)
	if m := tg.next(); m["method"] != "deleteMessage" || m["chat_id"] != "-1001" {
		t.Fatalf("应删掉广告：%v", m)
	}
	tg.quiet()
	// 转发、藏在文字后面的网址、别的机器人带来的按钮和视频都看得到。
	tg.say(group, 5, "", "caption", "点这里", "caption_entities", []map[string]any{{"type": "text_link", "offset": 0, "length": 3, "url": "https://ad.example"}},
		"forward_origin", map[string]any{"type": "channel", "chat": map[string]any{"id": -1009, "title": "广告频道", "username": "ads"}}, "media_group_id", "a1",
		"video", map[string]any{"file_id": "v1", "file_size": 6, "duration": 9, "mime_type": "video/mp4"}, "via_bot", map[string]any{"id": 9, "username": "gif"},
		"reply_markup", map[string]any{"inline_keyboard": []any{[]any{map[string]any{"text": "进群", "url": "https://t.me/ad"}}}})
	tg.say(group, 1, "/do history a1")
	var list []sdk.ChatMessage
	if err := json.Unmarshal([]byte(tg.next()["text"].(string)), &list); err != nil || len(list) != 1 {
		t.Fatalf("应查到相册里的那条：%v %v", list, err)
	}
	if m := list[0]; m.Text != "点这里" || m.Forward == nil || *m.Forward != (sdk.ChatForward{ID: "telegram:-1009", Name: "广告频道", Username: "ads"}) || !slices.Equal(m.Links, []string{"https://ad.example", "https://t.me/ad"}) || m.Via != "gif" ||
		len(m.Attachments) != 1 || m.Attachments[0].Kind != sdk.AttachVideo || m.Attachments[0].Ref != "v1" || m.Sender.ID != "telegram:5" || m.GroupID != "platform:"+v.ID+":-1001" {
		t.Fatalf("内容不完整：%+v", m)
	}
	tg.say(group, 1, "/do media v1")
	text("视频.mp4 6 内容")
	// 先发正常的话再改成广告，也会看到。
	tg.say(group, 5, "大家好")
	tg.update("edited_message", map[string]any{"message_id": tg.last, "chat": map[string]any{"id": group, "type": "supergroup"}, "date": time.Now().Unix(), "text": "加我领红包", "from": map[string]any{"id": 5}})
	if m := tg.next(); m["method"] != "deleteMessage" {
		t.Fatalf("改成广告也应删掉：%v", m)
	}

	// 命令知道是谁说的、回复了哪条。
	tg.say(group, 1, "/do me", "reply_to_message", map[string]any{"message_id": 77, "from": map[string]any{"id": 5}})
	text("telegram:1  管理=true 回复=77")
	tg.say(group, 1, "/do me", "message_thread_id", 78, "reply_to_message", map[string]any{"message_id": 78, "from": map[string]any{"id": 5}})
	text("telegram:1  管理=true 回复=78")
	tg.say(group, 1, "/do me", "is_topic_message", true, "message_thread_id", 79, "reply_to_message", map[string]any{"message_id": 79, "from": map[string]any{"id": 5}})
	text("telegram:1  管理=true 回复=")
	tg.say(group, 5, "/do me")
	text("telegram:5  管理=false 回复=")

	// 模型调用工具时也一样。
	r.model.script(reply{tools: []toolUse{{"guard__who", `{}`}}}, reply{text: "看好了"})
	tg.say(group, 1, "@mofu_bot 我是谁", "entities", mention)
	if m := tg.next(); m["text"] != "*telegram:1 管理=true" || m["link_preview_options"] == nil || !strings.Contains(fmt.Sprint(m["entities"]), "bold") {
		t.Fatalf("工具应知道是群主在问，加粗写成样式：%v", m)
	}
	text("看好了")

	tg.say(group, 1, "/do mute telegram:5")
	m := tg.next()
	do(m, "restrictChatMember", "5")
	if until := int64(m["until_date"].(float64)) - time.Now().Unix(); until < 50 || until > 70 {
		t.Errorf("太短的禁言会被当作一直，应延长到一分钟：%d", until)
	}
	if m["permissions"].(map[string]any)["can_send_messages"] != false {
		t.Errorf("应不能说话：%v", m)
	}
	text("好了")
	tg.say(group, 1, "/do kick telegram:5")
	do(tg.next(), "unbanChatMember", "5")
	text("好了")
	// 群主、管理员和机器人自己动不了。
	for _, person := range []string{"1", "7"} {
		tg.say(group, 5, "/do ban telegram:"+person)
		text("被拒绝：平台没有接受：不能处罚群主、管理员和机器人自己")
	}
	tg.say(group, 6, "我说过的话")
	tg.say(group, 1, "/do ban telegram:6")
	do(tg.next(), "banChatMember", "6")
	text("好了")
	if left, err := r.app.Chat.History(t.Context(), sdk.ChatMessagesParams{Room: sdk.RoomRef{SiteID: r.siteID, RoomID: "platform:" + v.ID + ":-1001"}, Sender: "telegram:6"}); err != nil || len(left) != 0 {
		t.Errorf("封禁后他说过的话应一起去掉：%v %v", left, err)
	}
	tg.read(func() string {
		tg.refuse["banChatMember"] = "Bad Request: not enough rights to restrict/unrestrict chat member"
		return ""
	})
	tg.say(group, 1, "/do ban telegram:5")
	text("被拒绝：Telegram：机器人不是群管理员，或没有这项权限")
	// 群主说的删不掉，私聊里的也不能碰。
	tg.say(group, 1, "群主说的话")
	tg.say(group, 5, fmt.Sprintf("/do delete here %d", tg.last))
	text("被拒绝：平台没有接受：不能处罚群主、管理员和机器人自己")
	tg.say(group, 5, "/do delete 5 1")
	text("做不了：这个平台做不了：只能用在群里")
	// 只有 chat.send 时删不了别人的话。
	tg.say(group, 1, "/do erase 77")
	text("被拒绝：平台没有接受：只能删自己发的消息")
	tg.say(group, 1, "/do rooms")
	var rooms []sdk.ChatRoom
	if err := json.Unmarshal([]byte(tg.next()["text"].(string)), &rooms); err != nil || len(rooms) != 1 || !rooms[0].Moderation || rooms[0].Name != "植物群" || rooms[0].Rights == nil || !rooms[0].Rights.Delete || rooms[0].Rights.Restrict {
		t.Fatalf("聊天室不符：%+v %v", rooms, err)
	}
}

func TestTelegramPluginButtons(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	tg.members = map[string]string{"1": "creator"}
	r.connect(tg, nil)
	r.guard(sdk.PermissionChatRead, sdk.PermissionChatSend)
	const group = -1001
	chat := map[string]any{"id": group, "type": "supergroup", "title": "植物群"}
	who := map[string]any{"id": 8, "first_name": "新人"}
	tg.update("chat_member", map[string]any{"chat": chat, "from": who, "date": 1, "old_chat_member": map[string]any{"status": "left", "user": who}, "new_chat_member": map[string]any{"status": "member", "user": who}})
	m := tg.next()
	entities, _ := json.Marshal(m["entities"])
	keys := m["reply_markup"].(map[string]any)["inline_keyboard"].([]any)
	if m["text"] != "@新人 点一下" || !strings.Contains(string(entities), `"text_mention"`) || len(keys) != 2 {
		t.Fatalf("应 @ 新人并带两行按钮：%v", m)
	}
	data := keys[0].([]any)[0].(map[string]any)["callback_data"].(string)
	if len(data) > 64 {
		t.Fatalf("按钮的内容超过了平台的上限：%s", data)
	}
	press := func(id int, message int) map[string]any {
		t.Helper()
		tg.update("callback_query", map[string]any{"id": "q", "from": map[string]any{"id": id}, "data": data, "message": map[string]any{"message_id": message, "chat": chat}})
		select {
		case v := <-tg.taps:
			return v
		case <-time.After(5 * time.Second):
			t.Fatal("没有回应按钮")
			return nil
		}
	}
	if v := press(5, 1001); v["text"] != "不是给你的" || v["show_alert"] != true {
		t.Errorf("别人点了应只提示他：%v", v)
	}
	tg.quiet() // 按钮还留着
	if v := press(8, 1001); v["text"] != "欢迎" {
		t.Errorf("本人点了应通过：%v", v)
	}
	if m := tg.next(); m["method"] != "editMessageText" || m["text"] != "验证好了" {
		t.Fatalf("应改掉那条消息：%v", m)
	}
	tg.say(group, 1, "", "new_chat_members", []map[string]any{{"id": 9, "first_name": "加V领钱"}})
	tg.say(group, 1, "/do moves")
	if m := tg.next(); m["text"] != "joined telegram:8 \nannounced telegram:9 "+fmt.Sprint(tg.last-1) {
		t.Errorf("成员变化不符：%v", m)
	}
	// 没有管群的权限。
	tg.say(group, 1, "/do ban telegram:5")
	if m := tg.next(); m["text"] != "出错：插件没有 chat.moderate 权限" {
		t.Errorf("没有权限时不能管群：%v", m)
	}
	// 私信发给管理员，按钮照样能点。
	tg.say(group, 1, "/do whisper telegram:1")
	if m := tg.next(); m["chat_id"] != "1" || m["text"] != "有人举报" {
		t.Fatalf("应发到私聊：%v", m)
	}
	tg.next()
	tg.read(func() string {
		tg.refuse["sendMessage"] = "Forbidden: bot can't initiate conversation with a user"
		return ""
	})
	tg.say(group, 1, "/do whisper telegram:5")
	r.eventually("日志里没有崩溃", func() bool { v, err := r.app.Plugins.Get("guard"); return err == nil && v.State == plugin.StateRunning })
}

func TestTelegramPluginReadsWithoutMessageHook(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	tg.members = map[string]string{"5": "member", "7": "administrator"}
	v := r.connect(tg, nil)
	r.guard(sdk.PermissionChatRead, sdk.PermissionEventsChat, sdk.PermissionChatSend)
	menu, err := r.app.Platforms.Menu(t.Context(), r.siteID, v.ID)
	if err != nil || !slices.ContainsFunc(menu, func(c protocol.ChatCommand) bool { return c.Name == "do" }) {
		t.Fatalf("普通插件命令应留在菜单中：%+v %v", menu, err)
	}
	for _, tc := range []struct {
		person int
		want   string
	}{{7, "事件=true 历史=true"}, {5, "事件=false 历史=false"}} {
		tg.say(-1001, tc.person, "大家好")
		if got := tg.next()["text"]; got != tc.want {
			t.Errorf("没有注册消息钩子，发言人 %d：得到 %v，希望 %s", tc.person, got, tc.want)
		}
	}
}

func TestPluginWithoutChatPermission(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	r.connect(tg, nil)
	r.guard()
	tg.say(-1001, 5, "加我领红包")
	tg.quiet()
	tg.say(-1001, 5, "/do me")
	if m := tg.next(); m["text"] != "没有消息" {
		t.Errorf("没有权限时不能交出消息：%v", m)
	}
}
