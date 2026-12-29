package app

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/platform"
	"github.com/VOD-Studio/mofubot/protocol"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

func TestTelegramSafety(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	tg.members = map[string]string{"5": "member", "7": "administrator"}
	v := r.connect(tg, nil)
	ctx, s := t.Context(), r.app.Platforms
	room := sdk.RoomRef{SiteID: r.siteID, RoomID: "platform:" + v.ID + ":-1001"}
	path := "sites/" + r.siteID + "/platforms/" + v.ID
	set := func(on bool) {
		t.Helper()
		if code := r.admin("PUT", path+"/pause", fmt.Appendf(nil, `{"on":%t}`, on), nil); code != 200 || r.status(v.ID).Paused != on || s.Reach(room.RoomID).Online == on {
			t.Fatalf("暂停=%t，状态不符：%d", on, code)
		}
	}
	punish := func(action string) error {
		return s.Punish(ctx, sdk.ChatModerateParams{Room: room, Person: "telegram:5", Action: action})
	}
	set(true)
	if err := s.PauseTelegram(ctx, "other", v.ID, false); err == nil {
		t.Fatal("不能从另一个网站解除暂停")
	}
	if code := r.admin("PUT", path+"/pause", []byte(`{}`), nil); code != 400 {
		t.Fatalf("缺少状态不应解除暂停：%d", code)
	}
	old := v.Account
	old.Name = "新名称"
	if _, _, err := s.Save(ctx, r.siteID, old); err != nil || !r.status(v.ID).Paused {
		t.Fatalf("旧表单不应解除暂停：%v", err)
	}
	for _, action := range []string{sdk.ModerateBan, sdk.ModerateKick, sdk.ModerateMute} {
		if err := punish(action); !errors.Is(err, platform.ErrRefused) {
			t.Fatalf("暂停期间不应允许 %s：%v", action, err)
		}
	}
	if _, err := s.Say(ctx, sdk.ChatSendParams{Room: room, Text: "不能发送"}); !errors.Is(err, platform.ErrRefused) {
		t.Fatalf("插件不能发送：%v", err)
	}
	if err := s.Send(ctx, r.siteID, protocol.ChatOutgoing{RoomID: room.RoomID, Text: "不能回话"}); !errors.Is(err, platform.ErrRefused) {
		t.Fatalf("不能回话：%v", err)
	}
	tg.say(5, 5, "/help")
	tg.update("my_chat_member", map[string]any{
		"chat":            map[string]any{"id": -1001, "type": "supergroup"},
		"old_chat_member": map[string]any{"status": "administrator"},
		"new_chat_member": map[string]any{"status": "member"},
	})
	r.eventually("暂停时仍接收群管理权变更", func() bool {
		alerts := r.status(v.ID).Alerts
		return len(alerts) == 1 && alerts[0].Kind == "permission" && alerts[0].Method == "my_chat_member"
	})
	if err := punish(sdk.ModerateUnban); err != nil {
		t.Fatal(err)
	}
	if m := tg.next(); m["method"] != "unbanChatMember" || m["only_if_banned"] != true {
		t.Fatalf("解封不能成为踢人：%v", m)
	}
	if err := punish(sdk.ModerateUnmute); err != nil {
		t.Fatal(err)
	}
	if m := tg.next(); m["permissions"].(map[string]any)["can_send_messages"] != true {
		t.Fatalf("应能解除禁言：%v", m)
	}
	set(false)
	if err := punish(sdk.ModerateMute); err != nil {
		t.Fatal(err)
	}
	if m := tg.next(); m["method"] != "restrictChatMember" || m["permissions"].(map[string]any)["can_send_messages"] != false {
		t.Fatalf("恢复后应只执行新动作：%v", m)
	}
	tg.quiet()
	tg.read(func() string {
		tg.refuse["banChatMember"] = "Bad Request: not enough rights; 1:secret 私聊内容"
		return ""
	})
	for range 2 {
		if err := punish(sdk.ModerateBan); !errors.Is(err, platform.ErrRefused) || strings.Contains(err.Error(), "secret") {
			t.Fatalf("未脱敏的失败：%v", err)
		}
	}
	a := r.status(v.ID).Alerts[0]
	if a.Hits != 3 || a.Method != "banChatMember" || a.Seen || a.Detail != "not enough rights" {
		t.Fatalf("应合并同类告警并只保留标准短语：%+v", a)
	}
	if s.ReadAlert(ctx, "other", v.ID, a.Kind, a.Hits) == nil || s.ReadAlert(ctx, r.siteID, v.ID, a.Kind, 1) == nil || r.status(v.ID).Alerts[0].Seen {
		t.Fatal("跨站或过期的确认不能隐藏新告警")
	}
	if code := r.admin("PUT", path+"/alerts/permission/seen", []byte(`{"hits":3}`), nil); code != 200 || !r.status(v.ID).Alerts[0].Seen {
		t.Fatalf("管理后台未能确认告警：%d", code)
	}
	if err := punish(sdk.ModerateBan); err == nil || r.status(v.ID).Alerts[0].Seen {
		t.Fatal("同类问题再次发生时应恢复未读")
	}
}
