package plugin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

var (
	// ErrBroken 表示插件给的界面不能显示，原因写在插件的日志里。
	ErrBroken = errors.New("插件的界面出错了")
	// ErrBusy 表示同一个界面里没做完的事太多。
	ErrBusy = errors.New("上一步还没做完，稍等一下")
	// ErrReplaced 表示打开到一半时又换了路径，这一次的结果不用了。
	ErrReplaced = errors.New("已经换到别的页面")
)

const (
	uiTimeout = 20 * time.Second
	// uiIdle 之内没有请求也没有连着的界面当作关掉了。
	uiIdle = 5 * time.Minute
	// uiRepeat 之内带同一个 Key 的操作只执行一次，双击和断线重试不会做两遍。
	uiRepeat = time.Minute
	// 一个插件和其中一个人同时没做完的请求。一个人点得再多，也不会占满别人的。
	maxAsking       = 32
	maxAskingPerson = 8
	// maxScreens 是一个人在一个插件里最多同时打开几个界面，再开就关掉最早的。
	maxScreens = 20
	maxEvents  = 32
	maxQuery   = 2 << 10
)

// places 是每个位置可以给谁看。
var places = map[string][]string{
	plugin.AtSettings: {plugin.ForAdmin}, plugin.AtOverview: {plugin.ForAdmin}, plugin.AtRobot: {plugin.ForAdmin},
	plugin.AtApp:     {plugin.ForAdmin, plugin.ForUser},
	plugin.AtToolbar: {plugin.ForUser}, plugin.AtMessage: {plugin.ForUser},
}

func validateUI(m *plugin.Manifest) error {
	if len(m.UI) > maxPages {
		return fmt.Errorf("%w: 最多带 %d 个界面", ErrInvalid, maxPages)
	}
	seen := map[string]bool{}
	for _, v := range m.UI {
		if !idPattern.MatchString(v.ID) || seen[v.ID] || strings.TrimSpace(v.Title) == "" {
			return fmt.Errorf("%w: 界面的 id 不合法、重复，或没有标题：%q", ErrInvalid, v.ID)
		}
		seen[v.ID] = true
		if !slices.Contains(places[v.At], v.Audience) {
			return fmt.Errorf("%w: 界面 %s 不能放在 %q 给 %q 看", ErrInvalid, v.ID, v.At, v.Audience)
		}
		if v.View != "" && v.View != "tree" {
			return fmt.Errorf("%w: 这个版本的 MofuBot 还不能显示 %q 界面", ErrInvalid, v.View)
		}
		if app := "app for " + v.Audience; v.At == plugin.AtApp {
			if seen[app] {
				return fmt.Errorf("%w: 每种观众最多一个应用，更多的页面放在应用里面", ErrInvalid)
			}
			seen[app] = true
		}
	}
	return nil
}

// Screen 是浏览器打开界面或执行操作时给的内容。看的人是谁不在里面，由接口认证后另外传入。
type Screen struct {
	// Instance 在第一次打开时为空，换路径时带上原来的。
	Instance string            `json:"instance"`
	Lang     string            `json:"lang"`
	Route    plugin.Route      `json:"route"`
	Context  map[string]string `json:"context"`
	Action   string            `json:"action"`
	Args     map[string]any    `json:"args"`
	Form     map[string]any    `json:"form"`
	// Key 由浏览器为每次点击生成。
	Key string `json:"key"`
}

func (s *Screen) valid() error {
	s.Route.Path = cmp.Or(s.Route.Path, "/")
	size := len(s.Route.Path)
	for k, v := range s.Route.Query {
		size += len(k) + len(v)
	}
	if !strings.HasPrefix(s.Route.Path, "/") || size > maxQuery {
		return fmt.Errorf("%w: 界面的地址不正确", ErrInvalid)
	}
	return nil
}

// Opened 是打开的界面。
type Opened struct {
	Instance string  `json:"instance"`
	View     ui.View `json:"view"`
}

// ScreenEvent 是推给浏览器的更新。
type ScreenEvent struct {
	Ops []ui.Op `json:"ops,omitempty"`
	// Reload 要重新打开一次，Closed 表示插件停下了，不会再有更新。
	Reload bool `json:"reload,omitempty"`
	Closed bool `json:"closed,omitempty"`
}

// screen 是一个打开的界面，字段都由 Manager.mu 保护。
type screen struct {
	id, plugin string
	ui         plugin.UIInfo
	viewer     plugin.Viewer
	used       time.Time
	timer      *time.Timer
	// opening 取消还没完成的上一次打开。
	opening context.CancelFunc
	done    map[string]*outcome
	events  chan ScreenEvent
	// watching 停下正在推送的连接。
	watching context.CancelFunc
	// files 是在这个界面里传上来的文件。
	files   []plugin.Upload
	watcher *context.CancelFunc
}

// outcome 是带 Key 的操作的结果，finished 关闭后才能读。
type outcome struct {
	finished chan struct{}
	reply    ui.Reply
	err      error
}

// visible 找到这个人可以看的界面。每次请求都重新判断，设置改了立即生效。调用方持有 mu。
func (m *Manager) visible(id, name string, v plugin.Viewer) (*instance, plugin.UIInfo, error) {
	i := m.items[id]
	if i == nil {
		return nil, plugin.UIInfo{}, store.ErrNotFound
	}
	at := slices.IndexFunc(i.manifest.UI, func(u plugin.UIInfo) bool { return u.ID == name && u.Audience == v.Audience })
	if at < 0 || m.closed(id, i.manifest.UI[at]) || !m.allows(i, v) {
		return nil, plugin.UIInfo{}, store.ErrNotFound
	}
	if i.process == nil {
		return nil, plugin.UIInfo{}, ErrSilent
	}
	return i, i.manifest.UI[at], nil
}

// allows 判断一个人能不能打开插件的界面，由调用方持有 mu。
func (m *Manager) allows(i *instance, v plugin.Viewer) bool {
	return v.Audience == plugin.ForAdmin || m.usable(i, assistant.Scope{SiteID: v.SiteID, Identity: &protocol.Identity{Subject: strings.TrimPrefix(v.UserID, "user:"), Admin: v.Admin}})
}

// recheck 在使用范围变化后收起不能再看的界面，由调用方持有 mu。
func (m *Manager) recheck() {
	for _, v := range m.screens {
		if i := m.items[v.plugin]; i != nil && (m.closed(v.plugin, v.ui) || !m.allows(i, v.viewer)) {
			m.closeScreen(v, true)
		}
	}
}

// Entry 是一个人可以打开的界面。
type Entry struct {
	Plugin  string                         `json:"plugin"`
	Name    string                         `json:"name"`
	Locales map[string]plugin.ManifestText `json:"locales,omitempty"`
	plugin.UIInfo
}

// Entries 列出一个人现在可以打开的界面，按插件的标识排列。
func (m *Manager) Entries(v plugin.Viewer) []Entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Entry{}
	for id, i := range m.items {
		if i.process == nil || !m.allows(i, v) {
			continue
		}
		for _, u := range i.manifest.UI {
			if u.Audience == v.Audience && !m.closed(id, u) {
				out = append(out, Entry{Plugin: id, Name: i.manifest.Name, Locales: i.manifest.Locales, UIInfo: u})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Entry) int { return strings.Compare(a.Plugin, b.Plugin) })
	return out
}

// OpenScreen 打开一个界面，或在打开的界面里换路径。换路径时没完成的上一次会取消。
func (m *Manager) OpenScreen(ctx context.Context, id, name string, v plugin.Viewer, in Screen) (Opened, error) {
	if err := in.valid(); err != nil {
		return Opened{}, err
	}
	outer := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m.mu.Lock()
	i, info, err := m.visible(id, name, v)
	if err != nil {
		m.mu.Unlock()
		return Opened{}, err
	}
	s := m.screens[in.Instance]
	if s == nil || s.viewer != v || s.plugin != id || s.ui.ID != name {
		s = m.addScreen(id, info, v)
	}
	if s.opening != nil {
		s.opening()
	}
	s.opening = cancel
	s.used = time.Now()
	running := active{id: id, name: i.manifest.Name, manager: m, process: i.process}
	m.mu.Unlock()

	var view ui.View
	if err := m.ask(ctx, running, s, plugin.MethodUIOpen, in, &view); err != nil {
		if ctx.Err() != nil && outer.Err() == nil {
			err = ErrReplaced
		}
		return Opened{}, err
	}
	if err := view.Check(); err != nil {
		return Opened{}, m.broken(i, name, err)
	}
	m.media.signed(id, &view)
	return Opened{Instance: s.id, View: view}, nil
}

// ActScreen 执行界面里的一个操作。
func (m *Manager) ActScreen(ctx context.Context, instance string, v plugin.Viewer, in Screen) (ui.Reply, error) {
	if err := in.valid(); err != nil {
		return ui.Reply{}, err
	}
	if in.Action == "" || len(in.Key) > 100 {
		return ui.Reply{}, fmt.Errorf("%w: 没有说明要执行什么", ErrInvalid)
	}
	m.mu.Lock()
	s := m.screens[instance]
	if s == nil || s.viewer != v {
		m.mu.Unlock()
		return ui.Reply{}, store.ErrNotFound
	}
	i, _, err := m.visible(s.plugin, s.ui.ID, v)
	if err != nil {
		m.mu.Unlock()
		return ui.Reply{}, err
	}
	s.used = time.Now()
	if before := s.done[in.Key]; in.Key != "" && before != nil {
		m.mu.Unlock()
		select {
		case <-before.finished:
			return before.reply, before.err
		case <-ctx.Done():
			return ui.Reply{}, ctx.Err()
		}
	}
	result := &outcome{finished: make(chan struct{})}
	if in.Key != "" {
		s.done[in.Key] = result
		time.AfterFunc(uiRepeat, func() {
			m.mu.Lock()
			delete(s.done, in.Key)
			m.mu.Unlock()
		})
		// 连接断开时操作可能已经生效，做完并记下结果，重试时直接给它。
		ctx = context.WithoutCancel(ctx)
	}
	running := active{id: s.plugin, name: i.manifest.Name, manager: m, process: i.process}
	m.mu.Unlock()

	result.err = m.ask(ctx, running, s, plugin.MethodUIAct, in, &result.reply)
	if result.err == nil {
		if err := result.reply.Check(); err != nil {
			result.reply, result.err = ui.Reply{}, m.broken(i, s.ui.ID, err)
		}
		m.media.signed(s.plugin, &result.reply)
	}
	m.mu.Lock()
	if errors.Is(result.err, ErrInvalid) || errors.Is(result.err, ErrBusy) {
		// 插件明确拒绝的，或还没交给插件的，可以再来。
		delete(s.done, in.Key)
	}
	m.mu.Unlock()
	close(result.finished)
	return result.reply, result.err
}

func (m *Manager) ask(ctx context.Context, a active, s *screen, method string, in Screen, out any) error {
	person := a.id + "|" + s.viewer.Audience + "|" + s.viewer.SiteID + "|" + s.viewer.UserID
	m.mu.Lock()
	if m.asking[a.id] >= maxAsking || m.asking[person] >= maxAskingPerson {
		m.mu.Unlock()
		return ErrBusy
	}
	m.asking[a.id]++
	m.asking[person]++
	files := s.uploaded(in.Form)
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, key := range []string{a.id, person} {
			if m.asking[key]--; m.asking[key] == 0 {
				delete(m.asking, key)
			}
		}
	}()
	who, end := m.begin(a.id, plugin.Scope{SiteID: s.viewer.SiteID, Speaker: s.viewer.UserID, UserName: s.viewer.Name, Admin: s.viewer.Admin})
	defer end()
	err := a.call(ctx, uiTimeout, method, plugin.UIRequest{
		UI: s.ui.ID, Instance: s.id, Viewer: s.viewer, Lang: in.Lang, Route: in.Route, Context: in.Context, Action: in.Action, Args: in.Args, Form: in.Form, Files: files, Call: who.Call,
	}, out)
	if err == nil || ctx.Err() != nil {
		return cmp.Or(err, ctx.Err())
	}
	if e, ok := errors.AsType[*rpc.Error](err); ok {
		return refusal(cmp.Or(e.Message, "没有说明原因"))
	}
	slog.Warn("插件的界面没有回应", "plugin", a.id, "ui", s.ui.ID, "error", err)
	return ErrSilent
}

func (m *Manager) broken(i *instance, name string, err error) error {
	i.logs.Note("界面 %s 不能显示：%s", name, err)
	slog.Warn("插件的界面不能显示", "plugin", i.manifest.ID, "ui", name, "error", err)
	return ErrBroken
}

// addScreen 登记一个打开的界面。调用方持有 mu。
func (m *Manager) addScreen(id string, info plugin.UIInfo, v plugin.Viewer) *screen {
	var same []*screen
	for _, s := range m.screens {
		if s.plugin == id && s.viewer == v {
			same = append(same, s)
		}
	}
	if len(same) >= maxScreens {
		m.closeScreen(slices.MinFunc(same, func(a, b *screen) int { return a.used.Compare(b.used) }), true)
	}
	s := &screen{id: store.NewID("ui"), plugin: id, ui: info, viewer: v, done: map[string]*outcome{}, events: make(chan ScreenEvent, maxEvents)}
	s.timer = time.AfterFunc(uiIdle, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.screens[s.id] != s {
			return
		}
		if left := uiIdle - time.Since(s.used); s.watching != nil || left > 0 {
			s.timer.Reset(max(left, time.Minute))
			return
		}
		m.closeScreen(s, true)
	})
	m.screens[s.id] = s
	return s
}

// closeScreen 收掉一个界面，tell 时告诉插件。调用方持有 mu。
func (m *Manager) closeScreen(s *screen, tell bool) {
	delete(m.screens, s.id)
	s.timer.Stop()
	if s.opening != nil {
		s.opening()
	}
	s.push(ScreenEvent{Closed: true})
	if i := m.items[s.plugin]; tell && i != nil && i.process != nil {
		conn := i.process.conn
		// 插件不读取时写入会一直等，不能拿着锁等。
		go func() {
			_ = conn.Notify(plugin.MethodUIClose, plugin.UICloseParams{UI: s.ui.ID, Instance: s.id})
		}()
	}
}

// CloseScreen 在浏览器离开界面时调用。
func (m *Manager) CloseScreen(instance string, v plugin.Viewer) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.screens[instance]
	if s == nil || s.viewer != v {
		return store.ErrNotFound
	}
	m.closeScreen(s, true)
	return nil
}

// closeScreens 在插件停下后收掉它的全部界面。
func (m *Manager) closeScreens(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.screens {
		if s.plugin == id {
			m.closeScreen(s, false)
		}
	}
}

// push 放进一次更新。浏览器跟不上时丢掉积下的，让它整个重新索取。调用方持有 Manager.mu。
func (s *screen) push(e ScreenEvent) {
	select {
	case s.events <- e:
		return
	default:
	}
	for len(s.events) > 0 {
		<-s.events
	}
	s.events <- ScreenEvent{Reload: true, Closed: e.Closed}
}

// WatchScreen 找到界面后先执行 ready，再把更新依次交给 send，直到界面关掉、连接断开或同一个界面又连上一次。
func (m *Manager) WatchScreen(ctx context.Context, instance string, v plugin.Viewer, ready func() error, send func(ScreenEvent) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m.mu.Lock()
	s := m.screens[instance]
	if s == nil || s.viewer != v {
		m.mu.Unlock()
		return store.ErrNotFound
	}
	if s.watching != nil {
		s.watching()
	}
	// 后来的连接不能被先走的清掉，用地址分清是谁登记的。
	mine := &cancel
	s.watching, s.watcher = cancel, mine
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		if s.watcher == mine {
			s.watching, s.watcher, s.used = nil, nil, time.Now()
		}
		m.mu.Unlock()
	}()
	if err := ready(); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case e := <-s.events:
			if err := send(e); err != nil || e.Closed {
				return err
			}
		}
	}
}

// pushUI 处理插件发来的 ui/push，只能更新它自己的界面。
func (m *Manager) pushUI(id string, raw json.RawMessage) (any, error) {
	invalid := func(text string) error { return &rpc.Error{Code: rpc.CodeInvalidParams, Message: text} }
	var in plugin.UIPushParams
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, invalid(err.Error())
	}
	if (in.Instance == "") == (in.UI == "") {
		return nil, invalid("instance 和 ui 要写一个")
	}
	if len(in.Ops) > 0 == in.Reload {
		return nil, invalid("ops 和 reload 要写一个")
	}
	if err := ui.CheckOps(in.Ops); err != nil {
		return nil, invalid(err.Error())
	}
	m.media.signed(id, &in.Ops)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out plugin.UIPushResult
	for _, s := range m.screens {
		if s.plugin != id || in.Instance != "" && s.id != in.Instance || in.UI != "" && s.ui.ID != in.UI || in.SiteID != "" && s.viewer.SiteID != in.SiteID || in.UserID != "" && s.viewer.UserID != in.UserID {
			continue
		}
		if s.viewer.Audience == plugin.ForUser && in.Instance == "" && (in.SiteID == "" || in.UserID == "") && len(in.Ops) > 0 {
			return nil, invalid("同时更新几个人的界面时只能用 reload")
		}
		s.push(ScreenEvent{Ops: in.Ops, Reload: in.Reload})
		out.Reached++
	}
	return out, nil
}
