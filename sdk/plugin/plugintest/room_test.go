package plugintest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/plugintest"
)

func TestRoom(t *testing.T) {
	var host *plugin.Host
	p := &plugin.Plugin{
		Init: func(_ context.Context, h *plugin.Host, _ plugin.InitializeParams) error { host = h; return nil },
		Message: func(ctx context.Context, p plugin.MessageParams) (plugin.MessageResult, error) {
			m := p.Message
			return plugin.MessageResult{Handled: true}, host.ChatModerate(ctx, plugin.ChatModerateParams{Room: m.Room, Action: plugin.ModerateMute, Person: m.Sender.ID})
		},
		Member: func(ctx context.Context, p plugin.MemberParams) error {
			_, err := host.ChatSend(ctx, plugin.ChatSendParams{Room: p.Room, Text: "点一下", Buttons: [][]plugin.ChatButton{{{Text: "好", Data: p.Person.ID}}}})
			return err
		},
		Press: func(ctx context.Context, p plugin.PressParams) (plugin.PressResult, error) {
			return plugin.PressResult{Toast: p.Data}, host.ChatEdit(ctx, plugin.ChatEditParams{Room: p.Room, MessageID: p.MessageID, Text: "好了"})
		},
	}
	room := plugintest.NewRoom(t)
	room.Managers = []plugin.ChatPerson{{ID: "telegram:1", Manage: true}}
	s := plugintest.Start(t, p, plugintest.Options{Host: room.Host})
	if out, err := s.Message(t.Context(), room, plugin.ChatMessage{ID: "1", Sender: plugin.ChatPerson{ID: "telegram:5"}, Text: "你好"}); err != nil || !out.Handled || len(room.Actions()) != 1 {
		t.Fatalf("应禁言：%+v %v %v", out, room.Actions(), err)
	}
	if _, err := s.Message(t.Context(), room, plugin.ChatMessage{ID: "2", Sender: plugin.ChatPerson{ID: "telegram:1"}}); err == nil {
		t.Error("处罚管理员应被拒绝")
	}
	if err := host.ChatModerate(t.Context(), plugin.ChatModerateParams{Room: room.RoomRef, Action: plugin.ModerateBan, Person: "telegram:1"}); !errors.Is(err, plugin.ErrRefused) {
		t.Errorf("应认得出被拒绝：%v", err)
	}
	if err := s.Member(t.Context(), room, plugin.MemberParams{Change: plugin.MemberJoined, Person: plugin.ChatPerson{ID: "telegram:8"}}); err != nil {
		t.Fatal(err)
	}
	post := room.Posts()[0]
	if out, err := s.Press(t.Context(), room, post.MessageID, plugin.ChatPerson{ID: "telegram:8"}, post.Buttons[0][0].Data); err != nil || out.Toast != "telegram:8" || room.Posts()[0].Text != "好了" || room.Posts()[0].Buttons != nil {
		t.Fatalf("按钮不符：%+v %v %+v", out, err, room.Posts())
	}
	list, err := host.ChatMessages(t.Context(), plugin.ChatMessagesParams{Room: room.RoomRef, Sender: "telegram:5"})
	if err != nil || len(list) != 1 || list[0].Text != "你好" {
		t.Errorf("应查到说过的话：%v %v", list, err)
	}
}
