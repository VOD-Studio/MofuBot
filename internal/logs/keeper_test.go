package logs

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestKeeper(t *testing.T) {
	var echo strings.Builder
	k := &Keeper{Dir: filepath.Join(t.TempDir(), "logs"), Echo: &echo}
	if list, err := k.Recent(Filter{}, 10); err != nil || len(list) != 0 {
		t.Fatalf("没有日志时应为空: %v %v", list, err)
	}
	log := slog.New(k)
	log.Info("连上了", "name", "园艺群", "account", "pf_1")
	log.Warn("连接断开", "account", "pf_1", "error", errors.New("网关\n错误"))
	log.With("plugin", "weather").Error("插件异常")
	log.Debug("看不到")

	list, err := k.Recent(Filter{}, 10)
	if err != nil || len(list) != 3 {
		t.Fatalf("应有 3 条: %v %v", list, err)
	}
	if e := list[0]; e.Level != "error" || e.About["plugin"] != "weather" || e.Source != "logs" {
		t.Fatalf("最新的应在最前，并带有来源: %+v", e)
	}
	for _, c := range []struct {
		f    Filter
		want int
	}{{Filter{Level: "warn"}, 2}, {Filter{Level: "error"}, 1}, {Filter{Text: "WEATHER"}, 1}, {Filter{Text: "园艺"}, 1}, {Filter{Key: "account", Value: "pf_1"}, 2}, {Filter{Text: "没有"}, 0}} {
		if got, err := k.Recent(c.f, 10); err != nil || len(got) != c.want {
			t.Fatalf("%+v 应有 %d 条，得到 %v %v", c.f, c.want, got, err)
		}
	}
	if got, _ := k.Recent(Filter{}, 2); len(got) != 2 || got[1].Level != "warn" {
		t.Fatalf("应只返回最近的两条: %+v", got)
	}
	if strings.Count(echo.String(), "\n") != 3 {
		t.Fatalf("每条日志应占一行:\n%s", echo.String())
	}
}

func TestKeeperDropsOldDays(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	write := func(days int) string {
		name := filepath.Join(dir, now.AddDate(0, 0, -days).Format(time.DateOnly)+suffix)
		if err := os.WriteFile(name, []byte(`{"level":"info","text":"旧的"}`+"\n"+`{"level":"in`), 0o600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	old, kept := write(keepDays), write(keepDays-1)
	k := &Keeper{Dir: dir}
	slog.New(k).Info("今天")
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("过期的日志应已删除: %v", err)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatal(err)
	}
	var seen []string
	if err := k.Each(func(e Entry) error { seen = append(seen, e.Text); return nil }); err != nil || strings.Join(seen, " ") != "旧的 今天" {
		t.Fatalf("应从旧到新读出，并跳过残缺的一行: %v %v", seen, err)
	}
}
