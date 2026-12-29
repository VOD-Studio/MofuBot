package chat

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/broker"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
)

func openTaskTestService(t *testing.T) (*Service, *site.Site, *broker.Broker) {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "mofubot.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	created, _, err := site.NewService(db, nil).Create(context.Background(), "测试站点")
	if err != nil {
		t.Fatalf("create site: %v", err)
	}
	b := broker.New(db, func() string { return store.NewID("ev") })
	return &Service{DB: db, Broker: b}, &site.Site{ID: created.ID}, b
}

func TestChatTasksCRUDAndUpsert(t *testing.T) {
	svc, current, _ := openTaskTestService(t)
	ctx := context.Background()

	task, err := svc.CreateTask(ctx, current.ID, protocol.ChatTaskCreate{
		CreatorUserID: "u_1",
		DMRoomID:      "dm_1",
		RoomID:        "room_1",
		RoomName:      "测试群",
		TargetUserID:  "u_1",
		TargetName:    "阿禾",
		Triggers:      []string{protocol.ChatTaskTriggerOnMuted},
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if !task.Enabled || len(task.Triggers) != 1 {
		t.Fatalf("unexpected task: %+v", task)
	}

	// 同创建人同群同对象再次创建应合并更新而非重复新增。
	updated, err := svc.CreateTask(ctx, current.ID, protocol.ChatTaskCreate{
		CreatorUserID: "u_1",
		DMRoomID:      "dm_1",
		RoomID:        "room_1",
		RoomName:      "测试群改名",
		TargetUserID:  "u_1",
		TargetName:    "阿禾",
		Triggers:      []string{protocol.ChatTaskTriggerOnMuted, protocol.ChatTaskTriggerOnKicked},
	})
	if err != nil {
		t.Fatalf("upsert task: %v", err)
	}
	if updated.ID != task.ID || len(updated.Triggers) != 2 || updated.RoomName != "测试群改名" {
		t.Fatalf("expected upsert in place, got %+v", updated)
	}

	toggled, err := svc.ToggleTask(ctx, current.ID, "u_1", task.ID)
	if err != nil || toggled.Enabled {
		t.Fatalf("toggle disable failed: %+v, err=%v", toggled, err)
	}
	// 其他人不能切换或删除。
	if _, err := svc.ToggleTask(ctx, current.ID, "u_other", task.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected not found for other user toggle, got %v", err)
	}
	if err := svc.DeleteTask(ctx, current.ID, "u_other", task.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected not found for other user delete, got %v", err)
	}

	list, err := svc.ListTasks(ctx, current.ID, "u_1")
	if err != nil || len(list) != 1 || list[0].Enabled {
		t.Fatalf("unexpected list: %+v, err=%v", list, err)
	}
	if err := svc.DeleteTask(ctx, current.ID, "u_1", task.ID); err != nil {
		t.Fatalf("delete task: %v", err)
	}
	list, err = svc.ListTasks(ctx, current.ID, "u_1")
	if err != nil || len(list) != 0 {
		t.Fatalf("expected empty list after delete, got %+v, err=%v", list, err)
	}
}

func TestHandleMemberEventDispatchesDedupAndRateLimit(t *testing.T) {
	svc, current, b := openTaskTestService(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 同时创建全局规则和单群规则，验证单群优先且同一事件只触发一次。
	_, err := svc.CreateTask(ctx, current.ID, protocol.ChatTaskCreate{
		CreatorUserID: "u_1",
		DMRoomID:      "dm_1",
		RoomID:        "*",
		RoomName:      "所有可指挥的群聊",
		TargetUserID:  "u_1",
		Triggers:      []string{protocol.ChatTaskTriggerOnMuted, protocol.ChatTaskTriggerOnKicked},
	})
	if err != nil {
		t.Fatalf("create wildcard task: %v", err)
	}
	specific, err := svc.CreateTask(ctx, current.ID, protocol.ChatTaskCreate{
		CreatorUserID: "u_1",
		DMRoomID:      "dm_1",
		RoomID:        "room_1",
		RoomName:      "测试群",
		TargetUserID:  "u_1",
		Triggers:      []string{protocol.ChatTaskTriggerOnMuted, protocol.ChatTaskTriggerOnKicked},
	})
	if err != nil {
		t.Fatalf("create specific task: %v", err)
	}

	gotCalls := make(chan protocol.Call, 10)
	gotDMs := make(chan protocol.ChatOutgoing, 10)
	go func() {
		for ctx.Err() == nil {
			for _, ev := range b.Poll(ctx, current.ID, 40*time.Millisecond, 10) {
				if ev.Call != nil {
					gotCalls <- *ev.Call
					_ = b.Finish(current.ID, ev.Call.ID, protocol.CallResult{Status: protocol.ResultOK})
				}
				if ev.Chat != nil {
					gotDMs <- *ev.Chat
				}
			}
		}
	}()
	deadline := time.Now().Add(time.Second)
	for !b.Online(current.ID) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	// 解禁事件 (muted=false) 不触发任务。
	if err := svc.HandleMemberEvent(ctx, current, protocol.ChatEvent{
		EventID: "ev_unmute", Type: protocol.ChatEventMemberMuted, RoomID: "room_1", RoomName: "测试群",
		TargetUserID: "u_1", Muted: false,
	}); err != nil {
		t.Fatalf("unmute event error: %v", err)
	}

	// 连续 3 次不同禁言事件正常触发 task_execute，重复 event_id 去重。
	for i := 1; i <= 3; i++ {
		ev := protocol.ChatEvent{
			EventID: "ev_mute_" + string(rune('0'+i)), Type: protocol.ChatEventMemberMuted,
			RoomID: "room_1", RoomName: "测试群", TargetUserID: "u_1", Muted: true,
		}
		if err := svc.HandleMemberEvent(ctx, current, ev); err != nil {
			t.Fatalf("handle mute %d: %v", i, err)
		}
		// 相同事件 ID 重复投递应被幂等忽略。
		if err := svc.HandleMemberEvent(ctx, current, ev); err != nil {
			t.Fatalf("duplicate mute %d: %v", i, err)
		}
		select {
		case call := <-gotCalls:
			if call.Function != protocol.TaskExecuteFunction || !call.Own {
				t.Fatalf("unexpected call: %+v", call)
			}
			var args protocol.TaskExecuteArgs
			if err := json.Unmarshal(call.Arguments, &args); err != nil {
				t.Fatalf("decode args: %v", err)
			}
			if args.TaskID != specific.ID || args.Action != protocol.ChatTaskActionUnmute || args.TriggerEventID != ev.EventID {
				t.Fatalf("unexpected args: %+v", args)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for call %d", i)
		}
		select {
		case dm := <-gotDMs:
			if dm.RoomID != "dm_1" || !strings.Contains(dm.Text, "已按守护任务为你解除禁言") {
				t.Fatalf("unexpected dm notice: %+v", dm)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for dm %d", i)
		}
	}

	// 第 4 次禁言触发防死循环频控：不再派发 task_execute，而是发私聊熔断提醒。
	if err := svc.HandleMemberEvent(ctx, current, protocol.ChatEvent{
		EventID: "ev_mute_4", Type: protocol.ChatEventMemberMuted,
		RoomID: "room_1", RoomName: "测试群", TargetUserID: "u_1", Muted: true,
	}); err != nil {
		t.Fatalf("handle mute 4: %v", err)
	}
	select {
	case dm := <-gotDMs:
		if dm.RoomID != "dm_1" || !strings.Contains(dm.Text, "已达上限") {
			t.Fatalf("expected cooldown notice, got: %+v", dm)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for cooldown dm")
	}
	select {
	case unexpected := <-gotCalls:
		t.Fatalf("expected no task_execute during cooldown, got %+v", unexpected)
	case <-time.After(80 * time.Millisecond):
	}

	// 踢出动作单独计数，仍可正常触发 invite。
	if err := svc.HandleMemberEvent(ctx, current, protocol.ChatEvent{
		EventID: "ev_kick_1", Type: protocol.ChatEventMemberKicked,
		RoomID: "room_1", RoomName: "测试群", TargetUserID: "u_1",
	}); err != nil {
		t.Fatalf("handle kick: %v", err)
	}
	select {
	case call := <-gotCalls:
		var args protocol.TaskExecuteArgs
		_ = json.Unmarshal(call.Arguments, &args)
		if args.Action != protocol.ChatTaskActionInvite || args.TriggerEventID != "ev_kick_1" {
			t.Fatalf("unexpected kick args: %+v", args)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for invite call")
	}
	select {
	case dm := <-gotDMs:
		if !strings.Contains(dm.Text, "重新邀请进群") {
			t.Fatalf("unexpected invite dm: %+v", dm)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for invite dm")
	}
}
