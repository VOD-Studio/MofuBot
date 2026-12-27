package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

// feed 是一个订阅源。例子不联网，检查的结果由地址决定。
type feed struct {
	Name    string    `json:"name"`
	URL     string    `json:"url"`
	Every   string    `json:"every"`
	Paused  bool      `json:"paused,omitempty"`
	Checked time.Time `json:"checked,omitzero"`
	Problem string    `json:"problem,omitempty"`
}

var feeds = plugin.Collection[feed]{Name: "feeds", Scope: plugin.PerPlugin}

const (
	perPage  = 8
	maxFeeds = 100
)

func (a *app) all(ctx context.Context) ([]plugin.Entry[feed], error) {
	list, _, err := feeds.List(ctx, a.host, "", "")
	slices.SortStableFunc(list, func(x, y plugin.Entry[feed]) int { return cmp.Compare(x.Value.Name, y.Value.Name) })
	return list, err
}

func (a *app) openFeeds(ctx context.Context, r plugin.UIRequest) (ui.View, error) {
	list, err := a.all(ctx)
	if err != nil {
		return ui.View{}, err
	}
	if len(list) == 0 {
		return ui.View{Children: ui.Nodes{
			ui.Empty{
				Icon:  "rss",
				Title: word(r, "还没有订阅源", "No feeds yet", "購読先はまだありません"),
				Text:  word(r, "加一个地址，或者先放几个例子进来。", "Add an address, or start with a few examples.", "アドレスを追加するか、例を入れてみましょう。"),
				Children: ui.Nodes{
					ui.Button{ID: "add", Look: "primary", Label: word(r, "加订阅源", "Add a feed", "購読先を追加"), Action: ui.Action{Open: "new"}},
					ui.Button{ID: "samples", Label: word(r, "放几个例子", "Add examples", "例を入れる"), Action: ui.Action{Do: "samples"}},
				},
			},
			a.addDialog(r),
		}}, nil
	}
	// 手机上一次看一栏：点了哪个才进去改
	active := 0
	if r.Param("feed", "") != "" {
		active = 1
	}
	selected := r.Param("feed", list[0].Key)
	i := slices.IndexFunc(list, func(e plugin.Entry[feed]) bool { return e.Key == selected })
	if i < 0 {
		i = 0
	}
	return ui.View{Children: ui.Nodes{
		ui.Split{ID: "work", Narrow: "drill", Active: active, Panes: []ui.Pane{
			{Title: word(r, "全部订阅源", "All feeds", "すべての購読先"), Children: ui.Nodes{
				ui.Row{Gap: ui.S, Wrap: true, Children: ui.Nodes{
					ui.Search{ID: "find", Param: "q", Value: r.Param("q", ""), Placeholder: word(r, "找订阅源", "Find a feed", "購読先を探す")},
					ui.Button{ID: "check", Label: word(r, "全部检查", "Check all", "すべて確認"), Action: ui.Action{Do: "check"}},
					ui.Button{ID: "import", Label: word(r, "从文件导入", "Import a file", "ファイルから取り込む"), Action: ui.Action{Open: "upload"}},
					ui.Button{ID: "add", Look: "primary", Label: word(r, "加订阅源", "Add a feed", "購読先を追加"), Action: ui.Action{Open: "new"}},
				}},
				a.table(r, list, list[i].Key),
			}},
			{Title: list[i].Value.Name, Width: ui.M, Back: &ui.Action{Set: map[string]string{"feed": ""}}, Children: ui.Nodes{a.editCard(r, list[i])}},
		}},
		a.addDialog(r),
		ui.Dialog{
			ID: "upload", Width: "s", Title: word(r, "从文件导入", "Import a file", "ファイルから取り込む"),
			Children: ui.Nodes{ui.Form{ID: "file", Children: ui.Nodes{ui.Field{
				Key: "list", Kind: "file", Required: true, Accept: ".txt", Label: word(r, "文件", "File", "ファイル"),
				Note: word(r, "每行一个地址。", "One address per line.", "1 行に 1 つ書きます。"),
			}}}},
			Footer: ui.Nodes{ui.Button{ID: "send", Look: "primary", Label: word(r, "导入", "Import", "取り込む"), Action: ui.Action{Do: "import", Form: "file"}}},
		},
	}}, nil
}

// table 按地址里的搜索、排序和页数列出订阅源。
func (a *app) table(r plugin.UIRequest, list []plugin.Entry[feed], selected string) ui.Node {
	q := strings.ToLower(r.Param("q", ""))
	list = slices.DeleteFunc(slices.Clone(list), func(e plugin.Entry[feed]) bool {
		return !strings.Contains(strings.ToLower(e.Value.Name+" "+e.Value.URL), q)
	})
	sort := r.Param("sort", "name")
	slices.SortStableFunc(list, func(x, y plugin.Entry[feed]) int {
		by := cmp.Compare(x.Value.Name, y.Value.Name)
		if strings.TrimPrefix(sort, "-") == "state" {
			by = cmp.Compare(y.Value.Problem, x.Value.Problem)
		}
		if strings.HasPrefix(sort, "-") {
			return -by
		}
		return by
	})
	page, _ := strconv.Atoi(r.Param("page", "1"))
	pages := max(1, (len(list)+perPage-1)/perPage)
	page = min(max(page, 1), pages)
	shown := list[min((page-1)*perPage, len(list)):min(page*perPage, len(list))]
	rows := make([]ui.TableRow, len(shown))
	for i, e := range shown {
		f := e.Value
		state := ui.Row{Gap: ui.XS, Children: ui.Nodes{ui.Icon{Name: "dot", Tone: ui.Mint}, ui.Text{Text: word(r, "正常", "Fine", "正常")}}}
		switch {
		case f.Paused:
			state.Children = ui.Nodes{ui.Icon{Name: "dot", Tone: ui.Muted}, ui.Text{Text: word(r, "停着", "Paused", "停止中"), Tone: ui.Muted}}
		case f.Problem != "":
			state.Children = ui.Nodes{ui.Icon{Name: "dot", Tone: ui.Danger}, ui.Text{Text: f.Problem, Tone: ui.Danger, Lines: 1}}
		}
		rows[i] = ui.TableRow{
			Key: e.Key,
			Cells: ui.Nodes{
				ui.Stack{Gap: ui.None, Children: ui.Nodes{ui.Text{Text: f.Name, Style: "title", Lines: 1}, ui.Text{Text: f.URL, Style: "note", Lines: 1}}},
				state,
				ui.Text{Text: every(r, f.Every)},
				ui.Toggle{ID: "on-" + e.Key, Label: word(r, "订阅 ", "Follow ", "購読する：") + f.Name, Value: !f.Paused, Action: ui.Action{Do: "pause", Args: map[string]any{"key": e.Key}}},
			},
			Action: &ui.Action{Set: map[string]string{"feed": e.Key}},
			Menu: []ui.MenuItem{
				{Label: word(r, "检查一次", "Check once", "一度確認"), Icon: "refresh", Action: ui.Action{Do: "check", Args: map[string]any{"key": e.Key}}},
				{Label: word(r, "删除", "Delete", "削除"), Icon: "trash", Danger: true, Action: remove(r, f.Name, e.Key)},
			},
		}
	}
	out := ui.Table{
		ID: "feeds", Param: "sort", Sort: sort,
		Columns: []ui.Column{
			{Key: "name", Title: word(r, "名称", "Name", "名前"), Sort: true, Width: ui.Fill},
			{Key: "state", Title: word(r, "状态", "Status", "状態"), Sort: true, Width: ui.M},
			{Key: "every", Title: word(r, "多久看一次", "How often", "間隔"), Width: ui.S},
			{Key: "on", Title: word(r, "启用", "On", "有効"), Width: ui.S},
		},
		Rows: rows, Selected: selected,
		Bulk: []ui.MenuItem{{Label: word(r, "删除", "Delete", "削除"), Icon: "trash", Danger: true, Action: ui.Action{Do: "remove", Confirm: &ui.Confirm{
			Title: word(r, "删掉选中的订阅源？", "Delete the selected feeds?", "選んだ購読先を削除しますか？"), Label: word(r, "删除", "Delete", "削除"), Danger: true,
		}}}},
		Empty: ui.Nodes{ui.Empty{Icon: "search", Title: word(r, "没有找到", "Nothing found", "見つかりません")}},
	}
	if pages > 1 {
		out.Page = &ui.Paging{Param: "page", Note: fmt.Sprintf("%d / %d", page, pages)}
		if page > 1 {
			out.Page.Prev = strconv.Itoa(page - 1)
		}
		if page < pages {
			out.Page.Next = strconv.Itoa(page + 1)
		}
	}
	return out
}

func every(r plugin.UIRequest, v string) string {
	return map[string]string{
		"hour": word(r, "每小时", "Hourly", "1 時間ごと"), "day": word(r, "每天", "Daily", "毎日"), "week": word(r, "每周", "Weekly", "毎週"),
	}[v]
}

func remove(r plugin.UIRequest, name, key string) ui.Action {
	return ui.Action{Do: "remove", Args: map[string]any{"keys": []string{key}}, Confirm: &ui.Confirm{
		Title: word(r, "删除", "Delete ", "削除しますか：") + name + word(r, "？", "?", ""), Label: word(r, "删除", "Delete", "削除"), Danger: true,
	}}
}

func fields(r plugin.UIRequest, f feed) ui.Nodes {
	return ui.Nodes{
		ui.Field{Key: "url", Kind: "text", Required: true, Label: word(r, "地址", "Address", "アドレス"), Value: f.URL, Placeholder: "https://example.com/feed.xml"},
		ui.Field{Key: "name", Kind: "text", Label: word(r, "名称", "Name", "名前"), Value: f.Name, Help: word(r, "不填就用域名。", "Leave empty to use the domain.", "空ならドメイン名を使います。")},
		ui.Field{Key: "every", Kind: "select", Label: word(r, "多久看一次", "How often", "間隔"), Value: cmp.Or(f.Every, "hour"), Options: []ui.Option{
			{Value: "hour", Label: every(r, "hour")}, {Value: "day", Label: every(r, "day")}, {Value: "week", Label: every(r, "week")},
		}},
	}
}

func (a *app) addDialog(r plugin.UIRequest) ui.Node {
	return ui.Dialog{
		ID: "new", Width: "s", Title: word(r, "加订阅源", "Add a feed", "購読先を追加"),
		Children: ui.Nodes{ui.Form{ID: "added", Submit: &ui.Action{Do: "add"}, Children: fields(r, feed{})}},
		Footer:   ui.Nodes{ui.Button{ID: "save-new", Look: "primary", Label: word(r, "加上", "Add", "追加"), Action: ui.Action{Do: "add", Form: "added"}}},
	}
}

func (a *app) editCard(r plugin.UIRequest, e plugin.Entry[feed]) ui.Node {
	last := word(r, "还没检查过。", "Not checked yet.", "まだ確認していません。")
	if !e.Value.Checked.IsZero() {
		last = word(r, "上次检查：", "Last checked: ", "最後の確認：") + e.Value.Checked.Format("01-02 15:04")
	}
	return ui.Container{Surface: "dots", Children: ui.Nodes{
		ui.Heading{Level: 2, Text: e.Value.Name},
		ui.Text{Text: last, Style: "note"},
		// 换一个订阅源就是另一张表单，没保存的内容不会带过去
		ui.Form{ID: "edit-" + e.Key, Submit: &ui.Action{Do: "save", Args: map[string]any{"key": e.Key}}, Children: fields(r, e.Value)},
		ui.Row{Gap: ui.S, Children: ui.Nodes{
			ui.Button{ID: "try", Label: word(r, "测试连接", "Test", "接続テスト"), Action: ui.Action{Do: "check", Args: map[string]any{"key": e.Key}}},
			ui.Button{ID: "save", Look: "primary", Label: word(r, "保存", "Save", "保存"), Action: ui.Action{Do: "save", Form: "edit-" + e.Key, Args: map[string]any{"key": e.Key}}},
		}},
	}}
}

// read 把表单里填的换成订阅源，填得不对时返回每一项的错误。
func read(r plugin.UIRequest) (feed, map[string]string) {
	text := func(key string) string { v, _ := r.Form[key].(string); return strings.TrimSpace(v) }
	f := feed{Name: text("name"), URL: text("url"), Every: text("every")}
	at, err := url.Parse(f.URL)
	if err != nil || at.Scheme != "https" || at.Host == "" {
		return f, map[string]string{"url": word(r, "要以 https:// 开头", "Start with https://", "https:// で始めてください")}
	}
	f.Name = cmp.Or(f.Name, at.Host)
	return f, nil
}

// key 让同一个地址只有一条。
func key(address string) string { return url.QueryEscape(strings.TrimPrefix(address, "https://")) }

func (a *app) actFeeds(ctx context.Context, r plugin.UIRequest) (ui.Reply, error) {
	at, _ := r.Args["key"].(string)
	switch r.Action {
	case "samples":
		for i, name := range []string{"莫芙的日记", "猫猫周刊", "今天吃什么", "晚安电台", "窗台上的植物", "旧书店", "周末徒步", "手冲咖啡", "像素画练习", "雨天歌单"} {
			f := feed{Name: name, URL: fmt.Sprintf("https://sample-%d.example/feed.xml", i+1), Every: []string{"hour", "day", "week"}[i%3], Paused: i == 4}
			if err := feeds.Put(ctx, a.host, key(f.URL), f); err != nil {
				return ui.Reply{}, err
			}
		}
		return ui.Reply{Reload: true}, nil
	case "add":
		f, wrong := read(r)
		if wrong != nil {
			return ui.Reply{Errors: wrong}, nil
		}
		list, err := a.all(ctx)
		if err != nil {
			return ui.Reply{}, err
		}
		if len(list) >= maxFeeds {
			return ui.Reply{}, fmt.Errorf("最多加 %d 个", maxFeeds)
		}
		if err := feeds.Put(ctx, a.host, key(f.URL), f); err != nil {
			return ui.Reply{}, err
		}
		return ui.Reply{Close: "new", Reload: true, Toast: &ui.Toast{Text: word(r, "加上了 ", "Added ", "追加しました：") + f.Name}}, nil
	case "save":
		f, wrong := read(r)
		if wrong != nil {
			return ui.Reply{Errors: wrong}, nil
		}
		err := feeds.Update(ctx, a.host, at, func(v *feed) error {
			f.Paused, f.Checked, f.Problem = v.Paused, v.Checked, v.Problem
			*v = f
			return nil
		})
		return ui.Reply{Reload: true, Toast: &ui.Toast{Text: word(r, "保存好了", "Saved", "保存しました")}}, err
	case "pause":
		on, _ := r.Args["value"].(bool)
		return ui.Reply{Reload: true}, feeds.Update(ctx, a.host, at, func(v *feed) error { v.Paused = !on; return nil })
	case "remove":
		keys, _ := r.Args["keys"].([]any)
		for _, k := range keys {
			if k, ok := k.(string); ok {
				if err := feeds.Delete(ctx, a.host, k); err != nil {
					return ui.Reply{}, err
				}
			}
		}
		return ui.Reply{Reload: true, Toast: &ui.Toast{Text: fmt.Sprintf(word(r, "删了 %d 个", "Deleted %d", "%d 件削除しました"), len(keys))}}, nil
	case "check":
		return a.check(ctx, r, at)
	case "import":
		return a.importFile(ctx, r)
	}
	return ui.Reply{}, errors.New("没有这个操作")
}

// check 检查一个，at 为空时检查全部。例子不联网，地址里有 4 的算连不上。
func (a *app) check(ctx context.Context, r plugin.UIRequest, at string) (ui.Reply, error) {
	list, err := a.all(ctx)
	if err != nil {
		return ui.Reply{}, err
	}
	bad := 0
	for _, e := range list {
		if e.Value.Paused || (at != "" && e.Key != at) {
			continue
		}
		problem := ""
		if strings.Contains(e.Value.URL, "4") {
			problem, bad = word(r, "连不上", "Unreachable", "つながりません"), bad+1
		}
		if err := feeds.Update(ctx, a.host, e.Key, func(v *feed) error { v.Checked, v.Problem = time.Now(), problem; return nil }); err != nil {
			return ui.Reply{}, err
		}
	}
	done := &ui.Toast{Text: word(r, "都正常", "All good", "すべて正常です")}
	if bad > 0 {
		done = &ui.Toast{Tone: ui.Danger, Text: fmt.Sprintf(word(r, "有 %d 个连不上", "%d unreachable", "%d 件つながりません"), bad)}
	}
	return ui.Reply{Reload: true, Toast: done}, nil
}

func (a *app) importFile(ctx context.Context, r plugin.UIRequest) (ui.Reply, error) {
	f := r.File("list")
	if f == nil {
		return ui.Reply{}, errors.New("没有收到文件")
	}
	raw, err := os.ReadFile(f.Path)
	if err != nil {
		return ui.Reply{}, err
	}
	added := 0
	for line := range strings.Lines(string(raw)) {
		one, wrong := read(plugin.UIRequest{Form: map[string]any{"url": line, "every": "day"}})
		if wrong != nil || added >= maxFeeds {
			continue
		}
		if err := feeds.Put(ctx, a.host, key(one.URL), one); err != nil {
			return ui.Reply{}, err
		}
		added++
	}
	return ui.Reply{Close: "upload", Reload: true, Toast: &ui.Toast{Text: fmt.Sprintf(word(r, "导入了 %d 个", "Imported %d", "%d 件取り込みました"), added)}}, nil
}

// openToday 是概览的小组件，只放一眼能看完的内容。
func (a *app) openToday(ctx context.Context, r plugin.UIRequest) (ui.View, error) {
	list, err := a.all(ctx)
	if err != nil {
		return ui.View{}, err
	}
	bad := 0
	for _, e := range list {
		if e.Value.Problem != "" && !e.Value.Paused {
			bad++
		}
	}
	note := word(r, "都正常", "All good", "すべて正常です")
	if bad > 0 {
		note = fmt.Sprintf(word(r, "%d 个连不上", "%d unreachable", "%d 件つながりません"), bad)
	}
	return ui.View{Refresh: 60, Children: ui.Nodes{
		ui.Stat{Value: strconv.Itoa(len(list)), Label: word(r, "订阅源", "feeds", "件の購読先"), Note: note},
		ui.Button{ID: "check", Label: word(r, "检查一遍", "Check now", "今すぐ確認"), Action: ui.Action{Do: "check"}},
	}}, nil
}

var handover = plugin.Collection[string]{Name: "handover", Scope: plugin.PerPlugin}

// openNote 是机器人页的一栏，在看哪个机器人由 MofuBot 写在 Context 里。
func (a *app) openNote(ctx context.Context, r plugin.UIRequest) (ui.View, error) {
	text, _, err := handover.Get(ctx, a.host, r.Context["robot"])
	return ui.View{Children: ui.Nodes{ui.Container{Width: ui.M, Children: ui.Nodes{
		ui.Text{Text: word(r, "写给一起管机器人的人看，它自己看不到。", "For the people who look after this robot. The robot does not see it.", "一緒に管理する人へのメモです。ロボットには見えません。"), Style: "note"},
		ui.Form{ID: "note", Submit: &ui.Action{Do: "save"}, Children: ui.Nodes{
			ui.Field{Key: "text", Kind: "long", Label: word(r, "交接的话", "Handover note", "引き継ぎメモ"), Value: text},
		}},
		ui.Row{Children: ui.Nodes{ui.Button{ID: "save", Look: "primary", Label: word(r, "保存", "Save", "保存"), Action: ui.Action{Do: "save", Form: "note"}}}},
	}}}}, err
}

func (a *app) actNote(ctx context.Context, r plugin.UIRequest) (ui.Reply, error) {
	text, _ := r.Form["text"].(string)
	return ui.Reply{Toast: &ui.Toast{Text: word(r, "保存好了", "Saved", "保存しました")}}, handover.Put(ctx, a.host, r.Context["robot"], text)
}
