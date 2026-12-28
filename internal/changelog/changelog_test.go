package changelog

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestGroupChanges(t *testing.T) {
	list, err := Read(fstest.MapFS{
		"changelog/0.2.9/2026-11-01-old.md":     {Data: []byte("### 变化\n- 旧版本")},
		"changelog/0.2.10/2026-11-03-chat.md":   {Data: []byte("### 修复\n- 输入框不再跳动")},
		"changelog/0.2.10/2026-11-02-speech.md": {Data: []byte("### 修复\n- 语音能暂停了\n### 新增\n- 可以换音色")},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "## 0.2.10（2026-11-03）\n\n### 新增\n\n- 可以换音色\n\n### 修复\n\n- 语音能暂停了\n- 输入框不再跳动\n\n## 0.2.9"
	if got := Markdown(list); !strings.Contains(got, want) {
		t.Fatalf("更新顺序或栏目不正确：%s", got)
	}
}

func TestRejectUnreadableChanges(t *testing.T) {
	for path, body := range map[string]string{
		"changelog/0.2.01/2026-12-01-example.md": "### 新增\n- 示例",
		"changelog/0.2.1/2026-02-30-example.md":  "### 新增\n- 示例",
		"changelog/0.2.1/2026-12-01-empty.md":    "### 修复\n- ",
		"changelog/0.2.1/2026-12-01-wrong.md":    "## 0.2.2\n- 不允许插入版本标题",
		"changelog/0.2.1/2026-12-01-lost.md":     "### 新增\n- 一句话\n这行在通知里会丢失",
	} {
		if _, err := Read(fstest.MapFS{path: {Data: []byte(body)}}); err == nil {
			t.Errorf("应拒绝 %s", path)
		}
	}
}

func TestRejectLinkedReleaseDirectories(t *testing.T) {
	for _, files := range []fstest.MapFS{
		{
			"changelog":                           {Data: []byte("outside"), Mode: fs.ModeSymlink},
			"outside/0.2.1/2026-12-01-example.md": {Data: []byte("### 新增\n- 示例")},
		},
		{
			"changelog/0.2.1":               {Data: []byte("../outside"), Mode: fs.ModeSymlink},
			"outside/2026-12-01-example.md": {Data: []byte("### 新增\n- 示例")},
		},
	} {
		if _, err := Read(files); err == nil || !strings.Contains(err.Error(), "普通目录") {
			t.Errorf("不能读取链接的发布目录：%v", err)
		}
	}
}

func TestNextVersion(t *testing.T) {
	for bump, want := range map[string]string{"": "0.2.10", "patch": "0.2.10", "minor": "0.3.0", "major": "1.0.0"} {
		if got, err := Next("0.2.9", bump); err != nil || got != want {
			t.Errorf("%s 得到 %q, %v；期望 %s", bump, got, err, want)
		}
	}
}

func TestNextReleaseUsesHighestVersion(t *testing.T) {
	versions := slices.Values([]string{"0.2.10", "0.2.9", "0.1.19"})
	if got, err := NextRelease(versions, ""); err != nil || got != "0.2.11" {
		t.Fatalf("下一版为 %q, %v；期望 0.2.11", got, err)
	}
}
