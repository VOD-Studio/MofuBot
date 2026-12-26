package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/changelog"
)

// 在独立仓库中模拟 main 与 PR，不依赖运行测试时的分支、用户配置或网络。
func repository(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_AUTHOR_NAME", "CI")
	t.Setenv("GIT_AUTHOR_EMAIL", "ci@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "CI")
	t.Setenv("GIT_COMMITTER_EMAIL", "ci@example.invalid")
	if _, err := git("init", "--quiet", "--template="); err != nil {
		t.Fatal(err)
	}
	change(t, "changelog/0.2.2/2026-12-26-admin.md", "### 修复\n\n- 标题不再跳动。\n", "fix(web): 稳定标题位置")
	if _, err := git("branch", "baseline"); err != nil {
		t.Fatal(err)
	}
}

func change(t *testing.T, path, body, title string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "--", "."}, {"commit", "-qm", title}} {
		if _, err := git(args...); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReleasePlan(t *testing.T) {
	for bump, want := range map[string]string{"": "0.2.3", "minor": "0.3.0", "major": "1.0.0"} {
		t.Run(want, func(t *testing.T) {
			repository(t)
			t.Setenv("BUMP", bump)
			t.Setenv("KIND", "新增")
			t.Setenv("NAME", "voice")
			t.Setenv("TEXT", "现在可以试听了。")
			args := []string{"--new", "baseline"}
			if err := run(args); err != nil {
				t.Fatal(err)
			}
			change(t, "web/voice.ts", "export const listen = true;", "feat(web): 支持试听")
			t.Setenv("BUMP", "")
			t.Setenv("KIND", "修复")
			t.Setenv("NAME", "stop")
			t.Setenv("TEXT", "离开页面后不再继续播放。")
			if err := run(args); err != nil {
				t.Fatal(err)
			}
			if err := run(args); !os.IsExist(err) {
				t.Fatalf("同名文件不能被覆盖：%v", err)
			}
			change(t, "web/stop.ts", "export const stop = true;", "fix(web): 离开时停止播放")
			if err := run([]string{"--check", "baseline"}); err != nil {
				t.Fatal(err)
			}
			list, err := changelog.Read(os.DirFS("."))
			if err != nil {
				t.Fatal(err)
			}
			if len(list) != 2 || list[0].Version != want || !strings.Contains(list[0].Notes, "可以试听") || !strings.Contains(list[0].Notes, "离开页面") || strings.Contains(list[0].Notes, "bump:") {
				t.Fatalf("本次合并应只发 %s，合并两个条目并隐藏升级指令：%v", want, list)
			}
		})
	}
}

func TestNoProductRelease(t *testing.T) {
	repository(t)
	change(t, "site/page.astro", "页面", "feat(site): 增加说明页")
	change(t, "cover/service.py", "# 翻唱", "fix(cover): 修正参数")
	change(t, "docs/operations.md", "文档", "docs: 说明升级步骤")
	change(t, ".github/workflows/ci.yml", "name: CI", "ci: 调整工作流")
	if err := run([]string{"--check", "baseline"}); err != nil {
		t.Fatal(err)
	}
	list, err := changelog.Read(os.DirFS("."))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := changesSince("baseline", list); err != nil || n != 0 {
		t.Fatalf("非主程序合并不应发版：%d %v", n, err)
	}
	change(t, "internal/app/main.go", "package app", "perf(app): 减少启动等待")
	if err := run([]string{"--check", "baseline"}); err == nil || !strings.Contains(err.Error(), "更新说明") {
		t.Fatalf("未拦截没有更新说明的变更：%v", err)
	}
}

func TestBreakingChangeNeedsInstructions(t *testing.T) {
	repository(t)
	change(t, "protocol/change.go", "package protocol", "feat(protocol)!: 更换接入格式")
	change(t, "changelog/0.3.0/2026-12-27-format.md", "<!-- bump: minor -->\n### 变化\n- 接入格式有变化。", "docs: 说明格式变化")
	if err := run([]string{"--check", "baseline"}); err == nil || !strings.Contains(err.Error(), "升级提醒") {
		t.Fatalf("没有拦截缺少升级提醒的变更：%v", err)
	}
	change(t, "changelog/0.3.0/2026-12-27-upgrade.md", "### 升级提醒\n- 升级前先更新接入端。", "docs: 补充升级步骤")
	if err := run([]string{"--check", "baseline"}); err != nil {
		t.Fatal(err)
	}
}

func TestOneChangePerFile(t *testing.T) {
	repository(t)
	change(t, "changelog/0.2.3/2026-12-27-chat.md", "### 新增\n- 提醒\n- 待办", "docs: 说明新功能")
	if err := run([]string{"--check", "baseline"}); err == nil || !strings.Contains(err.Error(), "只写一条") {
		t.Fatalf("没有拦截混在一起的条目：%v", err)
	}
}

func TestStaleOrAmbiguousRelease(t *testing.T) {
	for _, tc := range []struct{ path, reason string }{
		{"0.2.2/2026-12-26-admin.md", "已合并"},
		{"0.2.2/2026-12-27-concurrent.md", "已合并"},
		{"0.2.1/2026-12-27-earlier.md", "一个版本"},
		{"0.2.4/2026-12-27-skipped.md", "期望版本 0.2.3"},
		{"0.3.0/2026-12-27-unrequested.md", "期望版本 0.2.3"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			repository(t)
			change(t, "changelog/"+tc.path, "### 变化\n\n- 不应发布。\n", "docs: 更新说明")
			if err := run([]string{"--check", "baseline"}); err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("应拒绝 %s：%v", tc.path, err)
			}
		})
	}
}
