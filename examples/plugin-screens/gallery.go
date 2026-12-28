package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

// openGallery 按路径分成几页，每页展示一类组件。
func (a *app) openGallery(_ context.Context, r plugin.UIRequest) (ui.View, error) {
	pages := map[string]func(plugin.UIRequest) ui.Nodes{
		"/": home, "/layout": layout, "/content": content, "/data": data, "/charts": charts, "/form": form, "/state": state, "/reader": reader,
	}
	page, ok := pages[r.Route.Path]
	if !ok {
		return ui.View{Children: ui.Nodes{ui.Empty{Icon: "place", Title: word(r, "没有这一页", "No such page", "ページがありません"), Children: ui.Nodes{
			ui.Button{ID: "home", Label: word(r, "回到开头", "Back to start", "最初へ"), Action: ui.Action{To: "/"}},
		}}}}, nil
	}
	children := page(r)
	if r.Route.Path != "/" {
		children = append(ui.Nodes{ui.Breadcrumbs{Items: []ui.Crumb{{Text: word(r, "全部", "All", "すべて"), To: "/"}, {Text: titles(r)[r.Route.Path]}}}}, children...)
	}
	return ui.View{Children: children}, nil
}

func titles(r plugin.UIRequest) map[string]string {
	return map[string]string{
		"/layout":  word(r, "布局", "Layout", "レイアウト"),
		"/content": word(r, "图文", "Content", "文章と画像"),
		"/data":    word(r, "列表和日历", "Lists and calendar", "一覧とカレンダー"),
		"/charts":  word(r, "图表和进度", "Charts and progress", "グラフと進み具合"),
		"/form":    word(r, "表单", "Forms", "フォーム"),
		"/state":   word(r, "提示和弹出", "Feedback and overlays", "お知らせと重ねて開く画面"),
		"/reader":  word(r, "三栏阅读", "Three-pane reader", "3 列リーダー"),
	}
}

func home(r plugin.UIRequest) ui.Nodes {
	names := titles(r)
	card := func(path, icon, tone, about string) ui.Node {
		return ui.Press{ID: "go" + path[1:], Label: names[path], Action: ui.Action{To: path}, Children: ui.Nodes{
			ui.Container{Surface: "card", Tone: tone, Children: ui.Nodes{
				ui.Icon{Name: icon, Tone: tone}, ui.Heading{Level: 2, Text: names[path]}, ui.Text{Text: about, Tone: ui.Muted, Lines: 2},
			}},
		}}
	}
	return ui.Nodes{
		ui.Banner{Tone: ui.Lilac, Src: "asset:hill.webp", Children: ui.Nodes{
			ui.Heading{Level: 1, Text: word(r, "挑几块拼起来", "Pick a few and combine them", "部品を選んで組み立てよう")},
			ui.Text{Text: word(r, "布局由你决定，颜色、字体和手机上的样子由 MofuBot 照看。", "You decide the layout. MofuBot takes care of colours, type and phones.", "配置はあなた次第。色や文字、スマホでの見え方は MofuBot にお任せ。")},
		}},
		ui.Grid{Min: ui.M, Gap: ui.M, Children: ui.Nodes{
			card("/layout", "grid", ui.Sky, word(r, "上下、左右、格子、分栏", "Stacks, rows, grids, panes", "縦、横、格子、分割")),
			card("/content", "image", ui.Pink, word(r, "文字、图片、海报墙", "Text, pictures, posters", "文字、画像、ポスター")),
			card("/data", "list", ui.Mint, word(r, "列表、目录、时间线、日历", "Lists, trees, timelines, calendar", "一覧、目次、タイムライン、カレンダー")),
			card("/charts", "star", ui.Lemon, word(r, "四种图表、数字、进度", "Four charts, numbers, progress", "4 種類のグラフ、数字、進み具合")),
			card("/form", "sliders", ui.Sky, word(r, "每一种输入和联动", "Every input, with dependencies", "すべての入力欄と連動")),
			card("/state", "bell", ui.Pink, word(r, "空的、出错、弹窗、抽屉", "Empty, failed, dialogs, drawers", "空、エラー、ダイアログ、引き出し")),
			card("/reader", "news", ui.Mint, word(r, "手机上一次看一栏", "One pane at a time on phones", "スマホでは 1 列ずつ")),
		}},
	}
}

func layout(r plugin.UIRequest) ui.Nodes {
	box := func(tone, text string) ui.Node {
		return ui.Container{Surface: "card", Tone: tone, Children: ui.Nodes{ui.Text{Text: text}}}
	}
	return ui.Nodes{
		ui.Heading{Level: 2, Text: word(r, "格子随宽度换列", "A grid that reflows", "幅に合わせて並ぶ格子")},
		ui.Grid{Min: ui.S, Children: ui.Nodes{box(ui.Mint, "1"), box(ui.Lemon, "2"), box(ui.Lilac, "3"), box(ui.Pink, "4"), box(ui.Sky, "5"), box("", "6")}},
		ui.Heading{Level: 2, Text: word(r, "两头对齐", "Pushed to both ends", "両端に寄せる")},
		ui.Container{Surface: "sunken", Children: ui.Nodes{ui.Row{Justify: "between", Wrap: true, Children: ui.Nodes{
			ui.Row{Gap: ui.S, Children: ui.Nodes{ui.Avatar{Name: "莫芙", Size: ui.M}, ui.Text{Text: word(r, "莫芙", "Mofu", "モフ"), Style: "title"}}},
			ui.Button{ID: "hello", Label: word(r, "打个招呼", "Say hi", "あいさつする"), Action: ui.Action{Do: "hello"}},
		}}}},
		ui.Sidebar{
			ID: "side", End: true, Label: word(r, "打开操作区", "Open the work area", "操作エリアを開く"),
			Side: ui.Nodes{ui.Container{Surface: "dots", Children: ui.Nodes{
				ui.Heading{Level: 2, Text: word(r, "操作区", "The work area", "操作エリア")},
				ui.Text{Text: word(r, "带圆点和胶带的底，一屏最多放一个。", "Dots and tape, at most one per screen.", "水玉とテープの下地。1 画面に 1 つまで。")},
			}}},
			Children: ui.Nodes{
				ui.Heading{Level: 2, Text: word(r, "旁边一条边栏", "A sidebar", "横のサイドバー")},
				ui.Text{Text: word(r, "窄屏时边栏收进抽屉，点按钮再拉出来。", "On narrow screens it moves into a drawer behind a button.", "狭い画面では引き出しに入り、ボタンで開きます。")},
			},
		},
		ui.Heading{Level: 2, Text: word(r, "栏目写在地址里", "Tabs live in the address", "タブはアドレスに残る")},
		ui.Tabs{ID: "line", Param: "tab", Value: r.Param("tab", "a"), Look: "line", Items: []ui.Option{
			{Value: "a", Label: word(r, "第一栏", "First", "1 つめ")}, {Value: "b", Label: word(r, "第二栏", "Second", "2 つめ"), Note: "3"}, {Value: "c", Label: word(r, "第三栏", "Third", "3 つめ")},
		}},
		ui.Text{Text: word(r, "刷新以后还在这一栏：", "Still here after a reload: ", "再読み込みしても同じタブ：") + r.Param("tab", "a")},
	}
}

func content(r plugin.UIRequest) ui.Nodes {
	day := r.Param("day", "3")
	days := make([]ui.Option, 7)
	for i := range days {
		days[i] = ui.Option{Value: strconv.Itoa(i + 1), Label: [...]string{"一", "二", "三", "四", "五", "六", "日"}[i], Big: strconv.Itoa(21 + i)}
	}
	posters := make(ui.Nodes, 6)
	for i := range posters {
		name := fmt.Sprintf(word(r, "第 %d 张海报", "Poster %d", "ポスター %d"), i+1)
		posters[i] = ui.Press{ID: fmt.Sprintf("p%d", i), Label: name, Action: ui.Action{Do: "hello"}, Children: ui.Nodes{
			ui.Image{Src: []ui.Source{"asset:hill.webp", "asset:sea.webp", "asset:night.webp"}[i%3], Alt: "", Ratio: "2:3", Top: ui.Nodes{ui.Tag{Text: fmt.Sprintf("%02d:30", 18+i)}}},
			ui.Text{Text: name, Style: "title", Lines: 1}, ui.Text{Text: word(r, "星期", "Day ", "曜日 ") + day, Style: "note"},
		}}
	}
	return ui.Nodes{
		ui.Tabs{ID: "days", Param: "day", Value: day, Look: "days", Items: days},
		ui.Grid{Min: "poster", Gap: ui.M, Children: posters},
		ui.Heading{Level: 2, Text: word(r, "音频和播放条", "Audio and playback", "音声と再生バー")},
		ui.Grid{Min: ui.L, Gap: ui.M, Children: ui.Nodes{
			ui.Audio{
				ID:       "clip",
				Title:    word(r, "晚风小调（试听）", "Evening breeze (preview)", "夜風のメロディ（試聴）"),
				Subtitle: word(r, "本地音频资产 · 支持拖动进度", "Bundled asset · seekable", "同梱音声 · シーク対応"),
				Src:      "asset:chime.wav",
				Cover:    "asset:night.webp",
				Tone:     ui.Lilac,
			},
			ui.Audio{
				ID:       "jukebox",
				Title:    word(r, "海边点歌台", "Seaside jukebox", "海辺のリクエスト"),
				Subtitle: word(r, "莫芙 · 正在播放", "Mofu · Now playing", "モフ · 再生中"),
				Cover:    "asset:sea.webp",
				Duration: 243,
				Position: 102,
				Playing:  true,
				Tone:     ui.Sky,
				OnPrev:   &ui.Action{Do: "hello"},
				OnPause:  &ui.Action{Do: "hello"},
				OnNext:   &ui.Action{Do: "hello"},
			},
		}},
		ui.Heading{Level: 2, Text: word(r, "点开看大图", "Tap to enlarge", "タップで拡大")},
		ui.Gallery{ID: "album", Images: []ui.Image{
			{Src: "asset:hill.webp", Alt: word(r, "山坡", "Hills", "丘")}, {Src: "asset:sea.webp", Alt: word(r, "海边", "The sea", "海")}, {Src: "asset:night.webp", Alt: word(r, "夜晚", "Night", "夜")},
		}},
		ui.Markdown{Reading: true, Text: word(r,
			"## 长文\n\n适合长时间阅读的字号和行距，支持 **加粗**、`代码`、[外面的链接](https://example.com) 和列表：\n\n- 第一条\n- 第二条\n\n> 引用别人的一句话。",
			"## Long text\n\nComfortable size and spacing, with **bold**, `code`, [outside links](https://example.com) and lists:\n\n- One\n- Two\n\n> Something someone said.",
			"## 長い文章\n\n読みやすい大きさと行間。**太字**、`コード`、[外部リンク](https://example.com)、箇条書きが使えます。\n\n- 1 つめ\n- 2 つめ\n\n> 誰かの言葉。")},
		ui.Link{Text: word(r, "打开外面的网站前会显示域名", "Outside links show the domain first", "外部サイトを開く前にドメインを表示"), Action: ui.Action{Href: "https://example.com/"}},
	}
}

func data(r plugin.UIRequest) ui.Nodes {
	now := time.Now()
	month := r.Param("date", now.Format("2006-01"))
	value := ""
	if len(month) > 7 {
		value, month = month, month[:7]
	}
	items := make([]ui.ListItem, 4)
	for i := range items {
		items[i] = ui.ListItem{
			Key: strconv.Itoa(i), Title: fmt.Sprintf(word(r, "第 %d 件事", "Item %d", "%d 件め"), i+1), Text: word(r, "一行说明", "One line about it", "ひとことの説明"),
			Lead: ui.Nodes{ui.Avatar{Name: string(rune('A' + i))}}, Unread: i < 2, Group: []string{word(r, "今天", "Today", "今日"), word(r, "更早", "Earlier", "それ以前")}[i/2],
			Menu: []ui.MenuItem{{Label: word(r, "打个招呼", "Say hi", "あいさつする"), Action: ui.Action{Do: "hello"}}},
		}
	}
	return ui.Nodes{
		ui.Row{Gap: ui.S, Wrap: true, Children: ui.Nodes{
			ui.Filter{ID: "kind", Param: "kind", Label: word(r, "种类", "Kind", "種類"), Value: r.Param("kind", "all"), Options: []ui.Option{
				{Value: "all", Label: word(r, "全部", "All", "すべて")}, {Value: "new", Label: word(r, "没看的", "Unread", "未読"), Note: "2"},
			}},
			ui.Filter{ID: "tags", Param: "tags", Multi: true, Label: word(r, "标签", "Tags", "タグ"), Value: r.Param("tags", ""), Options: []ui.Option{
				{Value: "a", Label: word(r, "生活", "Life", "生活")}, {Value: "b", Label: word(r, "音乐", "Music", "音楽")}, {Value: "c", Label: word(r, "旅行", "Travel", "旅行")},
			}},
		}},
		ui.Grid{Min: ui.L, Gap: ui.L, Children: ui.Nodes{
			ui.List{ID: "list", Items: items, Param: "item", Selected: r.Param("item", "0"), Bulk: []ui.MenuItem{{Label: word(r, "都看过了", "Mark as read", "既読にする"), Action: ui.Action{Do: "hello"}}}},
			ui.List{ID: "queue", Numbered: true, Order: &ui.Action{Do: "hello"}, Items: []ui.ListItem{
				{Key: "a", Title: word(r, "拖我换位置", "Drag me", "ドラッグで並べ替え")}, {Key: "b", Title: word(r, "键盘也能搬", "Arrow keys work too", "矢印キーでも動かせます")}, {Key: "c", Title: word(r, "排在最后", "Last in line", "いちばん後ろ")},
			}},
			ui.Calendar{ID: "calendar", Param: "date", Month: month, Value: value, Marks: []ui.DayMark{{Date: month + "-05", Text: "2", Tone: ui.Mint}, {Date: month + "-18", Text: word(r, "见面", "Meet", "会う"), Tone: ui.Pink}}},
			ui.Tree{ID: "tree", Param: "folder", Value: r.Param("folder", "all"), Branches: []ui.Branch{
				{Key: "all", Text: word(r, "全部", "All", "すべて"), Icon: "list", Count: 12},
				{Key: "life", Text: word(r, "生活", "Life", "生活"), Icon: "heart", Open: true, Branches: []ui.Branch{{Key: "food", Text: word(r, "吃的", "Food", "食べもの"), Count: 3}, {Key: "plants", Text: word(r, "植物", "Plants", "植物")}}},
			}},
			ui.Timeline{ID: "moments", Items: []ui.Moment{
				{Key: "1", At: now.Add(-20 * time.Minute).Format(time.RFC3339), Title: word(r, "莫芙", "Mofu", "モフ"), Lead: ui.Nodes{ui.Avatar{Name: "莫"}}, Children: ui.Nodes{ui.Text{Text: word(r, "今天的云像一只猫。", "Today's cloud looks like a cat.", "今日の雲は猫みたい。")}, ui.Image{Src: "asset:hill.webp", Alt: word(r, "云", "A cloud", "雲"), Ratio: "16:9", Preview: true}}},
				{Key: "2", At: now.Add(-26 * time.Hour).Format(time.RFC3339), Title: word(r, "小满", "Man", "マン"), Lead: ui.Nodes{ui.Avatar{Name: "满"}}, Children: ui.Nodes{ui.Text{Text: word(r, "窗台上的花开了。", "The flowers on the sill opened.", "窓辺の花が咲きました。")}}},
			}},
		}},
	}
}

func charts(r plugin.UIRequest) ui.Nodes {
	week := []string{"12-21", "12-22", "12-23", "12-24", "12-25", "12-26", "12-27"}
	a, b := []float64{12, 18, 9, 24, 31, 22, 27}, []float64{6, 9, 14, 11, 16, 19, 13}
	one, two := word(r, "窗口", "Window", "ウィンドウ"), word(r, "聊天室", "Rooms", "ルーム")
	sum := word(r, "这一周越来越多，25 日最多。", "Rising through the week, highest on the 25th.", "週の後半にかけて増え、25 日が最多。")
	card := func(title string, c ui.Chart) ui.Node {
		return ui.Container{Surface: "sunken", Children: ui.Nodes{ui.Heading{Level: 3, Text: title}, c}}
	}
	return ui.Nodes{
		ui.Grid{Min: ui.S, Children: ui.Nodes{
			ui.Stat{Value: "143", Label: word(r, "这周的消息", "messages this week", "今週のメッセージ"), Note: word(r, "比上周多 21", "21 more than last week", "先週より 21 件増"), Tone: ui.Mint},
			ui.Stat{Value: "27", Label: word(r, "今天的消息", "messages today", "今日のメッセージ"), Tone: ui.Sky},
			ui.Stat{Value: "3", Label: word(r, "要看一眼", "need a look", "要確認"), Tone: ui.Lemon},
		}},
		ui.Grid{Min: ui.L, Children: ui.Nodes{
			card(word(r, "折线", "Lines", "折れ線"), ui.Chart{Kind: "line", Labels: week, Series: []ui.Series{{Name: one, Values: a}, {Name: two, Values: b}}, Summary: sum}),
			card(word(r, "柱", "Bars", "棒"), ui.Chart{Kind: "bar", Labels: week, Series: []ui.Series{{Name: one, Values: a}, {Name: two, Values: b}}, Summary: sum}),
			card(word(r, "面积", "Area", "面"), ui.Chart{Kind: "area", Labels: week, Series: []ui.Series{{Name: one, Values: a}}, Summary: sum}),
			card(word(r, "占比", "Share", "割合"), ui.Chart{Kind: "pie", Labels: []string{one, two, "Telegram"}, Series: []ui.Series{{Name: "", Values: []float64{143, 88, 41}}}, Summary: word(r, "窗口占一半多。", "The window is just over half.", "ウィンドウが半分以上。")}),
		}},
		ui.Progress{Value: 0.42, Label: word(r, "播放进度", "Playback", "再生位置"), Start: "1:42", End: "4:03", Seconds: 243},
		ui.Progress{Value: 0.75, Label: word(r, "观看进度", "Episodes watched", "視聴状況"), Start: word(r, "看到第 9 集", "Episode 9", "9 話まで"), End: "12", Tone: ui.Mint},
		ui.Job{ID: "job", Label: word(r, "正在整理封面", "Sorting covers", "カバーを整理中"), Value: 0.3, Note: word(r, "12 张里的第 4 张", "4 of 12", "12 枚中 4 枚め"), Stop: &ui.Action{Do: "hello"}},
	}
}

func form(r plugin.UIRequest) ui.Nodes {
	low, high := 1.0, 10.0
	options := []ui.Option{{Value: "a", Label: word(r, "苹果", "Apple", "りんご")}, {Value: "b", Label: word(r, "香蕉", "Banana", "バナナ")}, {Value: "c", Label: word(r, "樱桃", "Cherry", "さくらんぼ")}}
	return ui.Nodes{ui.Container{Width: ui.M, Children: ui.Nodes{
		ui.Form{ID: "all", Submit: &ui.Action{Do: "submit"}, Children: ui.Nodes{
			ui.Field{Key: "name", Kind: "text", Required: true, Label: word(r, "名称", "Name", "名前"), Help: word(r, "收在问号里的说明。", "Explained behind the question mark.", "はてなの中の説明です。")},
			ui.Field{Key: "secret", Kind: "secret", Label: word(r, "密钥", "Key", "キー")},
			ui.Field{Key: "long", Kind: "long", Label: word(r, "多写几句", "A few lines", "長めの文章")},
			ui.Grid{Min: ui.S, Children: ui.Nodes{
				ui.Field{Key: "count", Kind: "number", Label: word(r, "几个", "How many", "個数"), Value: 3, Min: &low, Max: &high},
				ui.Field{Key: "color", Kind: "color", Label: word(r, "颜色", "Colour", "色"), Value: "#ff8fb3"},
				ui.Field{Key: "date", Kind: "date", Label: word(r, "哪天", "Day", "日付")},
				ui.Field{Key: "time", Kind: "time", Label: word(r, "几点", "Time", "時刻")},
			}},
			ui.Field{Key: "one", Kind: "select", Label: word(r, "选一个", "Pick one", "1 つ選ぶ"), Value: "a", Options: options},
			ui.Field{Key: "many", Kind: "multi", Label: word(r, "选几个", "Pick some", "いくつか選ぶ"), Value: []string{"b"}, Options: options},
			ui.Field{Key: "remind", Kind: "boolean", Label: word(r, "提醒我", "Remind me", "知らせる")},
			ui.Field{Key: "when", Kind: "datetime", Label: word(r, "什么时候提醒", "When", "いつ知らせる"), Required: true, When: &ui.When{Key: "remind", In: []any{true}}},
			ui.Field{Key: "file", Kind: "file", Accept: "image/*", Label: word(r, "图片", "Picture", "画像")},
		}},
		ui.Row{Gap: ui.S, Children: ui.Nodes{
			ui.Button{ID: "submit", Look: "primary", Label: word(r, "提交", "Submit", "送信"), Action: ui.Action{Do: "submit", Form: "all"}},
			ui.Button{ID: "off", Label: word(r, "不能点", "Not available", "押せません"), Disabled: true, Why: word(r, "示范一下不能点的样子", "Just to show the disabled look", "押せない状態の見本です"), Action: ui.Action{Do: "hello"}},
		}},
	}}}
}

func state(r plugin.UIRequest) ui.Nodes {
	hi := ui.Action{Do: "hello"}
	return ui.Nodes{
		ui.Row{Gap: ui.S, Wrap: true, Children: ui.Nodes{
			ui.Button{ID: "dialog", Label: word(r, "弹窗", "Dialog", "ダイアログ"), Action: ui.Action{Open: "box"}},
			ui.Button{ID: "drawer", Label: word(r, "抽屉", "Drawer", "引き出し"), Action: ui.Action{Open: "side"}},
			ui.Popover{ID: "pop", Label: word(r, "一小块", "Popover", "吹き出し"), Children: ui.Nodes{ui.Text{Text: word(r, "点外面就收起来。", "Tap outside to close it.", "外側を押すと閉じます。")}}},
			ui.Menu{ID: "menu", Label: word(r, "菜单", "Menu", "メニュー"), Items: []ui.MenuItem{{Label: word(r, "打个招呼", "Say hi", "あいさつする"), Icon: "heart", Action: hi}, {Label: word(r, "删除", "Delete", "削除"), Icon: "trash", Danger: true, Action: ui.Action{Do: "hello", Confirm: &ui.Confirm{Title: word(r, "真的删除？", "Really delete?", "本当に削除しますか？"), Text: word(r, "只是示范，不会删东西。", "Only a demo, nothing is deleted.", "見本なので何も消えません。"), Label: word(r, "删除", "Delete", "削除"), Danger: true}}}}},
			ui.Button{ID: "fail", Look: "danger", Label: word(r, "会出错的", "This one fails", "失敗する"), Action: ui.Action{Do: "fail"}},
			ui.Tag{Text: word(r, "正常", "Fine", "正常"), Tone: ui.Mint}, ui.Tag{Text: word(r, "等一等", "Waiting", "待機中"), Tone: ui.Lemon}, ui.Tag{Text: word(r, "停着", "Paused", "停止中")},
		}},
		ui.Grid{Min: ui.L, Children: ui.Nodes{
			ui.Empty{Icon: "archive", Title: word(r, "这里还是空的", "Nothing here yet", "まだ何もありません"), Text: word(r, "说清为什么空、接下来做什么。", "Say why, and what to do next.", "理由と次にすることを書きます。")},
			ui.Failed{Title: word(r, "这一块没取到", "This part did not load", "ここは読み込めませんでした"), Text: word(r, "别的内容照常能用。", "The rest still works.", "ほかは使えます。"), Retry: &hi},
		}},
		ui.Loading{ID: "wait", Lines: 3},
		ui.Dialog{ID: "box", Title: word(r, "弹窗", "Dialog", "ダイアログ"), Children: ui.Nodes{ui.Text{Text: word(r, "要先回答才能继续的事放在这里。", "For things that need an answer first.", "先に答えが必要なことに使います。")}}, Footer: ui.Nodes{ui.Button{ID: "ok", Look: "primary", Label: word(r, "好", "OK", "OK"), Action: ui.Action{Do: "close"}}}},
		ui.Drawer{ID: "side", Title: word(r, "抽屉", "Drawer", "引き出し"), Children: ui.Nodes{ui.Text{Text: word(r, "看细节又不离开这一页，手机上从底部拉起。", "Details without leaving the page. Slides up on phones.", "ページを離れずに詳細を見られます。スマホでは下から開きます。")}}},
	}
}

func reader(r plugin.UIRequest) ui.Nodes {
	folder, post := r.Param("folder", "all"), r.Param("post", "")
	items := make([]ui.ListItem, 9)
	for i := range items {
		items[i] = ui.ListItem{Key: strconv.Itoa(i + 1), Title: fmt.Sprintf(word(r, "第 %d 篇文章", "Article %d", "%d 本めの記事"), i+1), Text: word(r, "窗台上的植物，今天", "Plants on the sill, today", "窓辺の植物、今日"), Unread: i < 3}
	}
	active := 0
	if r.Route.Query["folder"] != "" {
		active = 1
	}
	body := ui.Nodes{ui.Empty{Icon: "news", Title: word(r, "选一篇来读", "Pick something to read", "記事を選んでください")}}
	if post != "" {
		active = 2
		body = ui.Nodes{ui.Markdown{Reading: true, Text: fmt.Sprintf("# %s\n\n![](asset:hill.webp)\n\n%s", items[min(max(atoi(post), 1), len(items))-1].Title, word(r, "正文在这里，左边两栏各自滚动，互不影响。", "The article goes here. Each pane scrolls on its own.", "本文はここです。左の 2 列は別々にスクロールします。"))}}
	}
	return ui.Nodes{ui.Split{ID: "reader", Narrow: "drill", Active: active, Panes: []ui.Pane{
		{Title: word(r, "目录", "Folders", "目次"), Width: ui.S, Children: ui.Nodes{ui.Tree{ID: "folders", Param: "folder", Value: folder, Branches: []ui.Branch{
			{Key: "all", Text: word(r, "全部", "All", "すべて"), Icon: "list", Count: 9}, {Key: "star", Text: word(r, "收藏", "Starred", "お気に入り"), Icon: "star"},
		}}}},
		{Title: word(r, "文章", "Articles", "記事"), Width: ui.M, Back: &ui.Action{Set: map[string]string{"folder": ""}}, Children: ui.Nodes{ui.List{ID: "posts", Param: "post", Selected: post, Items: items}}},
		{Title: word(r, "正文", "Reading", "本文"), Width: ui.Fill, Back: &ui.Action{Set: map[string]string{"post": ""}}, Children: body},
	}}}
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

func (a *app) actGallery(_ context.Context, r plugin.UIRequest) (ui.Reply, error) {
	switch r.Action {
	case "hello":
		return ui.Reply{Toast: &ui.Toast{Text: word(r, "你好呀", "Hello there", "こんにちは")}}, nil
	case "close":
		return ui.Reply{Close: "box"}, nil
	case "fail":
		return ui.Reply{}, errors.New(word(r, "示范一下出错的样子", "This is what an error looks like", "エラーの見本です"))
	case "submit":
		if name, _ := r.Form["name"].(string); len([]rune(name)) > 10 {
			return ui.Reply{Errors: map[string]string{"name": word(r, "最多 10 个字", "At most 10 characters", "10 文字まで")}}, nil
		}
		return ui.Reply{Toast: &ui.Toast{Tone: ui.Mint, Text: fmt.Sprintf(word(r, "收到 %d 项", "Received %d fields", "%d 項目を受け取りました"), len(r.Form))}}, nil
	}
	return ui.Reply{}, errors.New("没有这个操作")
}
