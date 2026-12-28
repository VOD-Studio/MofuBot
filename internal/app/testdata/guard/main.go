// 测试用插件，用来检查看消息、按钮和管群。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func main() {
	var (
		host  *plugin.Host
		mu    sync.Mutex
		seen  []plugin.ChatMessage
		moves []string
	)
	say := func(ctx context.Context, room plugin.RoomRef, v any) {
		text, ok := v.(string)
		style := plugin.ChatStyle{Markdown: ok, NoPreview: true}
		if !ok {
			raw, _ := json.Marshal(v)
			text = string(raw)
		}
		if _, err := host.ChatSend(ctx, plugin.ChatSendParams{Room: room, Text: text, ChatStyle: style}); err != nil {
			fmt.Fprintln(os.Stderr, "没有发出去", err)
		}
	}
	kind := func(err error) string {
		switch {
		case err == nil:
			return "好了"
		case errors.Is(err, plugin.ErrRefused):
			return "被拒绝：" + err.Error()
		case errors.Is(err, plugin.ErrUnsupported):
			return "做不了：" + err.Error()
		}
		return "出错：" + err.Error()
	}
	guard := &plugin.Plugin{
		Message: func(ctx context.Context, p plugin.MessageParams) (plugin.MessageResult, error) {
			m := p.Message
			mu.Lock()
			seen = append(seen, m)
			mu.Unlock()
			if strings.Contains(m.Text, "加我领红包") {
				err := host.ChatModerate(ctx, plugin.ChatModerateParams{Room: m.Room, Action: plugin.ModerateDelete, MessageIDs: []string{m.ID}})
				return plugin.MessageResult{Handled: err == nil}, err
			}
			return plugin.MessageResult{}, nil
		},
		Member: func(ctx context.Context, p plugin.MemberParams) error {
			mu.Lock()
			moves = append(moves, p.Change+" "+p.Person.ID+" "+p.MessageID)
			mu.Unlock()
			if p.Change != plugin.MemberJoined {
				return nil
			}
			_, err := host.ChatSend(ctx, plugin.ChatSendParams{Room: p.Room, Text: "<@" + p.Person.ID + "> 点一下", Mentions: []plugin.ChatPerson{p.Person},
				Buttons: [][]plugin.ChatButton{{{Text: "我是人", Data: "ok:" + p.Person.ID}}, {{Text: "群规", URL: "https://example.com/rules"}}}})
			return err
		},
		Press: func(ctx context.Context, p plugin.PressParams) (plugin.PressResult, error) {
			if p.Data != "ok:"+p.Person.ID {
				return plugin.PressResult{Toast: "不是给你的", Alert: true}, nil
			}
			return plugin.PressResult{Toast: "欢迎"}, host.ChatEdit(ctx, plugin.ChatEditParams{Room: p.Room, MessageID: p.MessageID, Text: "验证好了"})
		},
		Tools: []plugin.Tool{{ToolInfo: plugin.ToolInfo{Name: "who", Title: "谁在说话", Description: "看是谁在说话", ReadOnly: true}, Run: func(ctx context.Context, _ json.RawMessage, s plugin.Scope) (plugin.Result, error) {
			m := s.Message
			if m == nil {
				return plugin.Result{Text: "没有消息"}, nil
			}
			say(ctx, m.Room, "**"+plugin.EscapeChat("*"+m.Sender.ID)+"** 管理="+fmt.Sprint(m.Sender.Manage))
			return plugin.Result{Text: "看过了"}, nil
		}}},
		Commands: []plugin.Command{{CommandInfo: plugin.CommandInfo{Name: "do", Description: "do"}, Run: func(ctx context.Context, args string, s plugin.Scope) (plugin.Result, error) {
			m := s.Message
			if m == nil {
				return plugin.Result{Text: "没有消息"}, nil
			}
			action, rest, _ := strings.Cut(args, " ")
			switch action {
			case "me":
				return plugin.Result{Text: fmt.Sprintf("%s %s 管理=%v 回复=%s", m.Sender.ID, m.Sender.Username, m.Sender.Manage, m.ReplyTo)}, nil
			case "seen":
				mu.Lock()
				defer mu.Unlock()
				say(ctx, m.Room, seen)
				return plugin.Result{}, nil
			case "moves":
				mu.Lock()
				defer mu.Unlock()
				return plugin.Result{Text: strings.Join(moves, "\n")}, nil
			case "history":
				list, err := host.ChatMessages(ctx, plugin.ChatMessagesParams{Room: m.Room, Before: m.ID, Album: rest})
				if err == nil {
					say(ctx, m.Room, list)
				}
				return plugin.Result{}, err
			case "rooms":
				list, err := host.ChatRooms(ctx, plugin.ChatRoomsParams{Room: &m.Room, Rights: true})
				if err == nil {
					say(ctx, m.Room, list)
				}
				return plugin.Result{}, err
			case "managers":
				list, err := host.ChatPeople(ctx, plugin.ChatPeopleParams{Room: m.Room})
				return plugin.Result{Text: fmt.Sprint(list)}, err
			case "media":
				f, err := host.ChatMedia(ctx, plugin.ChatMediaParams{Room: m.Room, Ref: rest, Name: "视频.mp4"})
				if err != nil {
					return plugin.Result{Text: kind(err)}, nil
				}
				raw, err := os.ReadFile(f.Path)
				return plugin.Result{Text: fmt.Sprintf("%s %d %s", f.Name, f.Size, raw)}, err
			case "whisper":
				_, err := host.ChatSend(ctx, plugin.ChatSendParams{Room: m.Room, Person: rest, Text: "有人举报", Buttons: [][]plugin.ChatButton{{{Text: "封禁", Data: "ban"}}}})
				return plugin.Result{Text: kind(err)}, nil
			case "delete":
				where, id, _ := strings.Cut(rest, " ")
				room := m.Room
				if where != "here" {
					room.RoomID = strings.TrimSuffix(room.RoomID, "-1001") + where
				}
				return plugin.Result{Text: kind(host.ChatModerate(ctx, plugin.ChatModerateParams{Room: room, Action: plugin.ModerateDelete, MessageIDs: []string{id}}))}, nil
			case "erase":
				return plugin.Result{Text: kind(host.ChatDelete(ctx, plugin.ChatDeleteParams{Room: m.Room, MessageIDs: []string{rest}}))}, nil
			}
			return plugin.Result{Text: kind(host.ChatModerate(ctx, plugin.ChatModerateParams{Room: m.Room, Action: action, Person: rest, Seconds: 5}))}, nil
		}}},
	}
	guard.Init = func(_ context.Context, h *plugin.Host, in plugin.InitializeParams) error {
		host = h
		if slices.Contains(in.Granted, plugin.PermissionEventsChat) {
			guard.Message = nil
			guard.Events = []string{plugin.EventMessageReceived}
			guard.OnEvent = func(ctx context.Context, e plugin.Event) error {
				m := e.Scope.Message
				list, err := host.ChatMessages(ctx, plugin.ChatMessagesParams{Room: m.Room, IDs: []string{m.ID}})
				if err != nil {
					return err
				}
				if len(list) != 1 {
					return fmt.Errorf("没找到消息 %s", m.ID)
				}
				say(ctx, m.Room, fmt.Sprintf("事件=%t 历史=%t", m.Sender.Manage, list[0].Sender.Manage))
				return nil
			}
		}
		return nil
	}
	guard.Serve()
}
