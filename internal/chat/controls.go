package chat

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
)

const (
	// workTimeout 是能停下的聊天室里一次回答的时限。等人点头和外部智能体干活都要时间，对方不想等可以让它停下。
	workTimeout = 30 * time.Minute
	// approvalTimeout 之后按不同意处理。
	approvalTimeout = 10 * time.Minute
	// allowedFor 之内同一个人不用再同意同样的事，用一次就重新计时。
	allowedFor = 10 * time.Minute
	// supplementFor 之内的补充和前面的一起考虑，之后的另外排队，只对能显示排队的网站有效。
	supplementFor = 4 * time.Second
)

// errStopped 是有人让它停下时的取消原因。
var errStopped = errors.New("chat: stopped")

// errExpired 是没有人在时限内同意时的取消原因。
var errExpired = errors.New("chat: approval expired")

// overBudget 是用量到了上限，until 是恢复的时间。
type overBudget struct{ until time.Time }

func (e *overBudget) Error() string { return assistant.ErrOverBudget.Error() }
func (e *overBudget) Unwrap() error { return assistant.ErrOverBudget }

// tellQueue 在排队的消息有变化时告诉网站。调用方持有 l.mu。
func (s *Service) tellQueue(current *site.Site, roomID string, l *live) {
	if !current.Hello.ChatQueue || strings.HasPrefix(roomID, ExternalPrefix) {
		return
	}
	ids := make([]string, len(l.calls))
	for i, c := range l.calls {
		ids[i] = c.id
	}
	if !slices.Equal(ids, l.queued) {
		l.queued = ids
		s.send(current.ID, protocol.ChatOutgoing{RoomID: roomID, Queue: &protocol.ChatQueue{MessageIDs: ids}})
	}
}

// Next 让正在写的回答停下，先回应排队的一条。正在回应别人时不行。
func (s *Service) Next(siteID string, in protocol.ChatNext) error {
	l := s.live(siteID, in.RoomID)
	l.mu.Lock()
	defer l.mu.Unlock()
	i := slices.IndexFunc(l.calls, func(c call) bool { return c.id == in.MessageID })
	if i < 0 || l.stop == nil || l.answering != l.calls[i].sender {
		return store.ErrNotFound
	}
	first := l.calls[i]
	first.alone = true
	l.calls = append([]call{first}, slices.Delete(slices.Clone(l.calls), i, i+1)...)
	l.draft.finish(ending{state: protocol.ProcessStopped, byUser: true})
	l.stop(errStopped)
	return nil
}

// approval 是正在等人同意的一件事。
type approval struct {
	id, person string
	decision   chan protocol.Decision
}

// Stop 让一条还没说完的发言停下。谁能这样做由网站判断。
func (s *Service) Stop(siteID string, in protocol.ChatStop) error {
	l := s.live(siteID, in.RoomID)
	l.mu.Lock()
	defer l.mu.Unlock()
	d := l.draft
	if d == nil || !d.is(in.ID) {
		return store.ErrNotFound
	}
	if !d.finish(ending{state: protocol.ProcessStopped, byUser: true}) {
		return store.ErrNotFound
	}
	if l.stop != nil {
		l.stop(errStopped)
		return nil
	}
	// 正要重新组织回复，不再回应这个人排着的话。
	l.next()
	l.draft, l.restarts = nil, 0
	return nil
}

// Decide 提交对方对一件事的决定。
func (s *Service) Decide(siteID, id string, in protocol.ChatDecision) error {
	if !slices.Contains([]protocol.Decision{protocol.DecideOnce, protocol.DecideAlways, protocol.DecideReject}, in.Decision) {
		return fmt.Errorf("%w: decision 必须是 once、always 或 reject", ErrInvalid)
	}
	l := s.live(siteID, in.RoomID)
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.approval
	if a == nil || a.id != id || a.person != in.UserID {
		return store.ErrNotFound
	}
	l.approval = nil
	a.decision <- in.Decision
	return nil
}

// approver 在草稿里请 person 同意。
func (s *Service) approver(l *live, d *draft, person string) assistant.Approver {
	rejected := func(message string) error { return &assistant.ToolError{Status: "rejected", Message: message} }
	// 一次只显示一件，外部智能体可能同时问几件。
	var one sync.Mutex
	return func(ctx context.Context, title string, details []protocol.ConfirmationDetail) error {
		one.Lock()
		defer one.Unlock()
		// 等人点头时不再因为新消息重来，否则问到一半的事会消失。
		if !l.commit(ctx) {
			return rejected("对话已停止，操作没有执行")
		}
		key := person + "\n" + title
		if l.allowedUntil(key) {
			return nil
		}
		a := &approval{id: store.NewID("ap"), person: person, decision: make(chan protocol.Decision, 1)}
		asking := &protocol.Approval{ID: a.id, UserID: person, Title: title, ExpiresAt: time.Now().Add(s.delay(approvalTimeout))}
		asking.Detail, asking.Command = describe(details)
		l.mu.Lock()
		l.approval = a
		l.mu.Unlock()
		d.approve(asking)
		defer func() {
			l.mu.Lock()
			if l.approval == a {
				l.approval = nil
			}
			l.mu.Unlock()
			d.approve(nil)
		}()
		timer := time.NewTimer(s.delay(approvalTimeout))
		defer timer.Stop()
		select {
		case decision := <-a.decision:
			switch decision {
			case protocol.DecideAlways:
				l.allow(key)
				return nil
			case protocol.DecideOnce:
				return nil
			}
			return rejected("用户没有同意，操作没有执行")
		case <-timer.C:
			l.expire()
			return rejected("用户没有在时限内答复，操作没有执行")
		case <-ctx.Done():
			return rejected("对话已停止，操作没有执行")
		}
	}
}

// expire 在没有人同意时结束这次回答：那件事没有做，接着说下去也没有意义。
func (l *live) expire() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stop != nil {
		l.stop(errExpired)
	}
}

// describe 把参数分成要执行的命令和其他说明。
func describe(details []protocol.ConfirmationDetail) (detail, command string) {
	var rest []string
	for _, v := range details {
		if v.Label == "command" && command == "" {
			command = v.Value
			continue
		}
		rest = append(rest, v.Label+"："+v.Value)
	}
	return strings.Join(rest, "\n"), command
}

// allowedUntil 判断还在不用再问的时间里，是的话重新计时。
func (l *live) allowedUntil(key string) bool {
	l.mu.Lock()
	ok := time.Now().Before(l.allowed[key])
	l.mu.Unlock()
	if ok {
		l.allow(key)
	}
	return ok
}

func (l *live) allow(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	next := map[string]time.Time{key: now.Add(allowedFor)}
	for k, v := range l.allowed {
		if k != key && now.Before(v) {
			next[k] = v
		}
	}
	l.allowed = next
}

// is 判断草稿是不是这条还没说完的发言。
func (d *draft) is(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return id != "" && d.id == id && !d.ended
}

// approve 马上显示正在等人同意的事，为空时撤下。
func (d *draft) approve(a *protocol.Approval) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ended {
		return
	}
	d.approval = a
	state := protocol.ProcessWorking
	if d.text != "" {
		state = protocol.ProcessWriting
	}
	d.put(state, d.text)
}

// used 记下用的模型和用量，说完时写明。
func (d *draft) used(said assistant.Spoken) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.model, d.tokens = cmp.Or(said.Model, d.model), d.tokens+said.Tokens
}
