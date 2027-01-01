package chat

import (
	"cmp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
)

const (
	// draftEvery 是两次更新之间的最短间隔。
	draftEvery = 800 * time.Millisecond
	// longReply 以上的回答边写边显示，短的写完再分成几条发。
	longReply = 80
	// maxChatPiece 是单条网站聊天消息的安全上限（字符），超长内容拆成多条发送，避免被站点单条上限拒收。
	maxChatPiece = 9000
)

// draft 是正在生成、已经显示在聊天室里的一条发言。被新消息打断后重新组织时继续用同一条。
type draft struct {
	send   func(protocol.ChatOutgoing) bool
	roomID string
	// replyTo 是在回应哪条消息，显示出来以后不再改变。
	replyTo string
	// hidden 表示管理员关闭了过程，只用来边写边显示。
	hidden bool

	mu    sync.Mutex
	id    string
	last  time.Time
	timer *time.Timer
	// before 是开始想之前做的事，例如看图，排在 steps 前面。
	before, steps []protocol.Step
	text          string
	started       time.Time
	// approval 是正在等对方同意的事，model 与 tokens 是到目前为止用的模型和用量。
	approval *protocol.Approval
	model    string
	tokens   int
	// streamed 表示已经显示过回答的一部分，剩下的也要写在同一条里。
	streamed, ended bool
}

// update 记下最新进展，值得显示时发出。
func (d *draft) update(config settings.Settings, clean func(string) string, steps []protocol.Step, text string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ended {
		return
	}
	d.steps = steps
	d.text = ""
	if config.Stream && (d.streamed || utf8.RuneCountInString(text) >= longReply || strings.Contains(text, "```")) {
		if cleaned := clean(text); cleaned != "" {
			if utf8.RuneCountInString(cleaned) > maxChatPiece {
				parts := splitLongChat(cleaned, maxChatPiece)
				cleaned = parts[0]
			}
			d.text = cleaned
			d.streamed = true
		}
	}
	if d.id == "" && d.text == "" {
		return
	}
	d.later()
}

// later 稍后发出当前的内容。调用方持有 d.mu。
func (d *draft) later() {
	if d.timer == nil {
		d.timer = time.AfterFunc(max(draftEvery-time.Since(d.last), 0), d.flush)
	}
}

func (d *draft) flush() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.timer = nil
	if d.ended {
		return
	}
	state := protocol.ProcessWorking
	if d.text != "" {
		state = protocol.ProcessWriting
	}
	d.put(state, d.text)
}

// put 发出当前的内容。调用方持有 d.mu。
func (d *draft) put(state protocol.ProcessState, text string) bool {
	if d.id == "" {
		d.id = store.NewID("chat")
	}
	d.last = time.Now()
	return d.send(protocol.ChatOutgoing{ID: d.id, RoomID: d.roomID, ReplyTo: d.replyTo, Text: text, Process: &protocol.ChatProcess{State: state, Steps: slices.Concat(d.before, d.steps), Approval: d.approval}})
}

// ending 是一条发言结束时的样子。
type ending struct {
	state protocol.ProcessState
	// steps 为空时沿用最近一次的。
	steps []protocol.Step
	text  string
	// byUser 与 problem 说明为什么停下。
	byUser  bool
	problem string
	reason  protocol.ProcessReason
	// resets 是额度恢复的时间，不知道时为空。
	resets  *time.Time
	choices []protocol.Choice
	picks   *protocol.Picks
}

// begin 马上告诉对方已经在想了，免得对方不知道它在做什么。
func (d *draft) begin() {
	if d == nil || d.hidden {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.id == "" {
		d.put(protocol.ProcessWorking, "")
	}
}

// doing 显示开始想之前正在做的事，返回的函数在结束时用步骤的状态调用，为空时不再显示这一步。
func (d *draft) doing(title, icon string, attachments ...protocol.Attachment) func(status string) {
	if d == nil || d.hidden {
		return func(string) {}
	}
	step, started := protocol.Step{ID: store.NewID("step"), Kind: protocol.StepTool, Title: title, Icon: icon, Status: "running", Attachments: attachments}, time.Now()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.before = append(d.before, step)
	d.later()
	return func(status string) {
		d.mu.Lock()
		defer d.mu.Unlock()
		step.Status, step.MS = status, max(time.Since(started).Milliseconds(), 1)
		// 发出的那份可能还在被读取，不能改它的底层数组。
		d.before = slices.Clone(d.before)
		i := slices.IndexFunc(d.before, func(s protocol.Step) bool { return s.ID == step.ID })
		if status == "" {
			d.before = slices.Delete(d.before, i, i+1)
		} else {
			d.before[i] = step
		}
		if !d.ended {
			d.later()
		}
	}
}

// settled 判断已经想了一会儿，这时的新问题另外排队，不再打断。
func (d *draft) settled(after time.Duration) bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.id != "" && !d.ended && (d.text != "" || time.Since(d.started) >= after)
}

// shown 判断有没有显示出来，whole 表示回答也已经显示了一部分。
func (d *draft) shown() (shown, whole bool) {
	if d == nil {
		return false, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.id != "", d.streamed
}

// finish 以最终内容结束，没有显示过时不发出任何东西。
func (d *draft) finish(end ending) bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ended {
		return false
	}
	d.ended = true
	if d.timer != nil {
		d.timer.Stop()
	}
	if d.id == "" {
		return false
	}
	if end.steps != nil {
		d.steps = end.steps
	}
	d.approval = nil
	if end.state == protocol.ProcessStopped {
		// 已经写出的部分对方看过了，留着。
		end.text = cmp.Or(end.text, d.text)
	}
	// 停在半路的步骤不会再有结果。
	d.before, d.steps = halted(d.before), halted(d.steps)
	if end.state == protocol.ProcessDone && end.text == "" && len(d.before)+len(d.steps) == 0 {
		// 只发了表情或图片时也要留下点什么，空的发言没法显示。
		d.steps = []protocol.Step{{ID: store.NewID("step"), Kind: protocol.StepThink, Status: "ok"}}
	}
	return d.send(protocol.ChatOutgoing{ID: d.id, RoomID: d.roomID, ReplyTo: d.replyTo, Text: end.text, Process: &protocol.ChatProcess{
		State: end.state, Steps: slices.Concat(d.before, d.steps), Model: d.model, Tokens: d.tokens, MS: max(time.Since(d.started).Milliseconds(), 1),
		StoppedByUser: end.byUser, Problem: end.problem, Reason: end.reason, ResetsAt: end.resets, Choices: end.choices, Picks: end.picks,
	}})
}

func halted(steps []protocol.Step) []protocol.Step {
	steps = slices.Clone(steps)
	for i := range steps {
		if steps[i].Status == "running" {
			steps[i].Status = "stopped"
		}
		if slices.ContainsFunc(steps[i].Plan, func(v protocol.PlanItem) bool { return v.Status == "running" }) {
			// 没有说做完，不能当作做完了。
			steps[i].Plan = slices.Clone(steps[i].Plan)
			for j := range steps[i].Plan {
				if steps[i].Plan[j].Status == "running" {
					steps[i].Plan[j].Status = ""
				}
			}
		}
	}
	return steps
}

// draftFor 准备这次发言的草稿，网站不支持或管理员关闭了展示时返回 nil。
func (s *Service) draftFor(current *site.Site, l *live, room Room, config settings.Settings, replyTo string) *draft {
	if config.Process == settings.ProcessOff && !config.Stream || room.Comments {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.draft == nil {
		l.draft = &draft{started: time.Now(), roomID: room.ID, hidden: config.Process == settings.ProcessOff, send: func(out protocol.ChatOutgoing) bool { return s.send(current.ID, out) }}
		// 私聊里只有后面还排着别的问题时，才需要说明在回哪一条。
		if !room.Direct || current.Hello.ChatQueue && len(l.calls) > 0 {
			l.draft.replyTo = replyTo
		}
	}
	return l.draft
}

// cleaner 返回把写到一半的回答整理成能发的样子的函数。
func cleaner(config settings.Chat, t transcript) func(string) string {
	return func(text string) string {
		if settings.Blocked(text, config.BlockedWords) || strings.HasPrefix(silence, strings.TrimSpace(text)) {
			return ""
		}
		// 还没写完的 @ 先不显示。
		if i := strings.LastIndex(text, "<@"); i >= 0 && !strings.Contains(text[i:], ">") {
			text = text[:i]
		}
		parts := t.express(strings.ReplaceAll(text, voiceOnly, ""), false)
		if len(parts) == 0 {
			return ""
		}
		return parts[0].text
	}
}
