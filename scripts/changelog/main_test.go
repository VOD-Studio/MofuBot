package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	historical = "changelog/0.2.2/2026-12-26-admin.md"
	voice      = "2026-12-27-voice.md"
	stop       = "2026-12-27-stop.md"
	voiceNote  = "### 新增\n\n- 现在可以试听了。\n"
	stopNote   = "### 修复\n\n- 离开页面后不再继续播放。\n"
	upgrade    = "### 升级提醒\n\n- 升级前先更新接入端。\n"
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
	for _, key := range []string{"BUMP", "KIND", "NAME", "TEXT", "SQUASH_TITLE"} {
		t.Setenv(key, "")
	}
	gitOK(t, "init", "--quiet", "--template=", "-b", "main")
	writeNote(t, historical, "### 修复\n\n- 标题不再跳动。[详情](../../docs/title.md)\n")
	commit(t, "fix(web): 稳定标题位置")
	gitOK(t, "branch", "baseline")
}

func gitOK(t *testing.T, args ...string) string {
	t.Helper()
	out, err := git(args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return out
}

func writeNote(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commit(t *testing.T, title string) {
	t.Helper()
	gitOK(t, "add", "--", ".")
	gitOK(t, "commit", "-qm", title)
}

func remove(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

func runOK(t *testing.T, want string, args ...string) {
	t.Helper()
	if out, err := run(args); err != nil || out != want {
		t.Fatalf("%v 得到 %q, %v；期望 %q", args, out, err, want)
	}
}

func reject(t *testing.T, reason string, args ...string) {
	t.Helper()
	if out, err := run(args); out != "" || err == nil || !strings.Contains(err.Error(), reason) {
		t.Fatalf("%v 得到 %q, %v；应拒绝并说明 %s", args, out, err, reason)
	}
}

func TestCreateWithoutBaseline(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("BUMP", "minor")
	t.Setenv("KIND", "升级提醒")
	t.Setenv("NAME", "format-v2")
	t.Setenv("TEXT", "升级前先更新接入端。")
	root, err := os.OpenRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	now := time.Date(2026, 12, 27, 1, 2, 3, 0, time.UTC)
	path := "changes/2026-12-27-format-v2.md"
	if out, err := create(root, now); out != path+"\n" || err != nil {
		t.Fatalf("新建纸条得到 %q，%v", out, err)
	}
	t.Setenv("TEXT", "不应覆盖")
	if _, err := create(root, now); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("同名文件不能被覆盖：%v", err)
	}
	if body, err := os.ReadFile(path); err != nil || string(body) != "<!-- bump: minor -->\n\n"+upgrade {
		t.Fatalf("纸条内容为 %q，%v", body, err)
	}
	reject(t, "用法", "--new", "baseline")
}

func TestParallelAndStackedFeaturePRs(t *testing.T) {
	repository(t)
	t.Setenv("KIND", "新增")
	t.Setenv("NAME", "voice")
	t.Setenv("TEXT", "现在可以试听了。")
	if path, err := run([]string{"--new"}); err != nil || !strings.HasPrefix(path, "changes/") || !strings.HasSuffix(path, "-voice.md\n") {
		t.Fatalf("新建纸条得到 %q，%v", path, err)
	}
	writeNote(t, "web/voice.ts", "export const listen = true;")
	commit(t, "feat(web): 支持试听")
	gitOK(t, "branch", "first-feature")
	runOK(t, "", "--check", "baseline")

	gitOK(t, "switch", "-qc", "second-feature", "baseline")
	writeNote(t, "changes/"+stop, stopNote)
	writeNote(t, "web/stop.ts", "export const stop = true;")
	commit(t, "fix(web): 离开时停止播放")
	runOK(t, "", "--check", "baseline")
	gitOK(t, "merge", "--quiet", "--no-edit", "first-feature")
	runOK(t, "", "--check", "first-feature")
	runOK(t, "", "--check", "baseline")
	runOK(t, "0.2.2\n", "--version")
	runOK(t, "### 修复\n\n- 标题不再跳动。[详情](https://github.com/VOD-Studio/MofuBot/blob/v0.2.2/docs/title.md)\n")
	runOK(t, "# 更新日志\n\n## 0.2.2（2026-12-26）\n\n### 修复\n\n- 标题不再跳动。[详情](../../docs/title.md)\n", "--all")
}

func TestPrepareAndCheckWholeArchive(t *testing.T) {
	for _, tc := range []struct{ bump, want string }{{"", "0.2.3"}, {"minor", "0.3.0"}, {"major", "1.0.0"}} {
		t.Run(tc.want, func(t *testing.T) {
			repository(t)
			first := voiceNote
			if tc.bump != "" {
				first = "<!-- bump: " + tc.bump + " -->\r\n\r\n" + strings.ReplaceAll(voiceNote, "\n", "\r\n")
			}
			writeNote(t, "changes/"+voice, first)
			writeNote(t, "changes/"+stop, stopNote)
			commit(t, "docs: 保存待发纸条")
			gitOK(t, "branch", "pending")
			runOK(t, tc.want+"\n", "--prepare")
			if staged := gitOK(t, "diff", "--cached", "--name-only", "HEAD"); staged != "" {
				t.Fatalf("归档不应暂存文件：%s", staged)
			}
			for name, want := range map[string]string{voice: first, stop: stopNote} {
				if _, err := os.Lstat("changes/" + name); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("归档后仍存在 %s：%v", name, err)
				}
				if body, err := os.ReadFile("changelog/" + tc.want + "/" + name); err != nil || string(body) != want {
					t.Fatalf("归档改变了 %s 的内容：%q，%v", name, body, err)
				}
			}
			runOK(t, tc.want+"\n", "--check", "HEAD")
			runOK(t, tc.want+"\n", "--version")
			runOK(t, "### 新增\n\n- 现在可以试听了。\n\n### 修复\n\n- 离开页面后不再继续播放。\n")
			commit(t, "chore(release): 整理待发纸条")
			runOK(t, tc.want+"\n", "--check", "pending")
			runOK(t, "", "--prepare")
		})
	}
}

func TestEmptyAndNonProductChangesDoNotRelease(t *testing.T) {
	repository(t)
	runOK(t, "", "--prepare")
	if err := os.Mkdir("changes", 0o755); err != nil {
		t.Fatal(err)
	}
	runOK(t, "", "--prepare")
	for path, title := range map[string]string{
		"site/page.astro": "feat(site): 增加说明页", "cover/service.py": "fix(cover): 修正参数",
		"docs/operations.md": "docs: 说明升级步骤", ".github/workflows/ci.yml": "ci: 调整工作流",
		"internal/app/example_test.go": "fix(app): 更新测试用例",
	} {
		writeNote(t, path, "内容")
		commit(t, title)
	}
	runOK(t, "", "--check", "baseline")
}

func TestSquashTitleUsesProductDiff(t *testing.T) {
	repository(t)
	t.Setenv("SQUASH_TITLE", "feat(web): 支持试听")
	writeNote(t, "site/page.astro", "说明")
	commit(t, "docs: 补齐说明")
	runOK(t, "", "--check", "baseline")

	writeNote(t, "web/voice.ts", "export const listen = true;")
	commit(t, "refactor(web): 接入试听")
	reject(t, "更新说明", "--check", "baseline")
	writeNote(t, "changes/"+voice, voiceNote)
	runOK(t, "", "--check", "baseline")
	t.Setenv("SQUASH_TITLE", "feat(web)!: 改用新的接入格式")
	reject(t, "升级提醒", "--check", "baseline")

	remove(t, "web/voice.ts")
	commit(t, "refactor(web): 移除试听入口")
	runOK(t, "", "--check", "baseline")
}

func TestOldPendingCannotSatisfyCommits(t *testing.T) {
	repository(t)
	writeNote(t, "changes/"+voice, "<!-- bump: minor -->\n\n"+voiceNote)
	writeNote(t, "changes/2026-12-27-old-upgrade.md", upgrade)
	commit(t, "docs: 保存以前的待发纸条")
	gitOK(t, "branch", "pending")
	writeNote(t, "web/voice.ts", "export const listen = true;")
	commit(t, "feat(web): 支持试听")
	reject(t, "更新说明", "--check", "pending")
	writeNote(t, "changes/"+stop, stopNote)
	runOK(t, "", "--check", "pending")
	writeNote(t, "protocol/change.go", "package protocol")
	commit(t, "feat(protocol)!: 更换接入格式")
	reject(t, "升级提醒", "--check", "pending")
	writeNote(t, "changes/2026-12-27-new-upgrade.md", upgrade)
	reject(t, "升级提醒", "--check", "pending")
	writeNote(t, "changes/"+stop, "<!-- bump: minor -->\n\n"+stopNote)
	runOK(t, "", "--check", "pending")
}

func TestRejectInvalidPending(t *testing.T) {
	for _, tc := range []struct{ name, body, reason string }{
		{voice, "### 新增\n- 提醒\n- 待办", "只写一条"},
		{voice, "### 新增\n- 提醒\n### 修复\n- 待办", "只写一条"},
		{voice, "### 改进\n- 提醒", "归入「变化」"},
		{voice, "### 新增\n- ", "用 - 写一条"},
		{"2026-02-30-impossible.md", voiceNote, "日期不正确"},
		{"README.md", voiceNote, "文件名"},
		{"nested/" + voice, voiceNote, "不允许嵌套"},
	} {
		t.Run(tc.name+tc.body, func(t *testing.T) {
			repository(t)
			writeNote(t, "changes/"+tc.name, tc.body)
			reject(t, tc.reason, "--check", "baseline")
		})
	}
}

func TestConflictingBumpsPreventBothChecks(t *testing.T) {
	repository(t)
	writeNote(t, "changes/"+voice, "<!-- bump: minor -->\n\n"+voiceNote)
	writeNote(t, "changes/"+stop, "<!-- bump: major -->\n\n"+stopNote)
	commit(t, "docs: 保存不同升级要求")
	reject(t, "不同的升级方式", "--check", "baseline")
	reject(t, "不同的升级方式", "--prepare")
	if _, err := os.Stat("changes/" + voice); err != nil {
		t.Fatalf("校验失败时不应移动纸条：%v", err)
	}
}

func TestHistoryAndMergedPendingAreImmutable(t *testing.T) {
	for _, tc := range []struct{ name, path, reason string }{
		{"编辑历史", historical, "历史版本"},
		{"写入历史目录", "changelog/0.2.2/" + voice, "历史版本"},
		{"预先编号", "changelog/0.2.3/" + voice, "不得预先编号"},
		{"覆盖纸条", "changes/" + voice, "不得改动或丢弃"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repository(t)
			base := "baseline"
			if strings.HasPrefix(tc.path, "changes/") {
				writeNote(t, tc.path, voiceNote)
				commit(t, "docs: 保存待发纸条")
				gitOK(t, "branch", "pending")
				base = "pending"
			}
			writeNote(t, tc.path, stopNote)
			commit(t, "docs: 修改更新说明")
			reject(t, tc.reason, "--check", base)
		})
	}
	t.Run("删除纸条", func(t *testing.T) {
		repository(t)
		writeNote(t, "changes/"+voice, voiceNote)
		commit(t, "docs: 保存待发纸条")
		remove(t, "changes/"+voice)
		reject(t, "不得改动或丢弃", "--check", "HEAD")
	})
	t.Run("工作区不能掩盖已提交的历史改动", func(t *testing.T) {
		repository(t)
		original := gitOK(t, "show", "baseline:"+historical)
		writeNote(t, historical, voiceNote)
		commit(t, "docs: 修改历史")
		writeNote(t, historical, original)
		reject(t, "历史版本", "--check", "baseline")
	})
}

func TestRejectStaleAndMixedArchives(t *testing.T) {
	for _, tc := range []struct{ name, updatedPath, body, reason string }{
		{"改写纸条", "changelog/0.2.3/" + voice, voiceNote + "\n", "必须原样"},
		{"漏掉纸条", "changelog/0.2.3/" + stop, "", "必须原样"},
		{"混入新纸条", "changelog/0.2.3/2026-12-28-new.md", voiceNote, "必须原样"},
		{"同时新增待发纸条", "changes/2026-12-28-new.md", voiceNote, "不得留下或混入"},
		{"额外版本", "changelog/0.2.4/" + voice, voiceNote, "一个版本"},
		{"额外未跟踪文件", "docs/extra.md", "不应随归档发布", "其他改动"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repository(t)
			writeNote(t, "changes/"+voice, voiceNote)
			writeNote(t, "changes/"+stop, stopNote)
			commit(t, "docs: 保存待发纸条")
			runOK(t, "0.2.3\n", "--prepare")
			if tc.body == "" {
				remove(t, tc.updatedPath)
			} else {
				writeNote(t, tc.updatedPath, tc.body)
			}
			reject(t, tc.reason, "--check", "HEAD")
		})
	}
	t.Run("过期归档", func(t *testing.T) {
		repository(t)
		writeNote(t, "changes/"+voice, voiceNote)
		commit(t, "docs: 保存待发纸条")
		gitOK(t, "branch", "old-pending")
		writeNote(t, "changes/"+stop, stopNote)
		commit(t, "docs: 增加最新纸条")
		gitOK(t, "branch", "new-pending")
		gitOK(t, "switch", "--quiet", "old-pending")
		runOK(t, "0.2.3\n", "--prepare")
		commit(t, "chore(release): 整理过期纸条")
		reject(t, "基线的全部待发纸条", "--check", "new-pending")
	})
	t.Run("跳号", func(t *testing.T) {
		repository(t)
		writeNote(t, "changes/"+voice, voiceNote)
		commit(t, "docs: 保存待发纸条")
		runOK(t, "0.2.3\n", "--prepare")
		if err := os.Rename("changelog/0.2.3", "changelog/0.2.4"); err != nil {
			t.Fatal(err)
		}
		reject(t, "期望版本 0.2.3", "--check", "HEAD")
	})
	t.Run("混入已提交的产品改动", func(t *testing.T) {
		repository(t)
		writeNote(t, "changes/"+voice, voiceNote)
		commit(t, "docs: 保存待发纸条")
		gitOK(t, "branch", "pending")
		runOK(t, "0.2.3\n", "--prepare")
		writeNote(t, "web/voice.ts", "export const listen = true;")
		commit(t, "feat(web): 支持试听")
		reject(t, "其他改动", "--check", "pending")
	})
}

func TestRejectUnsafePathsAndDirtyPreparation(t *testing.T) {
	t.Run("changes 不是目录", func(t *testing.T) {
		repository(t)
		writeNote(t, "changes", voiceNote)
		reject(t, "普通目录", "--new")
		reject(t, "普通目录", "--check", "baseline")
	})
	t.Run("changes 链接", func(t *testing.T) {
		repository(t)
		if err := os.Symlink(t.TempDir(), "changes"); err != nil {
			t.Fatal(err)
		}
		reject(t, "普通目录", "--new")
		reject(t, "普通目录", "--check", "baseline")
		commit(t, "docs: 放入目录链接")
		reject(t, "符号链接", "--check", "HEAD")
	})
	t.Run("纸条链接", func(t *testing.T) {
		repository(t)
		external := filepath.Join(t.TempDir(), voice)
		writeNote(t, external, voiceNote)
		if err := os.Mkdir("changes", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(external, "changes/"+voice); err != nil {
			t.Fatal(err)
		}
		reject(t, "普通文件", "--check", "baseline")
		commit(t, "docs: 放入纸条链接")
		reject(t, "符号链接", "--prepare")
	})
	t.Run("未提交的纸条不能归档", func(t *testing.T) {
		repository(t)
		writeNote(t, "changes/"+voice, voiceNote)
		reject(t, "干净的工作区", "--prepare")
		runOK(t, "", "--check", "HEAD")
	})
}
