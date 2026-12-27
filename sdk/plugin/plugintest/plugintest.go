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
	// MigrateFrom 不为空时，先让插件更新数据格式。
	MigrateFrom *int
	// Host 处理存储以外的请求，例如 host/generate，留空时这些请求都失败。
	Host func(ctx context.Context, method string, params json.RawMessage) (any, error)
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
	granted := []string{plugin.PermissionStorage}
	if o.Users {
		granted = append(granted, plugin.PermissionUsers)
	}
	err := s.conn.Call(t.Context(), plugin.MethodInitialize, plugin.InitializeParams{
		Protocol: plugin.ProtocolVersion, Host: "plugintest", Config: o.Config, DataDir: cmp.Or(o.DataDir, t.TempDir()),
		Features: []string{plugin.FeatureStorage}, Granted: granted, MigrateFrom: o.MigrateFrom,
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
