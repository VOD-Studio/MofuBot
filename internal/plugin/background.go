package plugin

import (
	"cmp"
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	// maxHeld 是一个插件最多同时有几件返回以后继续做的事。
	maxHeld       = 32
	healthEvery   = 10 * time.Minute
	healthTimeout = time.Minute
	maxHealth     = 20
)

// hold 让一次调用在返回以后继续有效，最长 plugin.HoldTime。
//
// 因果链和服务链一起带过去，免得插件借后台绕过事件和服务的循环检查。
func (m *Manager) hold(id, call string) (any, error) {
	refuse := func(message string) error { return &rpc.Error{Code: rpc.CodeInvalidParams, Message: message} }
	m.mu.Lock()
	from, ok := m.calls[call]
	m.mu.Unlock()
	if !ok || !strings.HasPrefix(call, id+"/") {
		return nil, refuse("这次调用已经结束，不能再延长")
	}
	who, end := m.beginExtended(id, from.scope, from.moodKey, from.callMeta)
	m.mu.Lock()
	held := 0
	for key := range m.held {
		if strings.HasPrefix(key, id+"/") {
			held++
		}
	}
	if held >= maxHeld {
		m.mu.Unlock()
		end()
		return nil, refuse("同时做的事太多了")
	}
	timer := time.AfterFunc(plugin.HoldTime, func() { m.release(id, who.Call) })
	m.held[who.Call] = func() { timer.Stop(); end() }
	m.mu.Unlock()
	return plugin.CallParams{Call: who.Call}, nil
}

// release 收回延长的调用，不是这个插件的或已经收回的不管。
func (m *Manager) release(id, call string) {
	if !strings.HasPrefix(call, id+"/") {
		return
	}
	m.mu.Lock()
	end := m.held[call]
	delete(m.held, call)
	m.mu.Unlock()
	if end != nil {
		end()
	}
}

// releaseAll 在插件停下后收回它延长的全部调用。
func (m *Manager) releaseAll(id string) {
	m.mu.Lock()
	calls := []string{}
	for key := range m.held {
		if strings.HasPrefix(key, id+"/") {
			calls = append(calls, key)
		}
	}
	m.mu.Unlock()
	for _, call := range calls {
		m.release(id, call)
	}
}

// watchHealth 定期检查插件依赖的数据来源，有变化时才写日志，直到 ctx 取消。
func (m *Manager) watchHealth(ctx context.Context, i *instance, p *process) {
	id, bad := i.manifest.ID, map[string]bool{}
	for {
		var list []plugin.Health
		checking, cancel := context.WithTimeout(ctx, healthTimeout)
		err := p.conn.Call(checking, plugin.MethodHealth, struct{}{}, &list)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			slog.Warn("插件的检查没有完成", "plugin", id, "error", err)
		}
		for _, h := range list[:min(len(list), maxHealth)] {
			switch {
			case !h.OK && !bad[h.Name]:
				i.logs.Note("%s 有问题：%s", h.Name, cmp.Or(h.Note, "没有说明原因"))
				slog.Warn("插件依赖的来源有问题", "plugin", id, "source", h.Name, "error", h.Note)
			case h.OK && bad[h.Name]:
				i.logs.Note("%s 恢复了", h.Name)
				slog.Info("插件依赖的来源恢复了", "plugin", id, "source", h.Name)
			}
			bad[h.Name] = !h.OK
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(healthEvery):
		}
	}
}
