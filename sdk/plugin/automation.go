package plugin

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/VOD-Studio/mofubot/internal/rpc"
)

// CodeServiceUnavailable 表示目标插件未安装、未运行或未声明该方法。
const CodeServiceUnavailable = -32020

// ErrServiceUnavailable 表示被调用的跨插件服务当前不可用，调用方应当优雅降级。
var ErrServiceUnavailable = errors.New("目标插件服务当前不可用")

// 宿主派发的标准事件名称。
const (
	// 生命周期与状态事件（需要 events.lifecycle 权限）。
	EventPluginStarted       = "plugin.started"
	EventPluginStopped       = "plugin.stopped"
	EventPersonaChanged      = "persona.changed"
	EventMoodChanged         = "mood.changed"
	EventCharacterWoken      = "character.woken"
	EventChannelConnected    = "channel.connected"
	EventChannelDisconnected = "channel.disconnected"

	// 对话事件（需要 events.chat 权限）。
	EventMessageReceived = "message.received"
	EventMessageDeleted  = "message.deleted"
	EventMentioned       = "mentioned"
	EventReplySent       = "reply.sent"
	EventVoiceSent       = "voice.sent"
	EventToolCompleted   = "tool.completed"
)

// 定时任务类型。
const (
	ScheduleOnce     = "once"
	ScheduleCron     = "cron"
	ScheduleInterval = "interval"
)

// 错过执行时的处理策略。
const (
	MisfireSkip    = "skip"
	MisfireRunOnce = "run_once"
)

// 主动通知的表达方式。
const (
	NotifyDirect      = "direct"
	NotifyInCharacter = "in_character"
)

// Event 是宿主或已授权插件投递的一条异步事件。
type Event struct {
	Name        string          `json:"name"`
	Source      string          `json:"source,omitempty"`
	CausationID string          `json:"causation_id,omitempty"`
	Depth       int             `json:"depth,omitempty"`
	At          int64           `json:"at"`
	Scope       Scope           `json:"scope"`
	Data        json.RawMessage `json:"data,omitempty"`
}

// EventEmitParams 是 host/event.emit 的参数。
// Name 会被宿主规范并校验为 "plugin.<自身ID>.<事件名>"，避免伪造宿主或其他插件事件。
type EventEmitParams struct {
	Call string          `json:"call,omitempty"`
	Name string          `json:"name"`
	Data json.RawMessage `json:"data,omitempty"`
}

// ScheduleSpec 描述一条由宿主持久化管理的定时任务。
type ScheduleSpec struct {
	// ID 在插件内唯一，重新设置同名 ID 会覆盖原计划。
	ID string `json:"id"`
	// Call 绑定任务所属的站点、聊天室或用户；Scope 为 PerPlugin 时可留空。
	Call string `json:"call,omitempty"`
	// Scope 为 PerPlugin、PerSite、PerRoom 或 PerUser；留空时有 Call 按聊天室/用户推断，无 Call 为 PerPlugin。
	Scope string `json:"scope,omitempty"`
	// Kind 为 once、cron 或 interval。
	Kind string `json:"kind"`
	// At 是 once 任务的触发时间（RFC3339）。
	At string `json:"at,omitempty"`
	// Cron 是 5 段 crontab 表达式（分 时 日 月 周），用于 cron 任务。
	Cron string `json:"cron,omitempty"`
	// IntervalSeconds 是 interval 任务的执行间隔（秒），宿主强制不低于最小间隔（默认 60 秒）。
	IntervalSeconds int `json:"interval_seconds,omitempty"`
	// Timezone 是 IANA 时区名（如 Asia/Shanghai），留空时按站点时区或 UTC。
	Timezone string `json:"timezone,omitempty"`
	// Misfire 为 skip（默认，离线错过直接跳过到下一次）或 run_once（恢复后补执行一次）。
	Misfire string `json:"misfire,omitempty"`
	// Payload 在触发时原样回传给插件（不超过 16 KB）。
	Payload json.RawMessage `json:"payload,omitempty"`
}

// ScheduleEntry 是宿主保存的一条定时任务状态。
type ScheduleEntry struct {
	ID        string          `json:"id"`
	Scope     string          `json:"scope"`
	Kind      string          `json:"kind"`
	Expr      string          `json:"expr"`
	Timezone  string          `json:"timezone"`
	Misfire   string          `json:"misfire"`
	Payload   json.RawMessage `json:"payload,omitempty"`
	NextRunAt int64           `json:"next_run_at"`
	LastRunAt int64           `json:"last_run_at,omitempty"`
	LastError string          `json:"last_error,omitempty"`
}

// ScheduleDeleteParams 是 host/schedule.delete 的参数。
type ScheduleDeleteParams struct {
	ID   string `json:"id"`
	Call string `json:"call,omitempty"`
}

// ScheduleListParams 是 host/schedule.list 的参数。
type ScheduleListParams struct {
	Call string `json:"call,omitempty"`
}

// ScheduleListResult 是 host/schedule.list 的结果。
type ScheduleListResult struct {
	Schedules []ScheduleEntry `json:"schedules"`
}

// ScheduleFireParams 是宿主触发 schedule/fire 时传给插件的参数。
type ScheduleFireParams struct {
	ID          string          `json:"id"`
	Scope       Scope           `json:"scope"`
	Payload     json.RawMessage `json:"payload,omitempty"`
	ScheduledAt int64           `json:"scheduled_at"`
	FiredAt     int64           `json:"fired_at"`
	Missed      bool            `json:"missed,omitempty"`
}

// NotifySendParams 是 host/notify.send 的参数，用于向当前调用或定时任务绑定的目标发送定向主动通知。
type NotifySendParams struct {
	// Call 必须来自当前交互调用或已绑定作用域的定时任务，宿主据此确定投递目标。
	Call string `json:"call,omitempty"`
	// IdempotencyKey 用于防止崩溃重启或重复触发造成的重复发送，必填。
	IdempotencyKey string `json:"idempotency_key"`
	// Category 是通知分类（如 birthday、reminder、greeting），用于用户按类退订与诊断。
	Category string `json:"category,omitempty"`
	// Mode 为 direct（默认原文送达）或 in_character（按当前角色人设与心情自然转述）。
	Mode string `json:"mode,omitempty"`
	Text string `json:"text"`
}

// NotifySubscribeParams 是 host/notify.subscribe 的参数，在用户或聊天室明确确认后将其绑定到主题。
type NotifySubscribeParams struct {
	Call     string `json:"call,omitempty"`
	Topic    string `json:"topic"`
	Category string `json:"category,omitempty"`
}

// NotifyUnsubscribeParams 是 host/notify.unsubscribe 的参数；Topic 为空时取消当前目标在该插件下的全部主题订阅。
type NotifyUnsubscribeParams struct {
	Call  string `json:"call,omitempty"`
	Topic string `json:"topic,omitempty"`
}

// NotifyPublishParams 是 host/notify.publish 的参数，按主题扇出给全部已订阅且未退订的目标。
type NotifyPublishParams struct {
	Topic          string `json:"topic"`
	IdempotencyKey string `json:"idempotency_key"`
	Category       string `json:"category,omitempty"`
	Mode           string `json:"mode,omitempty"`
	Text           string `json:"text"`
}

// NotifyOptOutParams 是 host/notify.optout 的参数，允许用户在当前调用里退订或恢复本插件的主动通知。
type NotifyOptOutParams struct {
	Call     string `json:"call,omitempty"`
	Category string `json:"category,omitempty"`
	OptOut   bool   `json:"opt_out"`
}

// NotifyOutcome 记录单个目标的投递结果，不包含敏感原文。
type NotifyOutcome struct {
	Scope  string `json:"scope"`
	Status string `json:"status"` // sent | suppressed | failed
	Reason string `json:"reason,omitempty"`
}

// NotifyResult 汇总主动通知投递与抑制情况。
type NotifyResult struct {
	Sent             int             `json:"sent"`
	Suppressed       int             `json:"suppressed"`
	SkippedDuplicate int             `json:"skipped_duplicate"`
	Outcomes         []NotifyOutcome `json:"outcomes,omitempty"`
}

// ServiceInfo 描述插件公开给其他插件调用的一个服务方法。
type ServiceInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// Service 是插件提供的跨插件服务方法及其实现。
type Service struct {
	ServiceInfo
	Run func(ctx context.Context, caller string, params json.RawMessage, s Scope) (any, error)
}

// ServiceCallParams 是宿主转发 service/call 时传给目标插件的参数。
type ServiceCallParams struct {
	Method string          `json:"method"`
	Caller string          `json:"caller"`
	Params json.RawMessage `json:"params,omitempty"`
	Scope  Scope           `json:"scope"`
}

// HostServiceCallParams 是插件调用 host/service.call 时的参数。
type HostServiceCallParams struct {
	Call   string          `json:"call,omitempty"`
	Target string          `json:"target"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// HostServiceCallResult 是 host/service.call 的返回。
type HostServiceCallResult struct {
	Result json.RawMessage `json:"result"`
}

// EmitEvent 发出插件自定义事件，宿主会按权限派发给订阅方并阻止循环触发。
func (h *Host) EmitEvent(ctx context.Context, p EventEmitParams) error {
	p.Call = callFrom(ctx, p.Call)
	return h.conn.Call(ctx, MethodHostEventEmit, p, nil)
}

// SetSchedule 注册或覆盖一条持久化定时任务，需要 schedule 权限。
func (h *Host) SetSchedule(ctx context.Context, p ScheduleSpec) (ScheduleEntry, error) {
	p.Call = callFrom(ctx, p.Call)
	var out ScheduleEntry
	err := h.conn.Call(ctx, MethodHostScheduleSet, p, &out)
	return out, err
}

// DeleteSchedule 取消一条定时任务，需要 schedule 权限。
func (h *Host) DeleteSchedule(ctx context.Context, p ScheduleDeleteParams) error {
	p.Call = callFrom(ctx, p.Call)
	return h.conn.Call(ctx, MethodHostScheduleDelete, p, nil)
}

// ListSchedules 列出当前插件（或当前作用域）已注册的定时任务，需要 schedule 权限。
func (h *Host) ListSchedules(ctx context.Context, p ScheduleListParams) ([]ScheduleEntry, error) {
	p.Call = callFrom(ctx, p.Call)
	var out ScheduleListResult
	err := h.conn.Call(ctx, MethodHostScheduleList, p, &out)
	return out.Schedules, err
}

// NotifySend 向当前调用或定时任务绑定的目标发送定向主动通知，需要 notify 权限。
func (h *Host) NotifySend(ctx context.Context, p NotifySendParams) (NotifyResult, error) {
	p.Call = callFrom(ctx, p.Call)
	var out NotifyResult
	err := h.conn.Call(ctx, MethodHostNotifySend, p, &out)
	return out, err
}

// NotifySubscribe 为当前交互调用的用户或聊天室订阅主题，需要 notify 权限。
func (h *Host) NotifySubscribe(ctx context.Context, p NotifySubscribeParams) error {
	p.Call = callFrom(ctx, p.Call)
	return h.conn.Call(ctx, MethodHostNotifySubscribe, p, nil)
}

// NotifyUnsubscribe 取消当前交互调用的用户或聊天室的主题订阅，需要 notify 权限。
func (h *Host) NotifyUnsubscribe(ctx context.Context, p NotifyUnsubscribeParams) error {
	p.Call = callFrom(ctx, p.Call)
	return h.conn.Call(ctx, MethodHostNotifyUnsubscribe, p, nil)
}

// NotifyPublish 向某个主题的全部订阅方扇出主动通知，需要 notify 权限。
func (h *Host) NotifyPublish(ctx context.Context, p NotifyPublishParams) (NotifyResult, error) {
	var out NotifyResult
	err := h.conn.Call(ctx, MethodHostNotifyPublish, p, &out)
	return out, err
}

// NotifyOptOut 设置当前目标对本插件某分类（或全部）主动通知的退订状态，需要 notify 权限。
func (h *Host) NotifyOptOut(ctx context.Context, p NotifyOptOutParams) error {
	p.Call = callFrom(ctx, p.Call)
	return h.conn.Call(ctx, MethodHostNotifyOptOut, p, nil)
}

// CallService 调用另一个插件公开的服务方法，需要 service.call 或 service.call:<target> 权限。
// 目标插件不存在或未运行时返回包裹了 ErrServiceUnavailable 的错误。
func (h *Host) CallService(ctx context.Context, p HostServiceCallParams, out any) error {
	p.Call = callFrom(ctx, p.Call)
	var res HostServiceCallResult
	if err := h.conn.Call(ctx, MethodHostServiceCall, p, &res); err != nil {
		if e, ok := errors.AsType[*rpc.Error](err); ok && e.Code == CodeServiceUnavailable {
			return errors.Join(ErrServiceUnavailable, e)
		}
		return err
	}
	if out != nil && len(res.Result) > 0 {
		return json.Unmarshal(res.Result, out)
	}
	return nil
}
