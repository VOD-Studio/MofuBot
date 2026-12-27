package assistant

import "time"

// HostEvent 是宿主发出的异步事件，供支持 events/1 的插件订阅，绝不阻塞主对话流程。
type HostEvent struct {
	Name  string
	Scope Scope
	Data  any
	At    time.Time
}

// EventEmitter 是能接收宿主异步事件的扩展接口（例如插件管理器）。
type EventEmitter interface {
	EmitEvent(e HostEvent)
}

// EmitEvent 将事件非阻塞地投递给已注册的事件接收扩展。
func (a *Assistant) EmitEvent(e HostEvent) {
	if a == nil || e.Name == "" {
		return
	}
	if e.At.IsZero() {
		e.At = time.Now()
	}
	for _, ext := range a.Extensions {
		if em, ok := ext.(EventEmitter); ok {
			em.EmitEvent(e)
		}
	}
}
