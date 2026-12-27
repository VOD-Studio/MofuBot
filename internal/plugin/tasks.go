package plugin

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	maxSchedules = 16
	// maxEvery 是定时任务最长的间隔，一周。
	maxEvery        = 7 * 24 * 60
	scheduleTimeout = 10 * time.Minute
	// maxHeard 是没有处理完的群消息最多留几条，再多就丢掉，免得占用越来越多内存。
	maxHeard      = 64
	heardTimeout  = 10 * time.Second
	healthEvery   = 10 * time.Minute
	healthTimeout = time.Minute
	maxHealth     = 20
	maxHeld       = 32
	maxNotice     = 500
	// maxNotices 是一个插件一天最多通知同一个人或聊天室几次。
	maxNotices = 20
)

// ErrAway 表示现在说不了话，可以稍后再试。
var ErrAway = errors.New("away")

// Outlet 把通知送出去。
type Outlet interface {
	// Post 发到聊天室，说不了话时返回 ErrAway。
	Post(ctx context.Context, siteID, roomID, text string) error
	// Write 写进一个人的对话，返回写进了哪一段。原来的已经删除时另开一段，正在回答时返回 ErrAway。
	Write(ctx context.Context, siteID, owner, conversationID, text string) (string, error)
}

func validateTasks(c *plugin.Capabilities) error {
	if len(c.Schedules) > maxSchedules {
		return fmt.Errorf("定时任务最多 %d 项", maxSchedules)
	}
	seen := map[string]bool{}
	for _, s := range c.Schedules {
		if !idPattern.MatchString(s.ID) || seen[s.ID] {
			return fmt.Errorf("定时任务的 id %q 不合法或重复", s.ID)
		}
		seen[s.ID] = true
		if s.Every < 1 || s.Every > maxEvery {
			return fmt.Errorf("定时任务 %s 的间隔要在 1 到 %d 分钟之间", s.ID, maxEvery)
		}
	}
	for _, e := range c.Events {
		if e != plugin.EventMessage {
			return fmt.Errorf("不认识的事件 %q", e)
		}
	}
	return nil
}

// can 判断插件现在有没有一项权限。
func (m *Manager) can(i *instance, permission string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.holds(i, permission)
}

func (*Manager) holds(i *instance, permission string) bool {
	return slices.Contains(granted(i.manifest, i.settings.Granted), permission)
}

// tend 在插件运行期间执行它的定时任务、检查和群消息，ctx 取消后等它们都停下才返回。
func (m *Manager) tend(ctx context.Context, i *instance, p *process) {
	var wg sync.WaitGroup
	for _, s := range p.caps.Schedules {
		if !m.can(i, plugin.PermissionSchedule) {
			i.logs.Note("没有 %s 权限，定时任务 %s 不会执行", plugin.PermissionSchedule, s.ID)
			continue
		}
		wg.Go(func() { m.repeat(ctx, i, p, s) })
	}
	if p.caps.Health {
		wg.Go(func() { m.watchHealth(ctx, i, p) })
	}
	wg.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case h := <-p.heard:
				m.hear(ctx, i, p, h)
			}
		}
	})
	wg.Wait()
}

// repeat 按间隔执行一项定时任务。间隔从上一次开始时算起，错过几次都只补一次。
func (m *Manager) repeat(ctx context.Context, i *instance, p *process, s plugin.ScheduleInfo) {
	id := i.manifest.ID
	every := time.Duration(s.Every) * time.Minute
	for {
		var last int64
		if err := m.db.Read.QueryRowContext(ctx, `SELECT ran_at FROM plugin_runs WHERE plugin = ? AND task = ?`, id, s.ID).Scan(&last); err != nil && !errors.Is(err, sql.ErrNoRows) {
			slog.Error("读取插件的定时任务失败", "plugin", id, "task", s.ID, "error", err)
			return
		}
		// 时钟往回拨过时，不能等到原来的时间。
		wait := min(time.Until(time.Unix(last, 0).Add(every)), every)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		// 先记下再执行：中途退出时宁可少做一次，也不反复做。
		if _, err := m.db.Write.ExecContext(ctx, `INSERT INTO plugin_runs (plugin, task, ran_at) VALUES (?, ?, ?) ON CONFLICT DO UPDATE SET ran_at = excluded.ran_at`, id, s.ID, time.Now().Unix()); err != nil {
			if ctx.Err() == nil {
				slog.Error("记录插件的定时任务失败", "plugin", id, "task", s.ID, "error", err)
			}
			return
		}
		if err := bounded(ctx, scheduleTimeout, func(ctx context.Context) error {
			return p.conn.Call(ctx, plugin.MethodSchedule, plugin.ScheduleParams{ID: s.ID}, nil)
		}); err != nil && ctx.Err() == nil {
			i.logs.Note("定时任务 %s 没有做完：%s", s.ID, err)
			slog.Warn("插件的定时任务没有做完", "plugin", id, "task", s.ID, "error", err)
		}
	}
}

func bounded(ctx context.Context, timeout time.Duration, run func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return run(ctx)
}

// watchHealth 定期检查插件依赖的东西，有变化时才写日志。
func (m *Manager) watchHealth(ctx context.Context, i *instance, p *process) {
	id, bad := i.manifest.ID, map[string]bool{}
	for {
		var list []plugin.Health
		err := bounded(ctx, healthTimeout, func(ctx context.Context) error {
			return p.conn.Call(ctx, plugin.MethodHealth, struct{}{}, &list)
		})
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

// heard 是聊天室里的一句话。
type heard struct {
	who     plugin.Scope
	message string
}

// Heard 把聊天室里的一句话告诉订阅了的插件，不等它们处理。
func (m *Manager) Heard(s assistant.Scope, messageID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, i := range m.items {
		if i.process == nil || !slices.Contains(i.process.caps.Events, plugin.EventMessage) || !m.holds(i, plugin.PermissionRooms) || !m.usable(i, s) {
			continue
		}
		select {
		case i.process.heard <- heard{ScopeOf(s), messageID}:
			i.process.behind = false
		default:
			if !i.process.behind {
				i.process.behind = true
				slog.Warn("插件处理不过来，丢掉了一些群消息", "plugin", id)
			}
		}
	}
}

func (m *Manager) hear(ctx context.Context, i *instance, p *process, h heard) {
	who, end := m.begin(i.manifest.ID, h.who)
	defer end()
	err := bounded(ctx, heardTimeout, func(ctx context.Context) error {
		return p.conn.Call(ctx, plugin.MethodEvent, plugin.EventParams{Type: plugin.EventMessage, Scope: who, MessageID: h.message}, nil)
	})
	if err != nil && ctx.Err() == nil {
		i.logs.Note("没有处理好一条群消息：%s", err)
	}
}

// hold 让一次调用在返回以后继续有效，最长 plugin.HoldTime。
func (m *Manager) hold(id, call string) (any, error) {
	m.mu.Lock()
	from, ok := m.calls[call]
	held := 0
	for key := range m.held {
		if strings.HasPrefix(key, id+"/") {
			held++
		}
	}
	m.mu.Unlock()
	switch {
	case !ok || !strings.HasPrefix(call, id+"/"):
		return nil, refuse("这次调用已经结束，不能再延长")
	case held >= maxHeld:
		return nil, refuse("同时做的事太多了")
	}
	who, end := m.beginCall(id, from.scope, from.moodKey)
	m.mu.Lock()
	defer m.mu.Unlock()
	timer := time.AfterFunc(plugin.HoldTime, func() { m.release(id, who.Call) })
	m.held[who.Call] = func() { timer.Stop(); end() }
	return plugin.CallParams{Call: who.Call}, nil
}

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

// releaseAll 在插件停下后收回它延长的调用。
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

func refuse(format string, args ...any) error {
	return &rpc.Error{Code: rpc.CodeInvalidParams, Message: fmt.Sprintf(format, args...)}
}

// met 记下谁用过插件，以后才能通知他。私聊里用过的，通知也发到那个私聊。
func (m *Manager) met(ctx context.Context, i *instance, who plugin.Scope) {
	if who.SiteID == "" || !m.can(i, plugin.PermissionNotify) {
		return
	}
	add := func(owner, room string) error {
		_, err := m.db.Write.ExecContext(ctx, `INSERT INTO plugin_contacts (plugin, site_id, owner, room) VALUES (?, ?, ?, ?)
			ON CONFLICT DO UPDATE SET room = excluded.room WHERE excluded.room <> '' AND excluded.room <> room`, i.manifest.ID, who.SiteID, owner, room)
		return err
	}
	var private string
	var err error
	if room, ok := strings.CutPrefix(who.Owner, "room:"); ok && who.Room {
		direct := false
		err = m.db.Read.QueryRowContext(ctx, `SELECT direct FROM chat_rooms WHERE site_id = ? AND id = ?`, who.SiteID, room).Scan(&direct)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		if direct {
			private = room
		}
		err = errors.Join(err, add(who.Owner, ""))
	}
	if who.Speaker != "" && !strings.HasPrefix(who.Speaker, "guest:") {
		err = errors.Join(err, add(who.Speaker, private))
	}
	if err != nil && ctx.Err() == nil {
		slog.Error("记录谁用过插件失败", "plugin", i.manifest.ID, "error", err)
	}
}

// contact 是可以通知的人或聊天室。
type contact struct {
	room, conversation, day string
	muted                   bool
	sent                    int
}

func (m *Manager) notify(ctx context.Context, i *instance, raw json.RawMessage) (any, error) {
	id := i.manifest.ID
	var in plugin.NotifyParams
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, refuse("%s", err)
	}
	if in.Text = strings.TrimSpace(in.Text); in.Text == "" || utf8.RuneCountInString(in.Text) > maxNotice {
		return nil, refuse("通知需为 1-%d 字", maxNotice)
	}
	to := in.Owner
	switch {
	case in.Scope != plugin.PerUser && in.Scope != plugin.PerRoom:
		return nil, refuse("只能通知一个人（user）或一个聊天室（room）")
	case to == nil:
		m.mu.Lock()
		from, ok := m.calls[in.Call]
		m.mu.Unlock()
		if !ok || !strings.HasPrefix(in.Call, id+"/") {
			return nil, refuse("这次调用已经结束，不知道要通知谁")
		}
		who := from.scope
		to = &plugin.Owner{SiteID: who.SiteID, ID: who.Speaker}
		if in.Scope == plugin.PerRoom {
			to.ID = who.Owner
		}
	}
	room, isRoom := strings.CutPrefix(to.ID, "room:")
	if isRoom != (in.Scope == plugin.PerRoom) {
		return plugin.NotifyResult{Reason: plugin.NotSentUnknown}, nil
	}
	// 同一个人的通知一条一条来，才不会超过上限或开出两段对话。
	i.noticing.Lock()
	defer i.noticing.Unlock()
	var c contact
	err := m.db.Read.QueryRowContext(ctx, `SELECT room, conversation_id, muted, day, sent FROM plugin_contacts WHERE plugin = ? AND site_id = ? AND owner = ?`, id, to.SiteID, to.ID).
		Scan(&c.room, &c.conversation, &c.muted, &c.day, &c.sent)
	if errors.Is(err, sql.ErrNoRows) {
		return plugin.NotifyResult{Reason: plugin.NotSentUnknown}, nil
	}
	if err != nil {
		return nil, err
	}
	today := time.Now().Format(time.DateOnly)
	if c.day != today {
		c.sent = 0
	}
	where := c.room
	if isRoom {
		where = room
	}
	viewer := plugin.Viewer{Audience: plugin.ForUser, SiteID: to.SiteID, UserID: to.ID}
	if where != "" {
		// 私聊也按聊天室判断：管理员可能在那个渠道里关掉了插件。
		viewer = plugin.Viewer{Audience: plugin.ForRoom, SiteID: to.SiteID, RoomID: where}
	}
	m.mu.Lock()
	allowed := m.allows(i, viewer)
	m.mu.Unlock()
	switch {
	case c.muted || !allowed:
		return plugin.NotifyResult{Reason: plugin.NotSentOff}, nil
	case c.sent >= maxNotices:
		return plugin.NotifyResult{Reason: plugin.NotSentLimit}, nil
	case where == "" && !strings.HasPrefix(to.ID, "user:"):
		return plugin.NotifyResult{Reason: plugin.NotSentUnknown}, nil
	}
	text := in.Text
	if in.UI != "" {
		who := plugin.Scope{SiteID: to.SiteID, Owner: to.ID, Speaker: to.ID}
		if where != "" {
			who.Owner, who.Room = "room:"+where, true
		}
		address, err := m.address(ctx, i, in.UI, in.Route, who, true)
		if e, ok := errors.AsType[*rpc.Error](err); ok {
			return nil, e
		}
		if address != "" {
			text += "\n" + address
		}
	}
	if !isRoom && c.day == "" {
		text += "\n（不想再收到的话，发 /notify off " + id + "）"
	}
	conversation := c.conversation
	if where != "" {
		err = m.Outlet.Post(ctx, to.SiteID, where, text)
	} else {
		conversation, err = m.Outlet.Write(ctx, to.SiteID, to.ID, c.conversation, text)
	}
	if errors.Is(err, ErrAway) {
		return plugin.NotifyResult{Reason: plugin.NotSentAway}, nil
	}
	if err != nil {
		slog.Warn("插件的通知没有送达", "plugin", id, "site", to.SiteID, "error", err)
		return plugin.NotifyResult{Reason: plugin.NotSentUnknown}, nil
	}
	_, err = m.db.Write.ExecContext(context.WithoutCancel(ctx), `UPDATE plugin_contacts SET conversation_id = ?, day = ?, sent = ? WHERE plugin = ? AND site_id = ? AND owner = ?`, conversation, today, c.sent+1, id, to.SiteID, to.ID)
	return plugin.NotifyResult{Sent: true}, err
}

// notices 是让本人开关插件通知的命令，没有插件能通知他时不提供。
func (m *Manager) notices(ctx context.Context, s assistant.Scope) []assistant.Command {
	who := ScopeOf(s)
	if who.Speaker == "" || strings.HasPrefix(who.Speaker, "guest:") {
		return nil
	}
	type row struct {
		id, name string
		muted    bool
	}
	list, err := store.Query(ctx, m.db.Read, func(r *sql.Rows) (v row, err error) { return v, r.Scan(&v.id, &v.muted) },
		`SELECT plugin, muted FROM plugin_contacts WHERE site_id = ? AND owner = ? ORDER BY plugin`, who.SiteID, who.Speaker)
	if err != nil {
		slog.Error("读取插件的通知设置失败", "error", err)
		return nil
	}
	m.mu.Lock()
	list = slices.DeleteFunc(list, func(v row) bool { return m.items[v.id] == nil })
	for n, v := range list {
		list[n].name = chatName(m.items[v.id].manifest)
	}
	m.mu.Unlock()
	if len(list) == 0 {
		return nil
	}
	return []assistant.Command{{
		Name: "notify", Aliases: []string{"通知"}, Description: "看看哪些插件会通知我，或关掉一个",
		Locales: map[string]string{"en": "See which plugins notify you, or turn one off", "ja": "通知してくるプラグインの確認とオフ"},
		Run: func(ctx context.Context, args string) (string, error) {
			action, name, _ := strings.Cut(strings.TrimSpace(args), " ")
			name = strings.TrimSpace(name)
			on := action == "on" || action == "打开"
			if !on && action != "off" && action != "关掉" {
				lines := make([]string, 0, len(list))
				for _, v := range list {
					lines = append(lines, v.name+"："+map[bool]string{true: "关着", false: "开着"}[v.muted])
				}
				return strings.Join(lines, "\n") + "\n\n发 /notify off " + list[0].name + " 关掉，off 换成 on 再打开。", nil
			}
			at := slices.IndexFunc(list, func(v row) bool { return strings.EqualFold(v.id, name) || strings.EqualFold(v.name, name) })
			if at < 0 {
				return "没有叫“" + name + "”的插件会通知你", nil
			}
			if _, err := m.db.Write.ExecContext(ctx, `UPDATE plugin_contacts SET muted = ? WHERE plugin = ? AND site_id = ? AND owner = ?`, !on, list[at].id, who.SiteID, who.Speaker); err != nil {
				return "", err
			}
			if on {
				return list[at].name + "有事会告诉你", nil
			}
			return list[at].name + "不会再通知你了", nil
		},
	}}
}
