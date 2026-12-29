package app

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/chat"
	"github.com/VOD-Studio/mofubot/protocol"
)

func TestRoomCadenceBlocksModelsButNotRequests(t *testing.T) {
	r := newChatRoom(t)
	path := "sites/" + r.siteID + "/rooms"
	put := func(in, out any) int {
		t.Helper()
		body, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		return r.admin("PUT", path, body, out)
	}
	automated := func(m *protocol.ChatMessage) { m.Sender.Automated = true }
	r.say("登记机器人", "登记群聊", automated)
	now := time.Now().UTC()
	hours := &chat.QuietHours{From: now.Add(-time.Hour).Format("15:04"), To: now.Add(time.Hour).Format("15:04"), Timezone: "UTC"}
	in := chat.Room{ID: r.room.ID, Listen: true, Learn: true, Remember: true, Announce: true,
		Frequency: new(0.1), Cadence: &chat.RoomCadence{MinIntervalMinutes: 15, QuietHours: hours}}
	if code := put(in, nil); code != http.StatusOK {
		t.Fatalf("保存群设置：HTTP %d", code)
	}
	legacy := map[string]any{"id": r.room.ID, "listen": true, "learn": false, "remember": true, "announce": true, "frequency": 0.7}
	var room chat.Room
	if code := put(legacy, &room); code != http.StatusOK || room.Cadence == nil ||
		room.Cadence.MinIntervalMinutes != 15 || room.Cadence.QuietHours == nil || *room.Cadence.QuietHours != *hours ||
		room.Frequency == nil || *room.Frequency != 0.7 || room.Learn || !room.Remember || !room.Announce {
		t.Fatalf("旧请求应仍能更新原设置且保留节奏：HTTP %d，%+v", code, room)
	}
	for _, bad := range []chat.RoomCadence{
		{MinIntervalMinutes: -1}, {MinIntervalMinutes: 1441},
		{QuietHours: &chat.QuietHours{From: "24:01", To: "07:00", Timezone: "UTC"}},
		{QuietHours: &chat.QuietHours{From: "07:00", To: "07:00", Timezone: "UTC"}},
		{QuietHours: &chat.QuietHours{From: "22:00", To: "07:00", Timezone: "Local"}},
		{QuietHours: &chat.QuietHours{From: "22:00", To: "07:00", Timezone: "Asia/Unknown"}},
	} {
		in.Cadence = &bad
		if code := put(in, nil); code != http.StatusBadRequest {
			t.Fatalf("无效设置被接受：HTTP %d，%+v", code, bad)
		}
	}
	r.model.reply("没有人点名叫你", `{"action":"reply","message":2}`)
	r.say("小明", "大家吃饭了吗", nil)
	if reason, err := r.app.Chat.DeliverProactive(t.Context(), r.site, r.room.ID, "in_character", "定时问候", now); err != nil || reason != "quiet_hours" {
		t.Fatalf("定时问候应报告免打扰：%q %v", reason, err)
	}
	r.quiet()
	if r.model.count() != 0 || r.model.heard("没有人点名叫你") != "" {
		t.Fatal("应在发言和接话判定模型之前抑制")
	}
	r.say("小明", "/wake", mention)
	if m := r.next(); m.Text != "我回来了" {
		t.Fatalf("显式命令不该被免打扰限制：%+v", m)
	}
	r.model.script(reply{text: "在呢"}, reply{text: "私聊也听得到"})
	r.say("小明", "在吗", mention)
	if m := r.next(); m.Text != "在呢" {
		t.Fatalf("点名不该被免打扰限制：%+v", m)
	}
	r.room = protocol.ChatRoom{ID: "dm", Direct: true}
	r.say("小明", "在吗", nil)
	if m := r.next(); m.Text != "私聊也听得到" {
		t.Fatalf("私聊不该被隔壁群的免打扰限制：%+v", m)
	}
}

func TestRoomCadenceSerializesActivePathsPerRoom(t *testing.T) {
	r := newChatRoom(t)
	roomID := r.room.ID
	r.say("登记机器人", "登记群聊", func(m *protocol.ChatMessage) { m.Sender.Automated = true })
	if _, err := r.app.Chat.SaveRoom(t.Context(), r.siteID, chat.Room{ID: roomID, Listen: true, Cadence: &chat.RoomCadence{MinIntervalMinutes: 10}}); err != nil {
		t.Fatal(err)
	}
	r.model.reply("没有人点名叫你", `{"action":"reply","message":2}`)
	r.model.script(reply{text: "这里先接一句"})
	entered, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	r.model.mu.Lock()
	r.model.during = func() { close(entered); <-release }
	r.model.mu.Unlock()
	r.say("小明", "今天去了公园", nil)
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("没有开始考虑接话")
	}
	send := func(id, want string) {
		t.Helper()
		if reason, err := r.app.Chat.DeliverProactive(t.Context(), r.site, id, "literal", "定时内容", time.Now()); err != nil || reason != want {
			t.Fatalf("群 %s 定时消息：%q %v，期望 %q", id, reason, err, want)
		}
	}
	send(roomID, "room_cooldown")
	r.room = protocol.ChatRoom{ID: "r2"}
	r.say("登记机器人", "登记另一个群", func(m *protocol.ChatMessage) { m.Sender.Automated = true })
	if _, err := r.app.Chat.SaveRoom(t.Context(), r.siteID, chat.Room{ID: r.room.ID, Listen: true, Cadence: &chat.RoomCadence{MinIntervalMinutes: 10}}); err != nil {
		t.Fatal(err)
	}
	send(r.room.ID, "")
	if m := r.next(); m.RoomID != r.room.ID || m.Text != "定时内容" {
		t.Fatalf("另一个群不应被拦住：%+v", m)
	}
	seen := r.model.heard("没有人点名叫你")
	r.say("小红", "这个群刚刚收到定时通知", nil)
	r.quiet()
	if r.model.heard("没有人点名叫你") != seen {
		t.Fatal("定时消息之后的旁听也应共享间隔")
	}
	unblock()
	if m := r.next(); m.RoomID != roomID || m.Text != "这里先接一句" {
		t.Fatalf("先取得发言机会的群接话应能发出：%+v", m)
	}
	r.app.Chat.Wait(t.Context())
	send(roomID, "room_cooldown")
	r.room = protocol.ChatRoom{ID: roomID}
	r.model.script(reply{text: "现在也可以回答"})
	r.say("小明", "听得见吗", mention)
	if m := r.next(); m.Text != "现在也可以回答" {
		t.Fatalf("间隔内也应能回应明确请求：%+v", m)
	}
}
