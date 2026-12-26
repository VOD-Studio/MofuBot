// 更新说明的本地入口和 CI 发布计划。版本由源码决定，重跑不消耗新版本号。
package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/changelog"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	list, err := changelog.Read(os.DirFS("."))
	if err != nil {
		return err
	}
	switch {
	case len(args) == 0:
		// GitHub Release 里的相对链接不会指向这个版本的源码。
		fmt.Print(strings.ReplaceAll(list[0].Notes, "](../../", "](https://github.com/VOD-Studio/MofuBot/blob/v"+list[0].Version+"/"))
	case slices.Equal(args, []string{"--version"}):
		fmt.Println(list[0].Version)
	case slices.Equal(args, []string{"--all"}):
		fmt.Print(changelog.Markdown(list))
	case len(args) == 2 && (args[0] == "--check" || args[0] == "--new"):
		base, err := git("rev-parse", "--verify", "--end-of-options", args[1]+"^{commit}")
		if err != nil {
			return err
		}
		base = strings.TrimSpace(base)
		pending, err := changesSince(base, list)
		if err != nil {
			return err
		}
		if args[0] == "--new" {
			return create(list[pending].Version, list[:pending])
		}
		if err := checkCommits(base, list[:pending]); err != nil {
			return err
		}
		if pending == 1 {
			fmt.Println(list[0].Version)
		}
	default:
		return fmt.Errorf("用法：release-notes.sh [--version | --all | --new BASE | --check BASE]")
	}
	return nil
}

func git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	return string(out), err
}

// 一次只能追加一个版本。并行 PR 选中相同版本时，后合并的不能混入先合并的目录。
func changesSince(base string, list []changelog.Release) (int, error) {
	paths, err := git("ls-tree", "-r", "--name-only", "-z", base, "--", "changelog/")
	if err != nil {
		return 0, err
	}
	if paths == "" {
		// 首次从单文件迁移时验证每条历史，不能把迁移误判为新发布。
		old, err := git("show", base+":CHANGELOG.md")
		if err != nil {
			return 0, err
		}
		_, history, ok := strings.Cut(old, "\n## ")
		if !ok {
			return 0, fmt.Errorf("基线中没有更新记录")
		}
		pending := len(list) - 1 - strings.Count(history, "\n## ")
		if pending < 0 {
			return 0, fmt.Errorf("迁移丢失了历史版本")
		}
		current := strings.ReplaceAll(changelog.Markdown(list[pending:]), "](../../", "](")
		_, body, _ := strings.Cut(current, "\n## ")
		if !slices.Equal(strings.Fields(history), strings.Fields(body)) {
			return 0, fmt.Errorf("迁移前后的更新记录不一致")
		}
		return validateNext(list, pending)
	}
	old := make(map[string]bool)
	for path := range strings.SplitSeq(strings.TrimSuffix(paths, "\x00"), "\x00") {
		old[strings.SplitN(path, "/", 3)[1]] = true
	}
	changed, err := git("diff", "--no-renames", "--name-only", "-z", base, "--", "changelog/")
	if err != nil {
		return 0, err
	}
	untracked, err := git("ls-files", "--others", "-z", "--", "changelog/")
	if err != nil {
		return 0, err
	}
	for path := range strings.SplitSeq(changed+untracked, "\x00") {
		if path != "" && old[strings.SplitN(path, "/", 3)[1]] {
			return 0, fmt.Errorf("%s 所属版本已合并，请保留原记录并将新条目移到下一个版本", path)
		}
	}
	if len(list) != len(old) && old[list[0].Version] {
		return 0, fmt.Errorf("一次合并只能在已有记录之上增加一个版本")
	}
	return validateNext(list, len(list)-len(old))
}

func validateNext(list []changelog.Release, pending int) (int, error) {
	if pending == 0 {
		return 0, nil
	}
	if pending != 1 {
		return 0, fmt.Errorf("一次合并只能在已有记录之上增加一个版本")
	}
	want, err := changelog.Next(list[1].Version, list[0].Bump)
	if err != nil {
		return 0, err
	}
	if list[0].Version != want {
		return 0, fmt.Errorf("期望版本 %s，收到 %s。默认升补丁号，次版本或主版本需明确指定", want, list[0].Version)
	}
	files, err := os.ReadDir("changelog/" + want)
	if err != nil {
		return 0, err
	}
	if strings.Count(list[0].Notes, "\n- ") != len(files) {
		return 0, fmt.Errorf("每项更新请单独建一个文件，每个文件只写一条")
	}
	if strings.Contains(list[0].Notes, "### 改进\n") || strings.Contains(list[0].Notes, "### 优化\n") {
		return 0, fmt.Errorf("新条目请将改进和优化归入「变化」")
	}
	return 1, nil
}

func checkCommits(base string, pending []changelog.Release) error {
	// 官网、翻唱服务和文档单独交付，不因它们的 feat/fix 升主程序版本。
	titles, err := git("log", "--no-merges", "--format=%s", base+"..HEAD", "--",
		"cmd/mofubot", "internal", "web", "sdk", "protocol", "plugins", "examples/plugin-toolbox", "changelog.go", "Dockerfile",
		":(exclude)**/*.md", ":(exclude)**/*_test.go")
	if err != nil {
		return err
	}
	if len(pending) == 0 && regexp.MustCompile(`(?m)^(feat|fix|perf|revert)(\([^)]+\))?!?: `).MatchString(titles) {
		return fmt.Errorf("主程序有用户可见的提交，请用 make changelog 添加更新说明")
	}
	if regexp.MustCompile(`(?m)^[a-z]+(\([^)]+\))?!: `).MatchString(titles) {
		if len(pending) == 0 || pending[0].Bump == "" || !strings.HasPrefix(pending[0].Notes, "### 升级提醒\n") {
			return fmt.Errorf("不兼容变更需要明确选择 minor 或 major，并写清升级提醒")
		}
	}
	return nil
}

func create(base string, pending []changelog.Release) error {
	bump := os.Getenv("BUMP")
	if len(pending) > 0 && bump == "" {
		bump = pending[0].Bump
	}
	version, err := changelog.Next(base, bump)
	if err != nil {
		return err
	}
	if len(pending) > 0 && pending[0].Version != version {
		return fmt.Errorf("本次变更已有版本 %s，不能再创建 %s", pending[0].Version, version)
	}
	now := time.Now()
	name := os.Getenv("NAME")
	if name == "" {
		name = now.Format("150405")
	}
	if !regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`).MatchString(name) {
		return fmt.Errorf("NAME 只能用小写英文字母、数字和连字符")
	}
	kind := os.Getenv("KIND")
	if kind == "" {
		kind = "变化"
	}
	if !slices.Contains([]string{"新增", "变化", "修复", "升级提醒"}, kind) {
		return fmt.Errorf("KIND 请选择新增、变化、修复或升级提醒")
	}
	var intent string
	if bump == "minor" || bump == "major" {
		intent = "<!-- bump: " + bump + " -->\n\n"
	}
	path := fmt.Sprintf("changelog/%s/%s-%s.md", version, now.Format(time.DateOnly), name)
	if err := os.MkdirAll("changelog/"+version, 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(file, "%s### %s\n\n- %s\n", intent, kind, os.Getenv("TEXT"))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		fmt.Println(path)
	}
	return err
}
