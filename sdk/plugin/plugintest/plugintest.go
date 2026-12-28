// Package plugintest 让插件不用安装就能测试：在同一个进程里按真正的协议运行，数据也真的保存。
package plugintest

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/pluginstore"
	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

const id = "test"

// Options 是运行插件的条件，都可以留空。
type Options struct {
	Config map[string]any
	// DataDir 是 InitializeParams.DataDir，留空时用临时文件夹。
	DataDir string
	// StoreDir 是存储所在的文件夹。两次运行用同一个，就能检查重启后数据还在。
	StoreDir string
	// Users 给插件 users.read 权限。
	Users bool
	// Features 覆盖 InitializeParams.Features，留空时提供 storage/1、state/1、behavior/1。
	Features []string
	// Granted 额外授予的权限。
	Granted []string
	// MigrateFrom 不为空时，先让插件更新数据格式。
	MigrateFrom *int
	// Host 处理存储以外的请求，例如 host/generate，留空时这些请求都失败。要用聊天平台时填 Room.Host。
	Host func(ctx context.Context, method string, params json.RawMessage) (any, error)
	// Push 收到插件推送的界面更新，返回更新了几个，留空时当作没有人开着界面。
	Push func(plugin.UIPushParams) int
}

// Session 是一个正在运行的插件，测试结束时停下。
type Session struct {
	// Capabilities 是插件提供的能力。
	Capabilities plugin.Capabilities

	conn  *rpc.Conn
	mu    sync.Mutex
	next  int
	calls map[string]plugin.Scope
}

// Start 运行插件，启动失败时测试立即失败。
func Start(t testing.TB, p *plugin.Plugin, o Options) *Session {
	t.Helper()
	s, err := Run(t, p, o)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Run 与 Start 相同，但把启动失败的原因交给调用方。
func Run(t testing.TB, p *plugin.Plugin, o Options) (*Session, error) {
	t.Helper()
	store := pluginstore.New(cmp.Or(o.StoreDir, t.TempDir()))
	s := &Session{calls: map[string]plugin.Scope{}}
	migrating := o.MigrateFrom != nil
	toPlugin, fromHost := io.Pipe()
	toHost, fromPlugin := io.Pipe()
	s.conn = rpc.New(toHost, fromHost, func(ctx context.Context, method string, raw json.RawMessage) (any, error) {
		switch method {
		case plugin.MethodStorageGet, plugin.MethodStorageList, plugin.MethodStorageWrite:
			s.mu.Lock()
			access := pluginstore.Access{Find: s.find, Users: o.Users, Migrating: migrating}
			s.mu.Unlock()
			return store.Serve(ctx, id, access, method, raw)
		case plugin.MethodUIPush:
			var in plugin.UIPushParams
			if err := json.Unmarshal(raw, &in); err != nil {
				return nil, err
			}
			if err := ui.CheckOps(in.Ops); err != nil {
				return nil, err
			}
			var out plugin.UIPushResult
			if o.Push != nil {
				out.Reached = o.Push(in)
			}
			return out, nil
		case plugin.MethodHostCallHold, plugin.MethodHostCallRelease:
			var in plugin.CallParams
			if err := json.Unmarshal(raw, &in); err != nil {
				return nil, err
			}
			if method == plugin.MethodHostCallRelease {
				s.mu.Lock()
				delete(s.calls, in.Call)
				s.mu.Unlock()
				return nil, nil
			}
			who, ok := s.find(in.Call)
			if !ok {
				return nil, errors.New("这次调用已经结束，不能再延长")
			}
			s.begin(&who)
			return plugin.CallParams{Call: who.Call}, nil
		}
		if o.Host == nil {
			return nil, errors.New("测试没有提供 " + method)
		}
		return o.Host(ctx, method, raw)
	})
	var wg sync.WaitGroup
	wg.Go(func() { _ = s.conn.Run(context.WithoutCancel(t.Context())) })
	wg.Go(func() {
		_ = p.ServeIO(context.WithoutCancel(t.Context()), toPlugin, fromPlugin)
		_ = fromPlugin.Close()
	})
	t.Cleanup(func() {
		_ = fromHost.Close()
		wg.Wait()
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	granted := append([]string{plugin.PermissionStorage}, o.Granted...)
	if o.Users {
		granted = append(granted, plugin.PermissionUsers)
	}
	feats := o.Features
	if feats == nil {
		feats = []string{
			plugin.FeatureStorage, plugin.FeatureTree, plugin.FeatureApp,
			plugin.FeatureState, plugin.FeatureBehavior, plugin.FeatureVoice,
			plugin.FeatureEvents, plugin.FeatureSchedule, plugin.FeatureNotify, plugin.FeatureServices,
			plugin.FeatureBackground, plugin.FeatureHealth,
			plugin.FeatureChat, plugin.FeatureModeration,
		}
	}
	err := s.conn.Call(t.Context(), plugin.MethodInitialize, plugin.InitializeParams{
		Protocol: plugin.ProtocolVersion, Host: "plugintest", Config: o.Config, DataDir: cmp.Or(o.DataDir, t.TempDir()),
		Features: feats, Granted: granted, MigrateFrom: o.MigrateFrom,
	}, &s.Capabilities)
	s.mu.Lock()
	migrating = false
	s.mu.Unlock()
	return s, err
}

func (s *Session) find(call string) (plugin.Scope, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.calls[call]
	return v, ok
}

func (s *Session) begin(who *plugin.Scope) (end func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	who.Call = fmt.Sprint(s.next)
	s.calls[who.Call] = *who
	return func() {
		s.mu.Lock()
		delete(s.calls, who.Call)
		s.mu.Unlock()
	}
}

// Command 以 who 的身份执行命令。
func (s *Session) Command(ctx context.Context, who plugin.Scope, name, args string) (out plugin.Result, err error) {
	defer s.begin(&who)()
	err = s.conn.Call(ctx, plugin.MethodCommand, plugin.CommandParams{Name: name, Args: args, Scope: who}, &out)
	return out, err
}

// Tool 以 who 的身份执行工具，args 会编码成 JSON。
func (s *Session) Tool(ctx context.Context, who plugin.Scope, name string, args any) (out plugin.Result, err error) {
	raw, err := json.Marshal(args)
	if err != nil {
		return out, err
	}
	defer s.begin(&who)()
	err = s.conn.Call(ctx, plugin.MethodTool, plugin.ToolParams{Name: name, Arguments: raw, Scope: who}, &out)
	return out, err
}

// Before 调用 hook/before。
func (s *Session) Before(ctx context.Context, who plugin.Scope) (out plugin.BeforeResult, err error) {
	defer s.begin(&who)()
	err = s.conn.Call(ctx, plugin.MethodBefore, plugin.HookParams{Scope: who}, &out)
	return out, err
}

// Context 调用 hook/context。
func (s *Session) Context(ctx context.Context, who plugin.Scope) (string, error) {
	defer s.begin(&who)()
	var out plugin.Result
	err := s.conn.Call(ctx, plugin.MethodContext, plugin.HookParams{Scope: who}, &out)
	return out.Text, err
}

// After 调用 hook/after。
func (s *Session) After(ctx context.Context, who plugin.Scope, reply string) error {
	defer s.begin(&who)()
	return s.conn.Call(ctx, plugin.MethodAfter, plugin.HookParams{Scope: who, Reply: reply}, nil)
}

// State 调用 state/snapshot。
func (s *Session) State(ctx context.Context, p plugin.StateParams) (out plugin.StateSnapshot, err error) {
	defer s.begin(&p.Scope)()
	err = s.conn.Call(ctx, plugin.MethodState, p, &out)
	return out, err
}

// Decide 调用 hook/decide。
func (s *Session) Decide(ctx context.Context, p plugin.DecideParams) (out plugin.BehaviorAdvice, err error) {
	defer s.begin(&p.Scope)()
	err = s.conn.Call(ctx, plugin.MethodDecide, p, &out)
	return out, err
}

// Voice 调用 hook/voice。
func (s *Session) Voice(ctx context.Context, p plugin.VoiceParams) (out plugin.VoiceAdvice, err error) {
	defer s.begin(&p.Scope)()
	err = s.conn.Call(ctx, plugin.MethodVoice, p, &out)
	return out, err
}

// DeliverEvent 向插件投递一条异步事件。
func (s *Session) DeliverEvent(ctx context.Context, e plugin.Event) error {
	defer s.begin(&e.Scope)()
	return s.conn.Call(ctx, plugin.MethodEventDeliver, e, nil)
}

// FireSchedule 触发插件的定时任务回调。
func (s *Session) FireSchedule(ctx context.Context, p plugin.ScheduleFireParams) error {
	defer s.begin(&p.Scope)()
	return s.conn.Call(ctx, plugin.MethodScheduleFire, p, nil)
}

// CallService 调用插件公开的服务方法，params 会编码成 JSON，结果解码到 out。
func (s *Session) CallService(ctx context.Context, caller string, who plugin.Scope, method string, params, out any) error {
	var raw json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		raw = b
	}
	defer s.begin(&who)()
	var res plugin.HostServiceCallResult
	if err := s.conn.Call(ctx, plugin.MethodServiceCall, plugin.ServiceCallParams{
		Method: method, Caller: caller, Params: raw, Scope: who,
	}, &res); err != nil {
		if e, ok := errors.AsType[*rpc.Error](err); ok && e.Code == plugin.CodeServiceUnavailable {
			return errors.Join(plugin.ErrServiceUnavailable, e)
		}
		return err
	}
	if out != nil && len(res.Result) > 0 {
		return json.Unmarshal(res.Result, out)
	}
	return nil
}

// Health 让插件检查依赖的数据来源。
func (s *Session) Health(ctx context.Context) (out []plugin.Health, err error) {
	err = s.conn.Call(ctx, plugin.MethodHealth, struct{}{}, &out)
	return out, err
}

// Open 打开一个界面，r.Viewer 是看的人。界面写得不对时返回与 MofuBot 相同的错误。
func (s *Session) Open(ctx context.Context, r plugin.UIRequest) (out ui.View, err error) {
	if err := s.ask(ctx, plugin.MethodUIOpen, r, &out); err != nil {
		return out, err
	}
	return out, out.Check()
}

// Act 执行界面里的一个操作。
func (s *Session) Act(ctx context.Context, r plugin.UIRequest) (out ui.Reply, err error) {
	if err := s.ask(ctx, plugin.MethodUIAct, r, &out); err != nil {
		return out, err
	}
	return out, out.Check()
}

// Call 执行独立前端的一次请求，和网页里的 host.call 相同。
func (s *Session) Call(ctx context.Context, r plugin.AppRequest, out any) error {
	who := scope(r.Viewer)
	defer s.begin(&who)()
	r.Call = who.Call
	return s.conn.Call(ctx, plugin.MethodAppCall, r, out)
}

func (s *Session) ask(ctx context.Context, method string, r plugin.UIRequest, out any) error {
	who := scope(r.Viewer)
	defer s.begin(&who)()
	r.Call = who.Call
	r.Route.Path = cmp.Or(r.Route.Path, "/")
	return s.conn.Call(ctx, method, r, out)
}

// scope 是看界面的人执行命令时的身份，两边存的是同一份数据。
func scope(v plugin.Viewer) plugin.Scope {
	who := plugin.Scope{SiteID: v.SiteID, Speaker: v.UserID, UserName: v.Name, Admin: v.Admin}
	if v.Audience == plugin.ForRoom {
		who.Room, who.Owner = true, "room:"+v.RoomID
	}
	return who
}
