package app

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/chat"
	"github.com/VOD-Studio/mofubot/internal/platform"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func TestTelegramForumTopics(t *testing.T) {
	r, tg := withPlatforms(t), newFakeTelegram(t)
	taps := make(chan plugin.PressParams, 2)
	r.app.Platforms.Tap = func(_ context.Context, p plugin.PressParams) plugin.PressResult {
		taps <- p
		return plugin.PressResult{Toast: "来自当前话题"}
	}
	v := r.connect(tg, nil)
	r.eventually("Telegram 开始收新消息", func() bool {
		return tg.read(func() string { return tg.menus["all_group_chats"] }) != ""
	})
	groupChat := map[string]any{"id": -100, "type": "supergroup", "title": "植物群", "is_forum": true}
	topic := func(thread int, text string, extra ...any) {
		tg.say(-100, 5, text, append([]any{"chat", groupChat, "message_thread_id", thread, "is_topic_message", true}, extra...)...)
	}
	base := chat.ExternalPrefix + v.ID + ":-100"
	ref := func(suffix string) plugin.RoomRef { return plugin.RoomRef{SiteID: r.siteID, RoomID: base + suffix} }
	history := func(room plugin.RoomRef) []plugin.ChatMessage {
		t.Helper()
		msgs, err := r.app.Chat.History(t.Context(), plugin.ChatMessagesParams{Room: room})
		if err != nil {
			t.Fatal(err)
		}
		return msgs
	}
	bot := map[string]any{"id": 7, "is_bot": true, "first_name": "Mofu"}
	tg.say(-100, 5, "默认话题的薄荷", "chat", groupChat)
	topic(1, "默认话题的迷迭香")
	// 只从回复中的创建消息见到旧标题：它不是当前发言者真正回复的消息。
	topic(43, "本话题的樱桃", "reply_to_message", map[string]any{"chat": groupChat, "message_id": 43, "from": bot, "forum_topic_created": map[string]any{"name": "种植"}})
	topic(48, "另一个话题的玫瑰", "document", map[string]any{"file_id": "report", "file_name": "report.txt", "mime_type": "text/plain"})
	topic(48, "玫瑰的照片", "photo", []map[string]any{{"file_id": "small", "width": 16, "height": 16}, {"file_id": "large", "width": 320, "height": 320}})
	r.eventually("默认话题与两个普通话题分别存档", func() bool {
		return len(history(ref(""))) == 2 && len(history(ref("/43"))) == 1 && len(history(ref("/48"))) == 2
	})
	first, other := history(ref("/43"))[0], history(ref("/48"))[0]
	if first.RoomName != "植物群 · 种植" || first.GroupID != base || first.ReplyTo != "" || other.GroupID != base || len(other.Attachments) != 1 {
		t.Fatalf("话题标题、创建消息或附件归属不正确：first=%+v other=%+v", first, other)
	}
	topic(43, "", "forum_topic_edited", map[string]any{"name": "阳台种植"})
	r.eventually("话题改名，不把服务消息存作对话", func() bool {
		msgs := history(ref("/43"))
		return len(msgs) == 1 && msgs[0].RoomName == "植物群 · 阳台种植"
	})
	// 不能用一个合法的话题 RoomRef 下载另一个话题的文件，也不能回复别的话题的消息。
	for _, file := range []string{"report", "small"} {
		var out bytes.Buffer
		if err := r.app.Platforms.Media(t.Context(), ref("/43"), file, &out); !errors.Is(err, platform.ErrRefused) || out.Len() != 0 {
			t.Fatalf("跨话题取文件或缩略图 %s：bytes=%q err=%v", file, out.String(), err)
		}
		if err := r.app.Platforms.Media(t.Context(), ref("/48"), file, &out); err != nil || out.String() != "内容" {
			t.Fatalf("原话题不能取文件或缩略图 %s：bytes=%q err=%v", file, out.String(), err)
		}
	}
	if _, err := r.app.Platforms.Say(t.Context(), plugin.ChatSendParams{Room: ref("/43"), Text: "不要发", ReplyTo: other.ID}); !errors.Is(err, platform.ErrRefused) {
		t.Fatalf("跨话题回复未拒绝：%v", err)
	}
	// 点名时只读当前话题；引用外部话题的机器人消息不会让这个话题自动接话。
	topic(43, "别人发来的回复", "external_reply", map[string]any{"chat": groupChat, "message_id": other.ID}, "quote", map[string]any{"text": "这里只引用字面"})
	r.eventually("外部引用已保存但不关联其它话题", func() bool {
		msgs := history(ref("/43"))
		return len(msgs) == 2 && msgs[1].ReplyTo == "" && msgs[1].Quote == "这里只引用字面"
	})
	r.model.script(reply{text: "我看到樱桃了"})
	mention := []map[string]any{{"type": "mention", "offset": 0, "length": 9}}
	topic(43, "@mofu_bot 刚聊了什么", "entities", mention)
	msg := tg.next()
	if msg["method"] != "sendMessage" || msg["message_thread_id"] != "43" || msg["text"] != "我看到樱桃了" {
		t.Fatalf("机器人把回复发到了错误的话题：%+v", msg)
	}
	if prompt := r.model.lastMessages(); !strings.Contains(prompt, "樱桃") || strings.Contains(prompt, "玫瑰") || strings.Contains(prompt, "薄荷") || strings.Contains(prompt, "迷迭香") {
		t.Fatalf("对话上下文串到了别的话题：%s", prompt)
	}
	// 话题内回复自己的消息能触发回应；普通群里的 thread ID 必须按普通回复处理。
	r.model.script(reply{text: "是我说的"})
	topic(43, "真的是你吗", "reply_to_message", map[string]any{"chat": groupChat, "message_id": 1001, "message_thread_id": 43, "is_topic_message": true, "from": bot})
	if msg := tg.next(); msg["message_thread_id"] != "43" || msg["text"] != "是我说的" {
		t.Fatalf("话题内回复没找对对话：%+v", msg)
	}
	tg.say(-200, 5, "普通超级群的回复", "message_thread_id", 55, "reply_to_message", map[string]any{"message_id": 55, "from": map[string]any{"id": 5}})
	ordinary := plugin.RoomRef{SiteID: r.siteID, RoomID: chat.ExternalPrefix + v.ID + ":-200"}
	r.eventually("普通回复不被误当成话题", func() bool {
		msgs := history(ordinary)
		return len(msgs) == 1 && msgs[0].ReplyTo == "55"
	})
	// 插件按钮点回来得到同一个话题以及用于群级管理的真实群号。
	posted, err := r.app.Platforms.Say(t.Context(), plugin.ChatSendParams{Room: ref("/43"), Text: "一张卡片", ReplyTo: first.ID,
		Buttons: [][]plugin.ChatButton{{{Text: "查看", Data: "p/test/open"}}}})
	if err != nil {
		t.Fatal(err)
	}
	card := tg.next()
	replyTo, _ := strconv.ParseFloat(first.ID, 64)
	if params, ok := card["reply_parameters"].(map[string]any); card["message_thread_id"] != "43" || !ok || params["message_id"] != replyTo {
		t.Fatalf("按钮消息没有保留话题或回复：%+v", card)
	}
	postedID, _ := strconv.ParseInt(posted.MessageID, 10, 64)
	tg.update("callback_query", map[string]any{"id": "topic", "from": map[string]any{"id": 5}, "data": tg.buttons(card)[0]["callback_data"],
		"message": map[string]any{"message_id": postedID, "date": 1767225600, "chat": groupChat, "message_thread_id": 43, "is_topic_message": true}})
	r.eventually("按钮收到平台回执", func() bool { return len(tg.taps) == 1 })
	select {
	case p := <-taps:
		if p.Room != ref("/43") || p.GroupID != base || p.MessageID != posted.MessageID || p.Data != "test/open" {
			t.Fatalf("按钮回调上下文不符：%+v", p)
		}
	default:
		t.Fatal("没有收到话题按钮")
	}
	// 发送默认话题不附带 Telegram 会拒绝的 General thread ID。
	if _, err := r.app.Platforms.Say(t.Context(), plugin.ChatSendParams{Room: ref(""), Text: "默认话题"}); err != nil {
		t.Fatal(err)
	}
	if msg := tg.next(); msg["message_thread_id"] != nil || msg["text"] != "默认话题" {
		t.Fatalf("默认话题发送了错误的 thread：%+v", msg)
	}
}
