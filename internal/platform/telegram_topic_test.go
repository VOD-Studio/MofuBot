package platform

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func TestTelegramInaccessibleTopicButton(t *testing.T) {
	answers := make(chan map[string]any, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/botTOK/answerCallbackQuery" {
			t.Errorf("处理不可访问按钮时不该调用 %s", r.URL.Path)
		}
		var answer map[string]any
		_ = json.NewDecoder(r.Body).Decode(&answer)
		answers <- answer
		_, _ = io.WriteString(w, `{"ok":true,"result":true}`)
	}))
	defer server.Close()
	tg := newTelegram(map[string]string{"token": "TOK", "base_url": server.URL})
	var u tgUpdate
	// MaybeInaccessibleMessage 只有群号与旧消息编号，不能知道所属话题。
	if err := json.Unmarshal([]byte(`{"callback_query":{"id":"old","from":{"id":5,"first_name":"Alice"},"data":"p/control/confirm","message":{"date":0,"message_id":42,"chat":{"id":-100,"type":"supergroup","is_forum":true}}}}`), &u); err != nil {
		t.Fatal(err)
	}
	h := host{tap: func(_ context.Context, room, _ string, _ plugin.ChatPerson, _ string) plugin.PressResult {
		t.Errorf("不能把不可访问的话题按钮交给默认话题 %q", room)
		return plugin.PressResult{Toast: "执行了旧按钮"}
	}}
	if err := tg.take(t.Context(), h, u); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-answers:
		if got["callback_query_id"] != "old" || got["text"] != nil {
			t.Errorf("只能确认回执，不能执行按钮：%+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("没有结束不可访问按钮的加载")
	}
}
