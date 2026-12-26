// Package changelog 把每条独立的更新说明合成程序、官网和发版共用的 Markdown。
package changelog

import (
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Release struct {
	Version string
	Date    string
	Notes   string
	Bump    string
	number  [3]int
}

// 同一版的文件按文件名排序，再按栏目合并；升级前要做的事放在最前面。
var (
	sections = []string{"升级提醒", "新增", "变化", "改进", "优化", "修复"}
	filename = regexp.MustCompile(`^([0-9]{4}-[0-9]{2}-[0-9]{2})-[a-z0-9]+(-[a-z0-9]+)*\.md$`)
)

func Next(version, bump string) (string, error) {
	n, err := parseVersion(version)
	if err != nil {
		return "", err
	}
	switch bump {
	case "patch", "":
		n[2]++
	case "minor":
		n[1]++
		n[2] = 0
	case "major":
		n[0]++
		n[1], n[2] = 0, 0
	default:
		return "", fmt.Errorf("升级方式只能是 patch、minor 或 major，收到 %q", bump)
	}
	return fmt.Sprintf("%d.%d.%d", n[0], n[1], n[2]), nil
}

func parseVersion(version string) ([3]int, error) {
	var n [3]int
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return n, fmt.Errorf("版本号 %q 应为三段数字", version)
	}
	for i, part := range parts {
		v, err := strconv.Atoi(part)
		if err != nil || v < 0 || strconv.Itoa(v) != part {
			return n, fmt.Errorf("版本号 %q 格式不正确", version)
		}
		n[i] = v
	}
	return n, nil
}

func Read(repo fs.FS) ([]Release, error) {
	dirs, err := fs.ReadDir(repo, "changelog")
	if err != nil {
		return nil, err
	}
	if len(dirs) == 0 {
		return nil, fmt.Errorf("changelog 里没有版本")
	}
	list := make([]Release, 0, len(dirs))
	for _, dir := range dirs {
		version := dir.Name()
		n, err := parseVersion(version)
		if err != nil {
			return nil, err
		}
		path := "changelog/" + version
		files, err := fs.ReadDir(repo, path)
		if err != nil {
			return nil, err
		}
		r := Release{Version: version, number: n}
		groups := make(map[string][]string)
		for _, file := range files {
			name := path + "/" + file.Name()
			match := filename.FindStringSubmatch(file.Name())
			if match == nil || !file.Type().IsRegular() {
				return nil, fmt.Errorf("%s：应为 YYYY-MM-DD-英文短名.md", name)
			}
			if _, err := time.Parse(time.DateOnly, match[1]); err != nil {
				return nil, fmt.Errorf("%s：日期不正确", name)
			}
			r.Date = max(r.Date, match[1])
			body, err := fs.ReadFile(repo, name)
			if err != nil {
				return nil, err
			}
			if err := r.add(groups, string(body)); err != nil {
				return nil, fmt.Errorf("%s：%w", name, err)
			}
		}
		var blocks []string
		for _, title := range sections {
			if items := groups[title]; len(items) > 0 {
				blocks = append(blocks, "### "+title+"\n\n"+strings.Join(items, "\n"))
			}
		}
		if len(blocks) == 0 {
			return nil, fmt.Errorf("%s 里没有更新说明", path)
		}
		r.Notes = strings.Join(blocks, "\n\n") + "\n"
		list = append(list, r)
	}
	slices.SortFunc(list, func(a, b Release) int { return slices.Compare(b.number[:], a.number[:]) })
	return list, nil
}

func (r *Release) add(groups map[string][]string, body string) error {
	var title string
	empty := true
	for line := range strings.Lines(body) {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			continue
		case title == "" && (line == "<!-- bump: minor -->" || line == "<!-- bump: major -->"):
			bump := strings.Fields(line)[2]
			if r.Bump != "" && r.Bump != bump {
				return fmt.Errorf("同一版本不能指定不同的升级方式")
			}
			r.Bump = bump
		case strings.HasPrefix(line, "### "):
			if title != "" && empty {
				return fmt.Errorf("“%s”下面没有内容", title)
			}
			title, empty = strings.TrimPrefix(line, "### "), true
			if !slices.Contains(sections, title) {
				return fmt.Errorf("不认识的栏目 %q", title)
			}
		case title != "" && strings.HasPrefix(line, "- "):
			groups[title] = append(groups[title], line)
			empty = false
		default:
			return fmt.Errorf("用 ### 写栏目，用 - 写一条完整的变化，见 CHANGELOG.md")
		}
	}
	if empty {
		return fmt.Errorf("请写下使用者能感受到的变化")
	}
	return nil
}

func Markdown(list []Release) string {
	var b strings.Builder
	b.WriteString("# 更新日志\n")
	for _, r := range list {
		fmt.Fprintf(&b, "\n## %s（%s）\n\n%s", r.Version, r.Date, r.Notes)
	}
	return b.String()
}
