// Package changelog 把每条独立的更新说明合成程序、官网和发版共用的 Markdown。
package changelog

import (
	"fmt"
	"io/fs"
	"iter"
	"math"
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
	var part int
	switch bump {
	case "patch", "":
		part = 2
	case "minor":
		part = 1
	case "major":
		part = 0
	default:
		return "", fmt.Errorf("升级方式只能是 patch、minor 或 major，收到 %q", bump)
	}
	if n[part] == math.MaxInt {
		return "", fmt.Errorf("版本号 %s 无法继续递增", version)
	}
	n[part]++
	clear(n[part+1:])
	return fmt.Sprintf("%d.%d.%d", n[0], n[1], n[2]), nil
}

func NextRelease(versions iter.Seq[string], bump string) (string, error) {
	var latest string
	var number [3]int
	for version := range versions {
		n, err := parseVersion(version)
		if err != nil {
			return "", err
		}
		if latest == "" || slices.Compare(n[:], number[:]) > 0 {
			latest, number = version, n
		}
	}
	if latest == "" {
		return "", fmt.Errorf("changelog 里没有版本")
	}
	return Next(latest, bump)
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
	info, err := fs.Lstat(repo, "changelog")
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("changelog 应为普通目录")
	}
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
		if !dir.IsDir() {
			return nil, fmt.Errorf("%s 应为普通目录", path)
		}
		files, err := fs.ReadDir(repo, path)
		if err != nil {
			return nil, err
		}
		r := Release{Version: version, number: n}
		groups := make(map[string][]string)
		var bump string
		for _, file := range files {
			name := path + "/" + file.Name()
			if !file.Type().IsRegular() {
				return nil, fmt.Errorf("%s 应为普通文件", name)
			}
			date, err := noteDate(file.Name())
			if err != nil {
				return nil, fmt.Errorf("%s：%w", name, err)
			}
			r.Date = max(r.Date, date)
			body, err := fs.ReadFile(repo, name)
			if err != nil {
				return nil, err
			}
			intent, err := parseNote(string(body), func(title, line string) {
				groups[title] = append(groups[title], line)
			})
			if err != nil {
				return nil, fmt.Errorf("%s：%w", name, err)
			}
			bump, err = mergeBump(bump, intent)
			if err != nil {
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

// Batch 汇总待发布纸条的升级要求。历史记录仍允许一个文件含多条内容。
type Batch struct {
	Bump       string
	HasUpgrade bool
}

func (b *Batch) Add(name, body string) error {
	path := "changes/" + name
	if _, err := noteDate(name); err != nil {
		return fmt.Errorf("%s：%w", path, err)
	}
	var section string
	count := 0
	intent, err := parseNote(body, func(title, _ string) {
		section = title
		count++
	})
	if err != nil {
		return fmt.Errorf("%s：%w", path, err)
	}
	switch {
	case count != 1:
		return fmt.Errorf("%s：每项更新请单独建一个文件，每个文件只写一条", path)
	case section == "改进" || section == "优化":
		return fmt.Errorf("%s：新条目请将改进和优化归入「变化」", path)
	}
	bump, err := mergeBump(b.Bump, intent)
	if err != nil {
		return fmt.Errorf("%s：%w", path, err)
	}
	b.Bump = bump
	b.HasUpgrade = b.HasUpgrade || section == "升级提醒"
	return nil
}

func noteDate(name string) (string, error) {
	match := filename.FindStringSubmatch(name)
	if match == nil {
		return "", fmt.Errorf("文件名应为 YYYY-MM-DD-英文短名.md")
	}
	if _, err := time.Parse(time.DateOnly, match[1]); err != nil {
		return "", fmt.Errorf("日期不正确")
	}
	return match[1], nil
}

func mergeBump(old, intent string) (string, error) {
	if intent == "" {
		return old, nil
	}
	if old != "" && old != intent {
		return "", fmt.Errorf("同一批不能指定不同的升级方式")
	}
	return intent, nil
}

func parseNote(body string, add func(title, line string)) (string, error) {
	var title, bump string
	empty := true
	for line := range strings.Lines(body) {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			continue
		case title == "" && (line == "<!-- bump: minor -->" || line == "<!-- bump: major -->"):
			var err error
			bump, err = mergeBump(bump, strings.TrimSuffix(strings.TrimPrefix(line, "<!-- bump: "), " -->"))
			if err != nil {
				return "", err
			}
		case strings.HasPrefix(line, "### "):
			if title != "" && empty {
				return "", fmt.Errorf("“%s”下面没有内容", title)
			}
			title, empty = strings.TrimPrefix(line, "### "), true
			if !slices.Contains(sections, title) {
				return "", fmt.Errorf("不认识的栏目 %q", title)
			}
		case title != "" && strings.HasPrefix(line, "- "):
			add(title, line)
			empty = false
		default:
			return "", fmt.Errorf("用 ### 写栏目，用 - 写一条完整的变化，见 CHANGELOG.md")
		}
	}
	if empty {
		return "", fmt.Errorf("请写下使用者能感受到的变化")
	}
	return bump, nil
}

func Markdown(list []Release) string {
	var b strings.Builder
	b.WriteString("# 更新日志\n")
	for _, r := range list {
		fmt.Fprintf(&b, "\n## %s（%s）\n\n%s", r.Version, r.Date, r.Notes)
	}
	return b.String()
}
