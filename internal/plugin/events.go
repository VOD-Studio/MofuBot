package plugin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	eventQueueSize  = 256
	eventWorkers    = 4
	eventTimeout    = 5 * time.Second
	maxEventDepth   = 3
	maxEventDataLen = 32 << 10
)

var eventNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

type queuedEvent struct {
	event plugin.Event
	scope assistant.Scope
	chain []string
	flush chan struct{}
}

var _ assistant.EventEmitter = (*Manager)(nil)

func (m *Manager) startEvents() {
	m.eventCh = make(chan queuedEvent, eventQueueSize)
	m.eventStop = make(chan struct{})
	m.eventDone = make(chan struct{})
	go m.runEventBus()
}

func (m *Manager) stopEvents() {
	m.eventOnce.Do(func() {
		if m.eventStop == nil {
			return
		}
		close(m.eventStop)
		<-m.eventDone
	})
}

func (m *Manager) runEventBus() {
	defer close(m.eventDone)
	sem := make(chan struct{}, eventWorkers)
	var wg sync.WaitGroup
	for {
		select {
		case <-m.eventStop:
			wg.Wait()
			return
		case q := <-m.eventCh:
			if q.flush != nil {
				wg.Wait()
				close(q.flush)
				continue
			}
			sem <- struct{}{}
			wg.Go(func() {
				defer func() { <-sem }()
				m.dispatchEvent(q)
			})
		}
	}
}

// FlushEvents 等待当前队列中已投递的异步事件全部处理完成，供测试确定性断言使用。
func (m *Manager) FlushEvents(ctx context.Context) {
	if m.eventCh == nil {
		return
	}
	done := make(chan struct{})
	select {
	case m.eventCh <- queuedEvent{flush: done}:
	case <-m.eventStop:
		return
	case <-ctx.Done():
		return
	}
	select {
	case <-done:
	case <-m.eventStop:
	case <-ctx.Done():
	}
}

// EmitEvent 实现 assistant.EventEmitter，将宿主事件非阻塞放入异步队列。
func (m *Manager) EmitEvent(e assistant.HostEvent) {
	if m == nil || m.eventCh == nil || e.Name == "" {
		return
	}
	var data json.RawMessage
	if e.Data != nil {
		if raw, err := json.Marshal(e.Data); err == nil {
			data = raw
		}
	}
	at := e.At
	if at.IsZero() {
		at = m.now()
	}
	ev := plugin.Event{
		Name:        e.Name,
		Source:      "host",
		CausationID: store.NewID("evt"),
		Depth:       0,
		At:          at.Unix(),
		Scope:       ScopeOf(e.Scope),
		Data:        data,
	}
	m.enqueueEvent(queuedEvent{event: ev, scope: e.Scope})
}

func (m *Manager) enqueueEvent(q queuedEvent) {
	if m.eventCh == nil {
		return
	}
	select {
	case <-m.eventStop:
		return
	default:
	}
	select {
	case m.eventCh <- q:
	default:
		slog.Warn("插件事件队列已满，丢弃事件", "event", q.event.Name, "source", q.event.Source)
	}
}

func (m *Manager) emitPluginStarted(id, version string) {
	raw, _ := json.Marshal(map[string]string{"plugin": id, "version": version})
	m.enqueueEvent(queuedEvent{
		event: plugin.Event{
			Name:        plugin.EventPluginStarted,
			Source:      "host",
			CausationID: store.NewID("evt"),
			At:          m.now().Unix(),
			Data:        raw,
		},
	})
}

func (m *Manager) emitPluginStopped(id, reason string) {
	raw, _ := json.Marshal(map[string]string{"plugin": id, "reason": reason})
	m.enqueueEvent(queuedEvent{
		event: plugin.Event{
			Name:        plugin.EventPluginStopped,
			Source:      "host",
			CausationID: store.NewID("evt"),
			At:          m.now().Unix(),
			Data:        raw,
		},
	})
}

func (m *Manager) handleEventEmit(i *instance, raw json.RawMessage) (any, error) {
	var in plugin.EventEmitParams
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
	}
	name := strings.TrimSpace(in.Name)
	prefix := "plugin." + i.manifest.ID + "."
	switch {
	case name == "":
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "事件名不能为空"}
	case strings.HasPrefix(name, "plugin."):
		if !strings.HasPrefix(name, prefix) || len(name) <= len(prefix) {
			return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "插件只能发出自身命名空间事件：" + prefix + "*"}
		}
	default:
		name = prefix + name
	}
	if !eventNamePattern.MatchString(name) {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "事件名格式无效"}
	}
	if len(in.Data) > maxEventDataLen {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "事件内容超过大小上限"}
	}

	var callScope plugin.Scope
	var causationID string
	var depth int
	var chain []string
	if in.Call != "" {
		m.mu.Lock()
		ac, ok := m.calls[in.Call]
		m.mu.Unlock()
		if !ok || !strings.HasPrefix(in.Call, i.manifest.ID+"/") {
			return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "这次调用已经结束，或没有带上 call，不知道是谁的数据"}
		}
		callScope = ac.scope
		causationID = ac.causationID
		depth = ac.eventDepth
		chain = append([]string{}, ac.eventChain...)
	}
	if depth >= maxEventDepth || slices.Contains(chain, i.manifest.ID) {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "事件触发出现循环或层级过深"}
	}
	causationID = cmp.Or(causationID, store.NewID("evt"))
	nextChain := append(chain, i.manifest.ID)
	ev := plugin.Event{
		Name:        name,
		Source:      i.manifest.ID,
		CausationID: causationID,
		Depth:       depth + 1,
		At:          m.now().Unix(),
		Scope:       callScope,
		Data:        in.Data,
	}
	var scope assistant.Scope
	if callScope.SiteID != "" {
		scope = assistant.Scope{
			SiteID: callScope.SiteID, Owner: callScope.Owner,
			Room: callScope.Room, RoomID: callScope.RoomID,
			Direct: callScope.Direct, Comments: callScope.Comments,
		}
	}
	m.enqueueEvent(queuedEvent{event: ev, scope: scope, chain: nextChain})
	return struct{}{}, nil
}

func eventPermission(name string) string {
	switch name {
	case plugin.EventMessageReceived, plugin.EventMessageDeleted, plugin.EventMentioned, plugin.EventReplySent, plugin.EventVoiceSent, plugin.EventToolCompleted:
		return plugin.PermissionEventsChat
	default:
		return plugin.PermissionEventsLifecycle
	}
}

func eventMatches(patterns []string, name string) bool {
	for _, pat := range patterns {
		if pat == "*" || pat == name {
			return true
		}
		if strings.HasSuffix(pat, ".*") && strings.HasPrefix(name, strings.TrimSuffix(pat, "*")) {
			return true
		}
	}
	return false
}

func (m *Manager) dispatchEvent(q queuedEvent) {
	need := eventPermission(q.event.Name)
	type target struct {
		id   string
		proc *process
	}
	var targets []target
	m.mu.Lock()
	for id, i := range m.items {
		if i.process == nil || len(i.caps.Events) == 0 {
			continue
		}
		// 插件不接收自己发出的自定义事件，且已在因果链上的插件跳过。
		if q.event.Source == id || slices.Contains(q.chain, id) {
			continue
		}
		if !slices.Contains(granted(i.manifest, i.settings.Granted), need) {
			continue
		}
		if !eventMatches(i.caps.Events, q.event.Name) {
			continue
		}
		if q.scope.SiteID != "" && !m.usable(i, q.scope) {
			continue
		}
		targets = append(targets, target{id: id, proc: i.process})
	}
	m.mu.Unlock()
	slices.SortFunc(targets, func(a, b target) int { return strings.Compare(a.id, b.id) })

	for _, t := range targets {
		ev := q.event
		who, end := m.beginExtended(t.id, ev.Scope, q.scope.MoodKey, callMeta{
			causationID: ev.CausationID,
			eventDepth:  ev.Depth,
			eventChain:  q.chain,
		})
		ev.Scope = who
		ctx, cancel := context.WithTimeout(context.Background(), eventTimeout)
		start := time.Now()
		err := t.proc.conn.Call(ctx, plugin.MethodEventDeliver, ev, nil)
		m.recordLatency(t.id, time.Since(start))
		cancel()
		end()
		if err != nil && !errors.Is(err, rpc.ErrClosed) {
			m.recordError(t.id, ev.Name+": "+err.Error())
			slog.Warn("插件处理异步事件失败", "plugin", t.id, "event", ev.Name, "error", err)
		}
	}
}
