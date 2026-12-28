// 更新说明的本地入口和 CI 发布计划。版本由源码决定，重跑不消耗新版本号。
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/changelog"
)

var (
	shortName     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	visibleCommit = regexp.MustCompile(`(?m)^(feat|fix|perf|revert)(\([^)]+\))?!?: `)
	breaking      = regexp.MustCompile(`(?m)^[a-z]+(\([^)]+\))?!: `)
)

func main() {
	out, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(out)
}

func run(args []string) (string, error) {
	root, err := os.OpenRoot(".")
	if err != nil {
		return "", err
	}
	defer root.Close()
	switch {
	case len(args) == 0, slices.Equal(args, []string{"--version"}), slices.Equal(args, []string{"--all"}):
		list, err := changelog.Read(root.FS())
		if err != nil {
			return "", err
		}
		if len(args) == 0 {
			// GitHub Release 里的相对链接不会指向这个版本的源码。
			return strings.ReplaceAll(list[0].Notes, "](../../", "](https://github.com/VOD-Studio/MofuBot/blob/v"+list[0].Version+"/"), nil
		}
		if args[0] == "--version" {
			return list[0].Version + "\n", nil
		}
		return changelog.Markdown(list), nil
	case slices.Equal(args, []string{"--new"}):
		return create(root, time.Now())
	case slices.Equal(args, []string{"--prepare"}):
		return prepare(root)
	case len(args) == 2 && args[0] == "--check":
		return check(root, args[1])
	default:
		return "", fmt.Errorf("用法：release-notes.sh [--version | --all | --new | --prepare | --check BASE]")
	}
}

func create(root *os.Root, now time.Time) (string, error) {
	var intent string
	switch bump := os.Getenv("BUMP"); bump {
	case "", "patch":
	case "minor", "major":
		intent = "<!-- bump: " + bump + " -->\n\n"
	default:
		return "", fmt.Errorf("升级方式只能是 patch、minor 或 major，收到 %q", bump)
	}
	name := os.Getenv("NAME")
	if name == "" {
		name = now.Format("150405")
	}
	if !shortName.MatchString(name) {
		return "", fmt.Errorf("NAME 只能用小写英文字母、数字和连字符")
	}
	kind := os.Getenv("KIND")
	if kind == "" {
		kind = "变化"
	}
	if !slices.Contains([]string{"新增", "变化", "修复", "升级提醒"}, kind) {
		return "", fmt.Errorf("KIND 请选择新增、变化、修复或升级提醒")
	}
	if err := root.Mkdir("changes", 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	if err := directory(root, "changes"); err != nil {
		return "", err
	}
	name = now.Format(time.DateOnly) + "-" + name + ".md"
	path := "changes/" + name
	file, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	_, err = fmt.Fprintf(file, "%s### %s\n\n- %s\n", intent, kind, os.Getenv("TEXT"))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	return path + "\n", nil
}

func checkCommits(base string, plan releasePlan) error {
	// 官网、翻唱服务和文档单独交付，不因它们的 feat/fix 升主程序版本。
	paths := []string{
		"--", "cmd/mofubot", "internal", "web", "sdk", "protocol", "plugins", "examples/plugin-toolbox",
		"changelog.go", "Dockerfile", ":(exclude)**/*.md", ":(exclude)**/*_test.go",
	}
	titles, err := git(append([]string{"log", "--no-merges", "--format=%s", base + "..HEAD"}, paths...)...)
	if err != nil {
		return err
	}
	// Squash 只保留最终差异和 PR 标题。中间改动又还原的文件不算进这笔提交。
	if title := os.Getenv("SQUASH_TITLE"); visibleCommit.MatchString(title) || breaking.MatchString(title) {
		changed, err := git(append([]string{"diff", "--name-only", "--no-renames", base, "HEAD"}, paths...)...)
		if err != nil {
			return err
		}
		if changed != "" {
			titles += "\n" + title
		}
	}
	if plan.added == 0 && visibleCommit.MatchString(titles) {
		return fmt.Errorf("主程序有用户可见的提交，请用 make changelog 添加更新说明")
	}
	if breaking.MatchString(titles) && (plan.notes.Bump == "" || !plan.notes.HasUpgrade) {
		return fmt.Errorf("不兼容变更需要明确选择 minor 或 major，并写清升级提醒")
	}
	return nil
}
