package platform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func TestTelegramAlerts(t *testing.T) {
	for _, c := range []struct {
		status     int
		body, kind string
	}{
		{401, `{"description":"Unauthorized"}`, "authorization"},
		{404, `{"description":"Not Found"}`, "connection"},
		{403, `{"description":"Forbidden: bot was blocked by the user"}`, "recipient"},
		{403, `{"description":"Forbidden: bot was kicked from a supergroup"}`, "permission"},
		{403, `{"description":"Forbidden: private-message"}`, "refused"},
		{409, `{"description":"Conflict: multiple pollers"}`, "conflict"},
		{429, `{"description":"Too Many Requests","parameters":{"retry_after":60}}`, "rate"},
		{200, `{"error_code":401,"description":"secret"}`, "authorization"},
		{400, `{"description":"Bad Request: token=secret private-message https://example.invalid/bot123:secret"}`, "request"},
		{502, `<html>private-message https://example.invalid/bot123:secret</html>`, "connection"},
		{502, `{"ok":true,"result":true}`, "connection"},
		{200, `{"ok":true,"result":"private-message"}`, "connection"},
	} {
		t.Run(fmt.Sprintf("%d-%s", c.status, c.kind), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			}))
			defer srv.Close()
			tg := newTelegram(map[string]string{"base_url": srv.URL, "token": "123:secret"})
			var a Alert
			tg.notify = func(_ context.Context, issue Alert) { a = issue }
			var done bool
			err := tg.call(t.Context(), "sendMessage", map[string]string{"text": "private-message"}, &done)
			if err == nil || a.Method != "sendMessage" || a.Kind != c.kind {
				t.Fatalf("未按原因区分错误：%v %+v", err, a)
			}
			for _, sensitive := range []string{"secret", "private-message", "example.invalid"} {
				if strings.Contains(fmt.Sprint(err, a), sensitive) {
					t.Fatal("泄露了响应原文")
				}
			}
		})
	}
}

func TestTelegramFirstPollFailureStaysOffline(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /botTOK/getMe", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"result":{"id":1,"username":"mofu_bot"}}`))
	})
	mux.HandleFunc("POST /botTOK/deleteWebhook", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
	})
	mux.HandleFunc("POST /botTOK/getUpdates", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"description":"Conflict: multiple pollers"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	tg := newTelegram(map[string]string{"base_url": srv.URL, "token": "TOK"})
	box := newInbox()
	var alert Alert
	tg.notify = func(_ context.Context, a Alert) { alert = a }
	if err := tg.run(t.Context(), box.host()); err == nil || alert.Kind != "conflict" || len(box.ready) != 0 {
		t.Fatalf("首次取消息冲突不能上报在线：%v %+v 在线通知数 %d", err, alert, len(box.ready))
	}
}

func TestTelegramPausedRetry(t *testing.T) {
	tg := newTelegram(nil)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"description":"Retry"}`))
	}))
	defer srv.Close()
	tg.base = srv.URL
	tg.notify = func(_ context.Context, _ Alert) { calls++; tg.paused.Store(true) }
	var done bool
	if err := tg.call(t.Context(), "sendMessage", nil, &done); !errors.Is(err, ErrRefused) || calls != 1 {
		t.Fatalf("暂停后重试仍然发出：%d %v", calls, err)
	}
	for _, method := range []string{"unbanChatMember", "banChatSenderChat", "deleteMessage", "deleteMessages", "editMessageText", "sendVoice", "sendChatAction"} {
		if err := tg.call(t.Context(), method, nil, &done); !errors.Is(err, ErrRefused) || calls != 1 {
			t.Fatalf("没有拦截 %s：%v", method, err)
		}
	}
}

func TestTelegramMemberAudit(t *testing.T) {
	tg := newTelegram(nil)
	tg.me.ID = 7
	for _, c := range []struct{ old, next, want string }{
		{"member", "restricted", plugin.MemberRestricted},
		{"restricted", "member", plugin.MemberUnrestricted},
		{"member", "kicked", plugin.MemberBanned},
		{"kicked", "left", plugin.MemberUnbanned},
		{"member", "left", plugin.MemberLeft},
		{"left", "member", plugin.MemberJoined},
		{"member", "administrator", plugin.MemberChanged},
		{"restricted", "administrator", plugin.MemberChanged},
		{"administrator", "restricted", plugin.MemberChanged},
	} {
		var got plugin.MemberParams
		tg.moved(t.Context(), host{moved: func(_ context.Context, _ string, p plugin.MemberParams) { got = p }}, &tgMove{
			Chat: tgChat{ID: -1001, Type: "supergroup"}, From: tgUser{ID: 7}, Old: tgMember{Status: c.old, Member: true}, New: tgMember{Status: c.next, Member: true, User: tgUser{ID: 5}},
		})
		if got.Change != c.want || !got.By.Self || got.Person.Self || got.Person.ID != "5" {
			t.Fatalf("%s → %s：%+v", c.old, c.next, got)
		}
	}
}
