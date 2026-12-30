package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/connect"
)

func TestCustomCommandsAndTelegramRichHelp(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	r.connect(tg, nil)

	cmd := connect.CustomCommand{
		Audience:    assistant.Audience{Access: assistant.AccessAll, Rooms: []string{assistant.AnyRoom}},
		Enabled:     true,
		Name:        "download",
		Description: "获取最新下载链接",
		Reply:       "**最新下载**\n> 请按设备选择渠道",
		Buttons: []connect.CommandButton{
			{Text: "正式版", URL: "https://example.com/stable"},
			{Text: "网盘镜像", URL: "https://example.com/mirror"},
		},
		NoPreview: true,
	}
	body, _ := json.Marshal(map[string][]connect.CustomCommand{"commands": {cmd}})
	var out struct{ Settings connect.Settings }
	if code := r.admin("PUT", "connections/commands", body, &out); code != http.StatusOK || len(out.Settings.Commands) != 1 || out.Settings.Commands[0].Name != "download" {
		t.Fatalf("保存自定义指令失败：%d %+v", code, out.Settings.Commands)
	}

	// 保存后 Telegram 菜单应自动刷新包含 /download。
	menu := func(name string) string { return tg.read(func() string { return tg.menus[name] }) }
	r.eventually("自定义指令同步到菜单", func() bool {
		return strings.Contains(menu("all_group_chats"), `"command":"download"`)
	})

	// 在 Telegram 群里触发 /download，应带富文本 entities、链接按钮且关闭链接预览。
	tg.say(-100, 5, "/download", "entities", []map[string]any{{"type": "bot_command", "offset": 0, "length": len("/download")}})
	m := tg.next()
	if got := fmt.Sprint(m["text"]); got != "最新下载\n请按设备选择渠道" {
		t.Fatalf("自定义指令文本不符：%q", got)
	}
	entities, _ := json.Marshal(m["entities"])
	if !strings.Contains(string(entities), `"type":"bold"`) || !strings.Contains(string(entities), `"type":"blockquote"`) {
		t.Fatalf("应包含加粗与引用块标记：%s", entities)
	}
	markup, _ := json.Marshal(m["reply_markup"])
	if !strings.Contains(string(markup), `"text":"正式版"`) || !strings.Contains(string(markup), `"url":"https://example.com/mirror"`) {
		t.Fatalf("应附带链接按钮：%s", markup)
	}
	preview, _ := json.Marshal(m["link_preview_options"])
	if !strings.Contains(string(preview), `"is_disabled":true`) {
		t.Fatalf("应关闭链接预览：%s", preview)
	}

	// 在 Telegram 群里触发 /help，应按分组渲染为富文本引用块且不包含裸反引号。
	tg.say(-100, 5, "/help@Mofu_bot", "entities", []map[string]any{{"type": "bot_command", "offset": 0, "length": len("/help@Mofu_bot")}})
	helpMsg := tg.next()
	helpText := fmt.Sprint(helpMsg["text"])
	if strings.Contains(helpText, "`/") || !strings.Contains(helpText, "自定义指令") || !strings.Contains(helpText, "/download · 获取最新下载链接") {
		t.Fatalf("Telegram /help 排版不对：%q", helpText)
	}
	helpEntities, _ := json.Marshal(helpMsg["entities"])
	if !strings.Contains(string(helpEntities), `"type":"bold"`) || !strings.Contains(string(helpEntities), `"blockquote"`) {
		t.Fatalf("Telegram /help 应使用加粗和引用块：%s", helpEntities)
	}
}

func TestCustomCommandsInWidgetAndRoom(t *testing.T) {
	r := newChatRoom(t)
	cmd := connect.CustomCommand{
		Audience:    assistant.Audience{Access: assistant.AccessAll, Rooms: []string{r.siteID + "/" + r.room.ID}},
		Enabled:     true,
		Name:        "download",
		Description: "获取最新下载链接",
		Reply:       "**最新下载**\n> 请按设备选择渠道",
		Buttons: []connect.CommandButton{
			{Text: "正式版", URL: "https://example.com/stable"},
			{Text: "网盘镜像", URL: "https://example.com/mirror"},
		},
		NoPreview: true,
	}
	body, _ := json.Marshal(map[string][]connect.CustomCommand{"commands": {cmd}})
	if code := r.admin("PUT", "connections/commands", body, nil); code != http.StatusOK {
		t.Fatalf("保存自定义指令失败：%d", code)
	}
	// 在网页聊天窗口触发 /download，应降级为 Markdown 链接。
	alice := r.user("alice")
	got := last(t, alice.say("", "/download", nil), assistant.EventDone).Text
	if !strings.Contains(got, "**最新下载**") || !strings.Contains(got, "[正式版](https://example.com/stable)") {
		t.Fatalf("网页聊天窗口应正常返回自定义指令及链接：%s", got)
	}
	// 在允许的聊天室触发 /download，应附带 Markdown 链接。
	r.say("小明", "/download", nil)
	if m := r.next(); !strings.Contains(m.Text, "**最新下载**") || !strings.Contains(m.Text, "[网盘镜像](https://example.com/mirror)") {
		t.Fatalf("网站聊天室应返回自定义指令及链接：%+v", m)
	}
	// 在群里发 /help 应包含「自定义指令」分组。
	r.say("小明", "@Mofu /help", mention)
	if m := r.next(); !strings.Contains(m.Text, "**自定义指令**") || !strings.Contains(m.Text, "/download · 获取最新下载链接") {
		t.Fatalf("群里 /help 应包含自定义指令分组：%+v", m)
	}
}
