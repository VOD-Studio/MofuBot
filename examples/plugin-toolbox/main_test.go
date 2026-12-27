package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/plugintest"
)

func newToolbox(t *testing.T) *toolbox {
	t.Helper()
	b := &toolbox{}
	if err := b.init(t.Context(), nil, plugin.InitializeParams{Config: config}); err != nil {
		t.Fatal(err)
	}
	return b
}

var config = map[string]any{"sides": 6.0, "fortunes": "大吉，中吉，小吉，末吉，平，凶，大凶", "zone": 8.0}

func TestDice(t *testing.T) {
	b := newToolbox(t)
	for args, want := range map[string]string{
		"":         `^点数 \d，合计 \d$`,
		"2d20":     `^点数 \d+、\d+，合计 \d+$`,
		"d20+3":    `^点数 \d+，加值 \+3，合计 \d+$`,
		"1D6 - 10": `^点数 \d，加值 -10，合计 -\d$`,
	} {
		if got, err := b.dice(t.Context(), args, plugin.Scope{}); err != nil || !regexp.MustCompile(want).MatchString(got.Text) {
			t.Errorf("%q：%q %v", args, got.Text, err)
		}
	}
	for _, args := range []string{"两个", "2d", "21d6", "1d1", "2d6+"} {
		if got, err := b.dice(t.Context(), args, plugin.Scope{}); err == nil {
			t.Errorf("%q 不应接受：%q", args, got.Text)
		}
	}
}

func TestFortuneStaysForTheDay(t *testing.T) {
	b := newToolbox(t)
	now := time.Date(2026, 1, 1, 16, 0, 0, 0, time.UTC) // 东八区的一月二日零点
	who := plugin.Scope{SiteID: "s", Speaker: "user:1"}
	for h := range 24 {
		if got, want := b.fortune(who, now.Add(time.Duration(h)*time.Hour)), b.fortune(who, now); got != want {
			t.Fatalf("同一天的签变了：%s %s", got, want)
		}
	}
	seen := map[string]bool{}
	for d := range 60 {
		seen[b.fortune(who, now.AddDate(0, 0, d))] = true
	}
	if len(seen) != len(b.fortunes) {
		t.Errorf("换一天应能抽到别的签：%v", seen)
	}
}

func TestMemos(t *testing.T) {
	dir, store := t.TempDir(), t.TempDir()
	old := `{"s/user:1":["周六浇水"],"s/user:2":["交房租"]}`
	if err := os.WriteFile(filepath.Join(dir, "notes.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	alice, bob := plugin.Scope{SiteID: "s", Speaker: "user:1"}, plugin.Scope{SiteID: "s", Speaker: "user:2"}
	run := func(s *plugintest.Session, who plugin.Scope, args, want string) {
		t.Helper()
		got, err := s.Command(t.Context(), who, "memo", args)
		if err != nil && err.Error() != want || err == nil && got.Text != want {
			t.Errorf("/memo %s：%q %v", args, got.Text, err)
		}
	}
	t.Run("搬来旧的备忘", func(t *testing.T) {
		s := plugintest.Start(t, newPlugin(), plugintest.Options{Config: config, DataDir: dir, StoreDir: store, MigrateFrom: new(int)})
		run(s, alice, "", "1. 周六浇水")
		run(s, alice, "买猫粮", "已记下")
		run(s, bob, "", "1. 交房租")
	})
	t.Run("重启后还在", func(t *testing.T) {
		s := plugintest.Start(t, newPlugin(), plugintest.Options{Config: config, StoreDir: store})
		run(s, alice, "", "1. 周六浇水\n2. 买猫粮")
		run(s, alice, "del 1", "删掉了")
		run(s, alice, "del 2", "没有这一条，发 /memo 看序号")
		run(s, alice, "", "1. 买猫粮")
		run(s, plugin.Scope{SiteID: "s"}, "谁的", "不知道是谁要记备忘")
		run(s, plugin.Scope{SiteID: "s"}, "", "还没有备忘")
		if got, err := s.Tool(t.Context(), bob, "list_notes", struct{}{}); err != nil || got.Text != "1. 交房租" {
			t.Errorf("%+v %v", got, err)
		}
	})
}
