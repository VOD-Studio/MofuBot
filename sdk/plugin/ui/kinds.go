package ui

import (
	"maps"
	"slices"
)

// kinds 按 type 找到节点的类型。
var kinds = func() map[string]Node {
	out := map[string]Node{}
	for _, n := range []Node{
		Stack{}, Row{}, Grid{}, Split{}, Sidebar{}, Container{}, Press{}, Tabs{},
		Breadcrumbs{}, Link{}, Text{}, Heading{}, Markdown{}, Image{}, Gallery{}, Banner{},
		Avatar{}, Icon{}, Audio{}, List{}, Table{}, Tree{}, Timeline{}, Calendar{}, Chart{},
		Stat{}, Progress{}, Tag{}, Form{}, Field{}, Search{}, Filter{}, Button{},
		Toggle{}, Menu{}, Dialog{}, Drawer{}, Popover{}, Empty{}, Failed{}, Loading{}, Job{},
	} {
		out[n.kind()] = n
	}
	return out
}()

// Kinds 列出所有组件的 type。
func Kinds() []string { return slices.Sorted(maps.Keys(kinds)) }

func (Stack) kind() string       { return "stack" }
func (Row) kind() string         { return "row" }
func (Grid) kind() string        { return "grid" }
func (Split) kind() string       { return "split" }
func (Sidebar) kind() string     { return "sidebar" }
func (Container) kind() string   { return "container" }
func (Press) kind() string       { return "press" }
func (Tabs) kind() string        { return "tabs" }
func (Breadcrumbs) kind() string { return "breadcrumbs" }
func (Link) kind() string        { return "link" }
func (Text) kind() string        { return "text" }
func (Heading) kind() string     { return "heading" }
func (Markdown) kind() string    { return "markdown" }
func (Image) kind() string       { return "image" }
func (Gallery) kind() string     { return "gallery" }
func (Banner) kind() string      { return "banner" }
func (Avatar) kind() string      { return "avatar" }
func (Icon) kind() string        { return "icon" }
func (Audio) kind() string       { return "audio" }
func (List) kind() string        { return "list" }
func (Table) kind() string       { return "table" }
func (Tree) kind() string        { return "tree" }
func (Timeline) kind() string    { return "timeline" }
func (Calendar) kind() string    { return "calendar" }
func (Chart) kind() string       { return "chart" }
func (Stat) kind() string        { return "stat" }
func (Progress) kind() string    { return "progress" }
func (Tag) kind() string         { return "tag" }
func (Form) kind() string        { return "form" }
func (Field) kind() string       { return "field" }
func (Search) kind() string      { return "search" }
func (Filter) kind() string      { return "filter" }
func (Button) kind() string      { return "button" }
func (Menu) kind() string        { return "menu" }
func (Dialog) kind() string      { return "dialog" }
func (Drawer) kind() string      { return "drawer" }
func (Popover) kind() string     { return "popover" }
func (Toggle) kind() string      { return "toggle" }
func (Empty) kind() string       { return "empty" }
func (Failed) kind() string      { return "failed" }
func (Loading) kind() string     { return "loading" }
func (Job) kind() string         { return "job" }
