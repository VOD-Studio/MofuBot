package plugin

import (
	"context"
	"time"
)

// HoldTime 是返回以后最长继续做多久。
const HoldTime = 30 * time.Minute

// CallParams 是 host/call.hold 和 host/call.release 的参数，前者的结果也是它。
type CallParams struct {
	Call string `json:"call"`
}

// Health 是一项依赖的检查结果。
type Health struct {
	// Name 用中文写是什么，例如数据来源的名字。
	Name string `json:"name"`
	OK   bool   `json:"ok"`
	// Note 在有问题时说明原因。
	Note string `json:"note,omitempty"`
}

// Background 在这次调用返回以后继续做一件事，最长 HoldTime，读写的仍是同一个人、聊天室或网站的数据。
// 进度用 Push 告诉开着的界面，做完用 NotifySend 告诉本人。插件停下或更新时会中断，做到哪里要自己保存。
func (h *Host) Background(ctx context.Context, run func(ctx context.Context)) error {
	var held CallParams
	if err := h.conn.Call(ctx, MethodHostCallHold, CallParams{Call: callFrom(ctx, "")}, &held); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(during(context.WithoutCancel(ctx), Scope{Call: held.Call}), HoldTime)
	go func() {
		defer cancel()
		defer func() { _ = h.conn.Notify(MethodHostCallRelease, held) }()
		run(ctx)
	}()
	return nil
}
