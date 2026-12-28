// Command mofubot 启动 MofuBot 服务。
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // 精简镜像可能不带时区数据

	"github.com/VOD-Studio/mofubot"
	"github.com/VOD-Studio/mofubot/conformance"
	"github.com/VOD-Studio/mofubot/internal/adminclient"
	"github.com/VOD-Studio/mofubot/internal/app"
	"github.com/VOD-Studio/mofubot/internal/config"
	"github.com/VOD-Studio/mofubot/internal/exam"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/internal/updater"
)

// build 是构建时的提交，由构建参数注入。版本号取自更新日志。
var build string

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "mofubot:", err)
		stop()
		os.Exit(1)
	}
}

const usage = `用法:
  mofubot serve              启动服务（默认）
  mofubot updater            启动独立的容器更新器（运行在辅助容器内）
  mofubot site add <名称>    登记一个网站并输出站点密钥
  mofubot check <名称>       检查一个已连接的网站是否符合接入协议
  mofubot exam <名称> [题目] 用固定的题目检查回答质量，会消耗模型额度
  mofubot health             检查本机服务是否正常
  mofubot version            输出版本`

func run(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("mofubot", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprintln(fs.Output(), usage) }
	if err := fs.Parse(args); err != nil {
		return err
	}
	switch cmd := fs.Arg(0); cmd {
	case "version":
		fmt.Println(strings.TrimSpace(mofubot.Version() + " " + build))
		return nil
	case "updater":
		return runUpdater(ctx)
	case "health":
		return runHealth(ctx, fs.Args()[1:])
	case "", "serve", "site", "check", "exam":
		cfg, err := config.Load(os.Getenv)
		if err != nil {
			return err
		}
		cfg.Version, cfg.Build = mofubot.Version(), build
		switch cmd {
		case "check":
			return check(ctx, cfg, fs.Args()[1:])
		case "exam":
			return takeExam(ctx, cfg, fs.Args()[1:], os.Stdout)
		case "site":
			return addSite(ctx, cfg, fs.Args()[1:])
		}
		return serve(ctx, cfg)
	default:
		return fmt.Errorf("未知命令 %q\n%s", cmd, usage)
	}
}

func localURL(addr string) string {
	if addr[0] == ':' {
		addr = "127.0.0.1" + addr
	}
	return "http://" + addr
}

// endpoint 返回正在运行的 MofuBot 的地址。
func endpoint(cfg *config.Config) string {
	return cmp.Or(os.Getenv("MOFUBOT_ENDPOINT"), localURL(cfg.Addr))
}

// examRuns 是每道题做的次数，模型的回答每次略有不同。
const examRuns = 3

// takeExam 做一遍题目。有题目文件时把结果存在旁边，下次与它对照。
func takeExam(ctx context.Context, cfg *config.Config, args []string, out io.Writer) error {
	if len(args) < 1 || len(args) > 2 {
		return errors.New(usage)
	}
	chats, err := exam.Chats()
	if err != nil {
		return err
	}
	var paper exam.Paper
	var before []exam.Result
	saved := ""
	if len(args) == 2 {
		if err := readJSON(args[1], &paper); err != nil {
			return err
		}
		saved = strings.TrimSuffix(args[1], ".json") + ".result.json"
		if err := readJSON(saved, &before); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	paper.Chats = append(chats, paper.Chats...)
	c := adminclient.Client{Endpoint: endpoint(cfg), Token: cfg.AdminToken, HTTP: &http.Client{Timeout: 5 * time.Minute}}
	results, err := exam.Run(ctx, c, args[0], paper, examRuns)
	if err != nil {
		return err
	}
	graded, passed := 0, 0
	for _, r := range results {
		if r.Spoke != nil {
			fmt.Fprintf(out, "○ 观察 %d/%d 次接话：%s\n", *r.Spoke, r.Runs, r.Name)
			continue
		}
		graded++
		mark := "✗"
		if *r.Passed == r.Runs {
			mark = "✓"
			passed++
		}
		fmt.Fprintf(out, "%s %d/%d %s\n", mark, *r.Passed, r.Runs, r.Name)
		if r.Note != "" {
			fmt.Fprintln(out, "      ", r.Note)
		}
	}
	fmt.Fprintf(out, "\n%d 道计分题里 %d 道每次都通过；%d 道观察题不计分\n", graded, passed, len(results)-graded)
	better, worse := exam.Compare(before, results)
	for _, name := range better {
		fmt.Fprintln(out, "比上次好：", name)
	}
	for _, name := range worse {
		fmt.Fprintln(out, "比上次差：", name)
	}
	if saved == "" {
		return nil
	}
	raw, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(saved, append(raw, '\n'), 0o600)
}

func readJSON(path string, out any) error {
	raw, err := os.ReadFile(path) // #nosec G304 -- 由使用命令的人指定
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s：%w", path, err)
	}
	return nil
}

func check(ctx context.Context, cfg *config.Config, args []string) error {
	if len(args) != 1 {
		return errors.New(usage)
	}
	problems, err := conformance.Check(ctx, conformance.Target{Endpoint: endpoint(cfg), AdminToken: cfg.AdminToken, SiteName: args[0]})
	if err != nil {
		return err
	}
	for _, p := range problems {
		fmt.Println("✗", p)
	}
	if len(problems) > 0 {
		return fmt.Errorf("发现 %d 个问题", len(problems))
	}
	fmt.Printf("✓ %s 符合接入协议\n", args[0])
	return nil
}

func runHealth(ctx context.Context, args []string) error {
	if len(args) > 1 {
		return errors.New(usage)
	}
	updaterMode := len(args) == 1 && args[0] == "updater"
	if len(args) == 1 && !updaterMode {
		return errors.New(usage)
	}
	// 镜像内置的 HEALTHCHECK 只运行 mofubot health，更新器容器靠只有更新器才读的变量识别。
	// MOFUBOT_UPDATER_TOKEN 主服务也会设置，不能作为标志，否则主服务会被探测到 :8791 而报不健康。
	if !updaterMode && updaterEnvSet(os.Getenv) {
		updaterMode = true
	}
	if updaterMode {
		return health(ctx, cmp.Or(strings.TrimSpace(os.Getenv("MOFUBOT_UPDATER_ADDR")), ":8791"))
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	return health(ctx, cfg.Addr)
}

// updaterEnvSet 报告是否设置了只有 mofubot updater 才读取的变量。
func updaterEnvSet(getenv func(string) string) bool {
	for _, key := range []string{"MOFUBOT_UPDATER_ADDR", "MOFUBOT_UPDATER_CONTAINER", "MOFUBOT_UPDATER_HEALTH_URL", "MOFUBOT_UPDATER_IMAGE_REPO", "MOFUBOT_UPDATER_DOCKER_SOCK"} {
		if strings.TrimSpace(getenv(key)) != "" {
			return true
		}
	}
	return false
}

func health(ctx context.Context, addr string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, localURL(addr)+"/healthz", nil)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Transport: &http.Transport{Proxy: nil}}).Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("健康检查返回 %s", resp.Status)
	}
	return nil
}

func addSite(ctx context.Context, cfg *config.Config, args []string) error {
	if len(args) != 2 || args[0] != "add" {
		return errors.New(usage)
	}
	db, err := store.Open(ctx, filepath.Join(cfg.DataDir, "mofubot.db"))
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	created, key, err := site.NewService(db, nil).Create(ctx, args[1])
	if err != nil {
		return err
	}
	fmt.Printf("站点 ID：%s\n站点密钥（只显示一次）：%s\n", created.ID, key)
	return nil
}

func serve(ctx context.Context, cfg *config.Config) error {
	cfg.Logs.Echo = os.Stderr
	slog.SetDefault(slog.New(cfg.Logs))
	a, err := app.New(ctx, cfg)
	if err != nil {
		return err
	}
	background, stop := context.WithCancel(ctx)
	defer stop()
	go a.Run(background)
	requests, cut := context.WithCancel(context.WithoutCancel(ctx))
	defer cut()
	server := &http.Server{
		Addr: cfg.Addr, Handler: a.Handler, ReadHeaderTimeout: 10 * time.Second,
		BaseContext: func(net.Listener) context.Context { return requests },
	}
	errc := make(chan error, 1)
	go func() { errc <- server.ListenAndServe() }()
	slog.Info("MofuBot 已启动", "addr", cfg.Addr, "version", cfg.Version, "build", build, "data", cfg.DataDir)
	select {
	case err := <-errc:
		return errors.Join(err, a.Close(context.WithoutCancel(ctx)))
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	// 普通请求一秒内足以完成；网站的长轮询和聊天窗口的事件流不会自行结束，需要主动断开。
	time.AfterFunc(time.Second, cut)
	return errors.Join(server.Shutdown(shutdown), a.Close(shutdown))
}

func runUpdater(ctx context.Context) error {
	cfg, err := updater.LoadConfig(os.Getenv)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           updater.New(cfg),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- server.ListenAndServe() }()
	slog.Info("MofuBot 更新器已启动", "addr", cfg.Addr, "container", cfg.Container, "repo", cfg.ImageRepo)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return server.Shutdown(shutdown)
}
