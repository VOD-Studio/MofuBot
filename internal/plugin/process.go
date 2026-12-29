package plugin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/child"
	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	initTimeout = 20 * time.Second
	// migrateTimeout 是更新数据格式的时限，数据多时会慢。
	migrateTimeout = 5 * time.Minute
	stopGrace      = 3 * time.Second
	logLines       = 200
	memoryEvery    = 5 * time.Second
)

// process 是一个正在运行的插件进程。
type process struct {
	conn      *rpc.Conn
	caps      plugin.Capabilities
	moderates bool
	cmd       *exec.Cmd
	in        io.Closer
	done      chan struct{}
	err       error
}

// launch 启动插件并完成初始化。
func launch(ctx context.Context, dir string, m *plugin.Manifest, params plugin.InitializeParams, timeout time.Duration, memory int, stderr io.Writer, h rpc.Handler) (*process, error) {
	if err := os.MkdirAll(params.DataDir, 0o700); err != nil {
		return nil, err
	}
	args := command(m)
	program := args[0]
	if strings.HasPrefix(program, "./") {
		program = filepath.Join(dir, program)
	}
	cmd := exec.Command(program, args[1:]...) // #nosec G204 -- 安装插件即信任它的程序，只有管理员可以安装
	cmd.Dir = dir
	cmd.Env = child.Environ(params.DataDir)
	cmd.Stderr = stderr
	// 子进程可能继承标准错误而不退出，不能让 Wait 一直等待。
	cmd.WaitDelay = time.Second
	child.Isolate(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("启动失败: %w", err)
	}
	p := &process{conn: rpc.New(out, in, h), cmd: cmd, in: in, done: make(chan struct{})}
	p.moderates = slices.Contains(params.Granted, plugin.PermissionChatModerate)
	over := make(chan struct{})
	if memory > 0 {
		go p.limit(memory, over)
	}
	go func() {
		defer close(p.done)
		readErr := p.conn.Run(context.WithoutCancel(ctx))
		// 输出关闭后进程可能仍在运行，留着它会占用资源并与重启后的进程冲突。
		timer := time.AfterFunc(stopGrace, func() { child.Kill(cmd) })
		if readErr != nil {
			child.Kill(cmd)
		}
		p.err = cmd.Wait()
		timer.Stop()
		// 主进程退出后清理它留下的子进程。
		child.Kill(cmd)
		if readErr != nil {
			p.err = readErr
		}
		select {
		case <-over:
			p.err = fmt.Errorf("占用的内存超过了 %d MB，已经停下", memory)
		default:
		}
	}()
	initCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := p.conn.Call(initCtx, plugin.MethodInitialize, params, &p.caps); err != nil {
		p.stop()
		if initCtx.Err() != nil && ctx.Err() == nil {
			return nil, fmt.Errorf("初始化超过 %s 没有完成", timeout)
		}
		if errors.Is(err, rpc.ErrClosed) {
			return nil, fmt.Errorf("启动后立即退出（%v），原因见日志", p.err)
		}
		return nil, fmt.Errorf("初始化失败: %w", err)
	}
	if err := validateCapabilities(&p.caps); err != nil {
		p.stop()
		return nil, err
	}
	return p, nil
}

// stop 先关闭输入让插件自行退出，超时后强制结束。
func (p *process) stop() {
	_ = p.in.Close()
	select {
	case <-p.done:
	case <-time.After(stopGrace):
		child.Kill(p.cmd)
		<-p.done
	}
}

// limit 看着插件占用的内存，超过时停下它并关闭 over。只看插件自己的进程，读不到时不管，例如不在 Linux 上。
func (p *process) limit(memory int, over chan struct{}) {
	tick := time.NewTicker(memoryEvery)
	defer tick.Stop()
	for {
		select {
		case <-p.done:
			return
		case <-tick.C:
		}
		raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/statm", p.cmd.Process.Pid))
		if err != nil {
			return
		}
		var size, resident int64
		if _, err := fmt.Sscan(string(raw), &size, &resident); err == nil && resident*int64(os.Getpagesize()) > int64(memory)<<20 {
			close(over)
			child.Kill(p.cmd)
			return
		}
	}
}
