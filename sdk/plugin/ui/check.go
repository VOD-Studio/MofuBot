package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"reflect"
	"slices"
	"strings"
)

// 一个界面的上限。超过时整个不显示，并说明是哪里超了，不会悄悄少一截。
const (
	MaxDepth = 24
	MaxNodes = 4000
	// MaxItems 是一个列表最多几项，更多的要分页。
	MaxItems = 500
	MaxBytes = 1 << 20
	MaxOps   = 200
	// maxInline 是直接写在 Source 里的图片的长度。
	maxInline = 256 << 10
	minEvery  = 5
	// maxNav 是手机底部放得下几个。
	maxNav = 5
)

type checker struct {
	nodes int
	ids   map[string]bool
	opens []string
	// partial 表示只是局部更新，Open 可以指向树里已有的节点。
	partial bool
}

var (
	nodesType  = reflect.TypeFor[Nodes]()
	actionType = reflect.TypeFor[Action]()
	sourceType = reflect.TypeFor[Source]()
	rawType    = reflect.TypeFor[json.RawMessage]()
)

// Check 检查界面有没有超过上限，写法对不对。插件测试时可以直接用它。
func (v View) Check() error {
	c := &checker{ids: map[string]bool{}}
	if err := c.size(v); err != nil {
		return err
	}
	if len(v.Children) == 0 {
		return errors.New("界面是空的")
	}
	if v.Refresh != 0 && v.Refresh < minEvery {
		return fmt.Errorf("refresh 最短 %d 秒", minEvery)
	}
	if len(v.Nav) > maxNav {
		return fmt.Errorf("nav 最多 %d 项", maxNav)
	}
	for _, n := range v.Nav {
		if strings.TrimSpace(n.Label) == "" || !strings.HasPrefix(n.To, "/") {
			return fmt.Errorf("nav 的每一项都要写 label，to 要以 / 开头：%q", n.To)
		}
	}
	if v.Tone != "" && !slices.Contains([]string{Mint, Lemon, Lilac, Pink, Sky, Muted}, v.Tone) {
		return fmt.Errorf("界面的 tone 不能是 %q", v.Tone)
	}
	if err := errors.Join(c.list(v.Tools, 1, "tools"), c.list(v.Children, 1, "界面")); err != nil {
		return err
	}
	return c.targets()
}

// Check 检查一次操作的结果。
func (r Reply) Check() error {
	if r.View != nil {
		if len(r.Ops) > 0 {
			return errors.New("换掉整个界面时不用再写局部更新")
		}
		if err := r.View.Check(); err != nil {
			return err
		}
	}
	if r.To != "" && !strings.HasPrefix(r.To, "/") {
		return fmt.Errorf("路径 %q 要以 / 开头", r.To)
	}
	return CheckOps(r.Ops)
}

// CheckOps 检查局部更新。
func CheckOps(ops []Op) error {
	c := &checker{ids: map[string]bool{}, partial: true}
	if err := c.size(ops); err != nil {
		return err
	}
	if len(ops) > MaxOps {
		return fmt.Errorf("一次最多更新 %d 处，更多的换掉整个界面", MaxOps)
	}
	for _, op := range ops {
		switch {
		case op.ID == "":
			return errors.New("局部更新没有写 id")
		case op.Op == Remove && len(op.Nodes) == 0:
		case (op.Op == Replace || op.Op == Append || op.Op == Prepend) && len(op.Nodes) > 0:
		default:
			return fmt.Errorf("更新 %s 的做法 %q 不对，或没有写 nodes", op.ID, op.Op)
		}
		if err := c.list(op.Nodes, 1, op.ID); err != nil {
			return err
		}
	}
	return nil
}

func (c *checker) size(v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(raw) > MaxBytes {
		return fmt.Errorf("内容有 %d KB，最多 %d KB，图片换成 asset: 或 remote: 的写法，列表分页", len(raw)>>10, MaxBytes>>10)
	}
	return nil
}

func (c *checker) targets() error {
	for _, id := range c.opens {
		if !c.ids[id] {
			return fmt.Errorf("要打开的 %s 不在界面里", id)
		}
	}
	return nil
}

func (c *checker) list(list Nodes, depth int, where string) error {
	if depth > MaxDepth {
		return fmt.Errorf("%s 嵌套超过 %d 层", where, MaxDepth)
	}
	for _, n := range list {
		if n == nil {
			continue
		}
		if c.nodes++; c.nodes > MaxNodes {
			return fmt.Errorf("节点超过 %d 个，列表要分页", MaxNodes)
		}
		if err := c.node(n, depth); err != nil {
			return err
		}
	}
	return nil
}

func (c *checker) node(n Node, depth int) error {
	v := reflect.ValueOf(n)
	if v.Kind() == reflect.Pointer {
		return fmt.Errorf("%s 不要用指针", n.kind())
	}
	where := n.kind()
	if f := v.FieldByName("ID"); f.IsValid() && f.String() != "" {
		id := f.String()
		where += " " + id
		if len(id) > 200 {
			return fmt.Errorf("%s 的 id 太长", n.kind())
		}
		if c.ids[id] {
			return fmt.Errorf("id %s 重复了", id)
		}
		c.ids[id] = true
	}
	if err := c.fields(v, depth, where); err != nil {
		return err
	}
	switch n := n.(type) {
	case Heading:
		if n.Level < 0 || n.Level > 3 {
			return fmt.Errorf("%s 的 level 从 1 到 3", where)
		}
	case Split:
		if len(n.Panes) < 2 || len(n.Panes) > 4 || n.Active < 0 || n.Active >= len(n.Panes) {
			return fmt.Errorf("%s 要有 2-4 栏，active 是其中一栏", where)
		}
	case Table:
		for _, row := range n.Rows {
			if len(row.Cells) != len(n.Columns) {
				return fmt.Errorf("%s 的 %s 有 %d 格，应有 %d 格", where, row.Key, len(row.Cells), len(n.Columns))
			}
		}
	case Chart:
		for _, s := range n.Series {
			if len(s.Values) != len(n.Labels) {
				return fmt.Errorf("%s 的 %s 与 labels 数量不同", where, s.Name)
			}
		}
	case Audio:
		if n.Duration < 0 || n.Position < 0 {
			return fmt.Errorf("%s 的时长与进度不能为负数", where)
		}
	}
	return nil
}

// fields 按字段的类型和标签检查一个结构体，里面的节点和操作也一起检查。
func (c *checker) fields(v reflect.Value, depth int, where string) error {
	t := v.Type()
	for i := range t.NumField() {
		f, tag := v.Field(i), t.Field(i).Tag
		name, _, _ := strings.Cut(tag.Get("json"), ",")
		if f.Kind() == reflect.String {
			text := f.String()
			if need := tag.Get("ui"); need != "" && strings.TrimSpace(text) == "" {
				return fmt.Errorf("%s 没有写 %s", where, name)
			}
			if allowed := tag.Get("enum"); allowed != "" && text != "" && !slices.Contains(strings.Split(allowed, ","), text) {
				return fmt.Errorf("%s 的 %s 不能是 %q，可以是 %s", where, name, text, allowed)
			}
		}
		if err := c.value(f, depth, where); err != nil {
			return err
		}
	}
	return nil
}

func (c *checker) value(v reflect.Value, depth int, where string) error {
	switch v.Type() {
	case nodesType:
		return c.list(v.Interface().(Nodes), depth+1, where)
	case actionType:
		return c.action(v.Interface().(Action), where)
	case sourceType:
		return checkSource(v.Interface().(Source), where)
	case rawType:
		return nil
	}
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			return c.value(v.Elem(), depth, where)
		}
	case reflect.Struct:
		return c.fields(v, depth, where)
	case reflect.Slice:
		if v.Len() > MaxItems {
			return fmt.Errorf("%s 有 %d 项，最多 %d 项，更多的要分页", where, v.Len(), MaxItems)
		}
		// Branch 会套自己，深度也要算进去。
		if depth > MaxDepth {
			return fmt.Errorf("%s 嵌套超过 %d 层", where, MaxDepth)
		}
		for i := range v.Len() {
			if err := c.value(v.Index(i), depth+1, where); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *checker) action(a Action, where string) error {
	count := 0
	for _, has := range []bool{a.Do != "", a.To != "", a.Href != "", len(a.Set) > 0, a.Open != ""} {
		if has {
			count++
		}
	}
	switch {
	case count != 1:
		return fmt.Errorf("%s 的操作要在 do、to、href、set、open 里写一项", where)
	case a.Do == "" && (len(a.Args) > 0 || a.Form != ""):
		return fmt.Errorf("%s 的 args 和 form 只能和 do 一起用", where)
	case a.To != "" && !strings.HasPrefix(a.To, "/"):
		return fmt.Errorf("%s 的路径 %q 要以 / 开头", where, a.To)
	case a.Href != "" && !public(a.Href):
		return fmt.Errorf("%s 的网址 %q 要以 https:// 开头", where, a.Href)
	case a.Confirm != nil && (a.Confirm.Title == "" || a.Confirm.Label == ""):
		return fmt.Errorf("%s 的 confirm 要写 title 和 label", where)
	}
	if a.Open != "" && !c.partial {
		c.opens = append(c.opens, a.Open)
	}
	return nil
}

func public(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

func checkSource(s Source, where string) error {
	kind, rest, _ := strings.Cut(string(s), ":")
	ok := s == ""
	switch kind {
	case "asset":
		ok = rest != "" && !strings.HasPrefix(rest, "/") && path.Clean(rest) == rest && !strings.HasPrefix(rest, "..") && !strings.Contains(rest, `\`)
	case "remote":
		ok = public(rest)
	case "data":
		ok = (strings.HasPrefix(rest, "image/") || strings.HasPrefix(rest, "audio/")) && len(s) <= maxInline
	}
	if !ok {
		return fmt.Errorf("%s 的媒体 %.60q 不能用，要写成 asset:、remote:https:// 或 256 KB 以内的 data:image/、data:audio/", where, string(s))
	}
	return nil
}
