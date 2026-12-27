package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// MofuBot 主动告诉插件的事，都要插件在能力里声明。
const (
	// MethodSchedule 表示一项定时任务到时间了，需要 schedule 权限。
	MethodSchedule = "schedule/run"
	// MethodEvent 是订阅的事情发生了，需要的权限见各个事件。
	MethodEvent = "event"
	// MethodHealth 让插件检查自己依赖的东西。
	MethodHealth = "health/check"
)

// 插件在后台做事时用的方法。
const (
	// MethodNotify 通知一个人或一个聊天室，需要 notify 权限。
	MethodNotify = "notify/send"
	// MethodHold 让一次调用在返回以后继续有效，MethodRelease 表示做完了。
	MethodHold    = "call/hold"
	MethodRelease = "call/release"
)

// FeatureTasks 是定时、通知、聊天室事件、后台任务和检查。
const FeatureTasks = "tasks/1"

// 后台做事的权限。
const (
	// PermissionSchedule 定时执行任务。
	PermissionSchedule = "schedule"
	// PermissionNotify 主动通知用过插件的人和聊天室。
	PermissionNotify = "notify"
	// PermissionRooms 收到聊天室里每个人说的话，包括没有找机器人说的。
	PermissionRooms = "rooms.read"
)

// EventMessage 是聊天室里有人说话，需要 rooms.read 权限。私聊、评论区、机器人自己和其他程序说的不算。
const EventMessage = "room.message"

// HoldTime 是后台任务最长做多久。
const HoldTime = 30 * time.Minute

// ScheduleInfo 描述一项定时任务。
type ScheduleInfo struct {
	// ID 由小写字母、数字和连字符组成。
	ID string `json:"id"`
	// Every 是间隔的分钟数，从 1 到 10080。同一项不会同时执行两次；停机期间错过的，启动后只补一次。
	Every int `json:"every"`
}

// ScheduleParams 是 schedule/run 的参数。
type ScheduleParams struct {
	ID string `json:"id"`
}

// Schedule 是一项定时任务。Run 里没有正在使用的人，只能读写 PerPlugin 的数据，
// 有 users.read 权限时可以列出所有人的。最长执行 10 分钟，返回的错误写进日志。
type Schedule struct {
	ScheduleInfo
	Run func(ctx context.Context) error
}

// EventParams 是 event 的参数。
type EventParams struct {
	Type string `json:"type"`
	// Scope 说明是谁在哪里说的，Text 是内容。
	Scope Scope `json:"scope"`
	// MessageID 是消息的编号。
	MessageID string `json:"message_id,omitempty"`
}

// Health 是一项依赖的检查结果。
type Health struct {
	// Name 用中文写是什么，例如数据来源的名字。
	Name string `json:"name"`
	OK   bool   `json:"ok"`
	// Note 在有问题时说明原因。
	Note string `json:"note,omitempty"`
}

// NotifyParams 是 notify/send 的参数。
type NotifyParams struct {
	// StorageRef 说明通知谁，写法与存储相同：Scope 是 PerUser 或 PerRoom，不写 Owner 时是正在使用的人或聊天室。
	// Owner 可以是用过插件的任何人，一般来自 StorageEntry.Owner。
	StorageRef
	// Text 最多 500 字。
	Text string `json:"text"`
	// UI 不为空时附上打开应用的网址，Route 是应用里的位置。没有网址可用时只发文字。
	UI    string `json:"ui,omitempty"`
	Route Route  `json:"route,omitzero"`
}

// 没有送达通知的原因。
const (
	// NotSentOff 表示本人关掉了通知，或管理员在那里关掉了插件。以后也不用再试。
	NotSentOff = "off"
	// NotSentLimit 表示今天通知得太多了。
	NotSentLimit = "limit"
	// NotSentAway 表示现在说不了话，可以过一会儿再试。
	NotSentAway = "away"
	// NotSentUnknown 表示没有用过这个插件，或没有能找到他的地方。
	NotSentUnknown = "unknown"
)

// NotifyResult 说明有没有送达，Reason 是没有送达的原因。
type NotifyResult struct {
	Sent   bool   `json:"sent"`
	Reason string `json:"reason,omitempty"`
}

// CallParams 是 call/hold 和 call/release 的参数。
type CallParams struct {
	Call string `json:"call"`
}

// Notify 通知一个人或一个聊天室。没有送达不算错误，看结果里的 Reason。
//
// 每个人和每个聊天室每天最多收到一个插件的 20 条。
func (h *Host) Notify(ctx context.Context, p NotifyParams) (NotifyResult, error) {
	if p.Call == "" && p.Owner == nil {
		p.Call, _ = ctx.Value(callKey{}).(string)
	}
	var out NotifyResult
	err := h.conn.Call(ctx, MethodNotify, p, &out)
	return out, err
}

// Background 在这次调用返回以后继续做一件事，最长 HoldTime，读写的仍是同一个人、聊天室或网站的数据。
// 进度用 Push 告诉开着的界面，做完用 Notify 告诉本人。插件停下或更新时会中断，做到哪里要自己保存。
func (h *Host) Background(ctx context.Context, run func(ctx context.Context)) error {
	call, _ := ctx.Value(callKey{}).(string)
	var held CallParams
	if err := h.conn.Call(ctx, MethodHold, CallParams{Call: call}, &held); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(during(context.WithoutCancel(ctx), Scope{Call: held.Call}), HoldTime)
	go func() {
		defer cancel()
		defer func() { _ = h.conn.Notify(MethodRelease, held) }()
		run(ctx)
	}()
	return nil
}

func (p *Plugin) handleTask(ctx context.Context, method string, raw json.RawMessage) (any, error) {
	switch method {
	case MethodSchedule:
		in, err := decode[ScheduleParams](raw)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(p.Schedules, func(s Schedule) bool { return s.ID == in.ID })
		if i < 0 {
			return nil, notFound("定时任务", in.ID)
		}
		return struct{}{}, p.Schedules[i].Run(ctx)
	case MethodEvent:
		in, err := decode[EventParams](raw)
		if err != nil {
			return nil, err
		}
		if in.Type != EventMessage || p.OnMessage == nil {
			return nil, notFound("事件", in.Type)
		}
		return struct{}{}, p.OnMessage(during(ctx, in.Scope), in.Scope, in.MessageID)
	case MethodHealth:
		if p.Health == nil {
			return nil, errors.New("插件没有可以检查的")
		}
		return p.Health(ctx), nil
	}
	return nil, notFound("方法", method)
}
