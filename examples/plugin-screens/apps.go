package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

// 给使用者看的三个应用。数据归谁由 MofuBot 按看的人决定，这里不写任何人的编号。

// jot 是小本子里的一条。
type jot struct {
	Text    string    `json:"text"`
	Starred bool      `json:"starred,omitempty"`
	At      time.Time `json:"at"`
}

var jots = plugin.Collection[jot]{Name: "jots", Scope: plugin.PerUser}

func fresh() string { return fmt.Sprintf("%020d", time.Now().UnixNano()) }

func title(text string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if r := []rune(first); len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return first
}

// keep 是消息菜单里的一项，只拿到点的那一条。
func (a *app) keep(ctx context.Context, r plugin.UIRequest) (ui.Reply, error) {
	text := strings.TrimSpace(r.Context["text"])
	if text == "" {
		return ui.Reply{}, errors.New(word(r, "这句话里没有文字", "There is no text in this message", "文字がありません"))
	}
	if err := jots.Put(ctx, a.host, fresh(), jot{Text: text, At: time.Now()}); err != nil {
		return ui.Reply{}, err
	}
	return ui.Reply{Toast: &ui.Toast{Text: word(r, "记到小本子里了", "Noted", "メモ帳に残しました")}}, nil
}

// lot 是输入框旁的一项，说一句话就结束。
func (a *app) lot(_ context.Context, r plugin.UIRequest) (ui.Reply, error) {
	lots := []string{
		word(r, "大吉，今天适合开口", "Great luck. Say it today.", "大吉。今日は言ってみよう"),
		word(r, "小吉，先喝口水", "Some luck. Have some water first.", "小吉。まず水を一杯"),
		word(r, "平，照常就好", "Steady. Carry on as usual.", "平。いつもどおりで"),
	}
	return ui.Reply{Toast: &ui.Toast{Text: lots[rand.IntN(len(lots))]}}, nil
}

func (a *app) openNotebook(ctx context.Context, r plugin.UIRequest) (ui.View, error) {
	list, _, err := jots.List(ctx, a.host, "", "")
	if err != nil {
		return ui.View{}, err
	}
	slices.SortFunc(list, func(x, y plugin.Entry[jot]) int { return cmp.Compare(y.Key, x.Key) })
	starred := strings.HasPrefix(r.Route.Path, "/starred")
	base, part := "/", 0
	if starred {
		base, part = "/starred", 1
	}
	q := strings.ToLower(r.Param("q", ""))
	shown := slices.DeleteFunc(slices.Clone(list), func(e plugin.Entry[jot]) bool {
		return starred && !e.Value.Starred || !strings.Contains(strings.ToLower(e.Value.Text), q)
	})
	items := make([]ui.ListItem, len(shown))
	for i, e := range shown {
		items[i] = ui.ListItem{Key: e.Key, Title: title(e.Value.Text), Text: e.Value.At.Format("01-02 15:04"), Lead: ui.Nodes{ui.Icon{Name: "doc", Tone: ui.Lemon}}}
	}
	view := ui.View{
		Tone: ui.Lemon, Dots: true,
		Nav: []ui.NavItem{
			{Label: word(r, "全部", "All", "すべて"), To: "/", Icon: "diary"}, {Label: word(r, "星标", "Starred", "スター"), To: "/starred", Icon: "sticker"},
		},
		Tools: ui.Nodes{ui.Search{ID: "find", Param: "q", Value: r.Param("q", ""), Placeholder: word(r, "找一条", "Find a note", "メモを探す")}},
	}
	compose := ui.Dialog{
		ID: "new", Title: word(r, "记一条", "New note", "メモを書く"),
		Children: ui.Nodes{ui.Form{ID: "write", Children: ui.Nodes{
			ui.Field{Key: "text", Kind: "long", Required: true, Label: word(r, "写点什么", "What to remember", "覚えておきたいこと")},
		}}},
		Footer: ui.Nodes{ui.Button{ID: "save", Look: "primary", Label: word(r, "记下", "Save", "残す"), Action: ui.Action{Do: "write", Form: "write"}}},
	}
	write := ui.Button{ID: "add", Icon: "add", Look: "primary", Label: word(r, "记一条", "New note", "メモを書く"), Action: ui.Action{Open: "new"}}
	if len(list) == 0 {
		view.Tools = nil
		view.Children = ui.Nodes{ui.Empty{
			Icon: "diary", Title: word(r, "本子还是空的", "Nothing here yet", "まだ何もありません"),
			Text:     word(r, "聊天时点开我说的话，可以记到这里。", "Tap something I said in the chat to keep it here.", "チャットで私の言葉をタップすると、ここに残せます。"),
			Children: ui.Nodes{write},
		}, compose}
		return view, nil
	}
	at := slices.IndexFunc(shown, func(e plugin.Entry[jot]) bool { return e.Key == r.Param("note", "") })
	active := 0
	if at >= 0 {
		active = 1
	} else {
		at = 0
	}
	left := ui.Pane{
		Title: word(r, "小本子", "Notebook", "メモ帳"), Width: ui.M,
		Head: ui.Nodes{ui.Row{Justify: "between", Children: ui.Nodes{ui.Heading{Level: 1, Text: view.Nav[part].Label}, write}}},
		Children: ui.Nodes{ui.List{ID: "jots", Param: "note", Items: items, Selected: func() string {
			if len(shown) == 0 {
				return ""
			}
			return shown[at].Key
		}(), Empty: ui.Nodes{ui.Text{Text: word(r, "没有找到", "Nothing found", "見つかりません"), Tone: ui.Muted}}}},
	}
	right := ui.Pane{Children: ui.Nodes{ui.Empty{Icon: "diary", Title: word(r, "挑一条看看", "Pick a note", "メモを選んでください")}}}
	if len(shown) > 0 {
		e := shown[at]
		star := word(r, "加星标", "Star", "スターを付ける")
		if e.Value.Starred {
			star = word(r, "去掉星标", "Unstar", "スターを外す")
		}
		right = ui.Pane{
			Back: &ui.Action{To: base},
			Head: ui.Nodes{ui.Row{Justify: "end", Gap: ui.S, Children: ui.Nodes{
				ui.Button{ID: "star", Icon: "sticker", Label: star, Action: ui.Action{Do: "star", Args: map[string]any{"key": e.Key}}},
				ui.Button{ID: "drop", Icon: "trash", Bare: true, Label: word(r, "删除", "Delete", "削除"), Action: ui.Action{Do: "drop", Args: map[string]any{"key": e.Key}, Confirm: &ui.Confirm{
					Title: word(r, "删除这一条？", "Delete this note?", "このメモを削除しますか？"), Label: word(r, "删除", "Delete", "削除"), Danger: true,
				}}},
			}}},
			Children: ui.Nodes{ui.Text{Text: e.Value.At.Format("2006-01-02 15:04"), Style: "note", Tone: ui.Muted}, ui.Markdown{Reading: true, Text: e.Value.Text}},
		}
		if at+1 < len(shown) {
			right.Foot = ui.Nodes{ui.Row{Justify: "end", Children: ui.Nodes{ui.Button{ID: "next", Icon: "next", Label: word(r, "下一条", "Next", "次へ"), Action: ui.Action{Set: map[string]string{"note": shown[at+1].Key}}}}}}
		}
	}
	view.Children = ui.Nodes{ui.Split{ID: "book", Narrow: "drill", Active: active, Panes: []ui.Pane{left, right}}, compose}
	return view, nil
}

func (a *app) actNotebook(ctx context.Context, r plugin.UIRequest) (ui.Reply, error) {
	key, _ := r.Args["key"].(string)
	switch r.Action {
	case "write":
		text, _ := r.Form["text"].(string)
		if strings.TrimSpace(text) == "" {
			return ui.Reply{Errors: map[string]string{"text": word(r, "先写点什么", "Write something first", "何か書いてください")}}, nil
		}
		return ui.Reply{Close: "new", Reload: true}, jots.Put(ctx, a.host, fresh(), jot{Text: strings.TrimSpace(text), At: time.Now()})
	case "star":
		return ui.Reply{Reload: true}, jots.Update(ctx, a.host, key, func(v *jot) error { v.Starred = !v.Starred; return nil })
	case "drop":
		return ui.Reply{To: "/"}, jots.Delete(ctx, a.host, key)
	}
	return ui.Reply{}, errors.New(word(r, "没有这个操作", "No such action", "その操作はありません"))
}

// slip 是留言墙上的一条。
type slip struct {
	Who  string `json:"who"`
	Text string `json:"text"`
}

var slips = plugin.Collection[slip]{Name: "slips", Scope: plugin.PerRoom}

// openBoard 是一个聊天室共用的。别的聊天室是另一面墙，写法里不用区分。
func (a *app) openBoard(ctx context.Context, r plugin.UIRequest) (ui.View, error) {
	list, _, err := slips.List(ctx, a.host, "", "")
	if err != nil {
		return ui.View{}, err
	}
	slices.Reverse(list)
	tones := []string{ui.Pink, ui.Lemon, ui.Mint, ui.Lilac}
	cards := ui.Nodes{}
	for i, e := range list {
		c := ui.Container{Surface: "card", Tone: tones[(len(list)-i)%len(tones)], Children: ui.Nodes{
			ui.Text{Text: e.Value.Text, Style: "title"}, ui.Text{Text: e.Value.Who, Style: "note", Tone: ui.Muted},
		}}
		if r.Viewer.Manage {
			c.Children = append(c.Children, ui.Button{ID: "off" + e.Key, Look: "quiet", Label: word(r, "取下", "Take down", "はがす"), Action: ui.Action{Do: "off", Args: map[string]any{"key": e.Key}}})
		}
		cards = append(cards, c)
	}
	body := ui.Node(ui.Grid{Min: ui.S, Gap: ui.M, Children: cards})
	if len(cards) == 0 {
		body = ui.Empty{Icon: "bubbles", Title: word(r, "墙上还没有留言", "The wall is empty", "まだ伝言はありません")}
	}
	return ui.View{Tone: ui.Sky, Children: ui.Nodes{
		ui.Heading{Level: 1, Text: r.Viewer.RoomName},
		ui.Form{ID: "say", Submit: &ui.Action{Do: "put"}, Label: word(r, "贴上去", "Pin it", "貼る"), Children: ui.Nodes{
			ui.Field{Key: "text", Kind: "text", Required: true, Label: word(r, "留一句话", "Leave a message", "ひとこと残す")},
		}},
		body,
	}}, nil
}

func (a *app) actBoard(ctx context.Context, r plugin.UIRequest) (ui.Reply, error) {
	switch r.Action {
	case "put":
		text, _ := r.Form["text"].(string)
		if text = strings.TrimSpace(text); text == "" {
			return ui.Reply{Errors: map[string]string{"text": word(r, "先写点什么", "Write something first", "何か書いてください")}}, nil
		}
		if err := slips.Put(ctx, a.host, fresh(), slip{Who: r.Viewer.Name, Text: text}); err != nil {
			return ui.Reply{}, err
		}
	case "off":
		// 按钮只给管理的人看，操作时仍要再看一次
		if !r.Viewer.Manage {
			return ui.Reply{}, errors.New(word(r, "只有管理的人能取下", "Only room managers can do this", "管理者だけができます"))
		}
		key, _ := r.Args["key"].(string)
		if err := slips.Delete(ctx, a.host, key); err != nil {
			return ui.Reply{}, err
		}
	}
	// 只告诉大家有变化，由每个人自己来取，不把一个人看到的推给别人
	_, _ = a.host.Push(ctx, plugin.UIPushParams{UI: "board", SiteID: r.Viewer.SiteID, RoomID: r.Viewer.RoomID, Reload: true})
	return ui.Reply{Reload: true}, nil
}

// stroke 是画板上的一笔，坐标是相对画布的千分比。
type stroke struct {
	Tone   string `json:"tone"`
	Points []int  `json:"points"`
}

const maxPoints = 800

var strokes = plugin.Collection[stroke]{Name: "strokes", Scope: plugin.PerSite}

// callPad 回应画板的网页，网页的源码在 pad 文件夹里。
func (a *app) callPad(ctx context.Context, r plugin.AppRequest) (any, error) {
	switch r.Method {
	case "strokes":
		all := []stroke{}
		for after := ""; ; {
			list, next, err := strokes.List(ctx, a.host, "", after)
			if err != nil {
				return nil, err
			}
			for _, e := range list {
				all = append(all, e.Value)
			}
			if next == "" {
				return all, nil
			}
			after = next
		}
	case "draw":
		var s stroke
		if err := r.Decode(&s); err != nil {
			return nil, err
		}
		if n := len(s.Points); n < 4 || n%2 == 1 || n > maxPoints || slices.ContainsFunc(s.Points, func(v int) bool { return v < 0 || v > 1000 }) {
			return nil, errors.New("这一笔画不上去")
		}
		if err := strokes.Put(ctx, a.host, fresh(), s); err != nil {
			return nil, err
		}
		_, err := a.host.Push(ctx, plugin.UIPushParams{UI: "pad", SiteID: r.Viewer.SiteID, Event: "stroke", Data: s})
		return nil, err
	case "clear":
		// 一次最多读一页，删到读不出来为止
		for {
			list, _, err := strokes.List(ctx, a.host, "", "")
			if err != nil {
				return nil, err
			}
			if len(list) == 0 {
				break
			}
			for _, e := range list {
				if err := strokes.Delete(ctx, a.host, e.Key); err != nil {
					return nil, err
				}
			}
		}
		_, err := a.host.Push(ctx, plugin.UIPushParams{UI: "pad", SiteID: r.Viewer.SiteID, Event: "clear"})
		return nil, err
	}
	return nil, errors.New("没有这个方法")
}
