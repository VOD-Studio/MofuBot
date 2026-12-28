package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// testdata 里的界面 TypeScript 也会检查一遍，两边的类型要保持一致。
func TestSamples(t *testing.T) {
	files, err := filepath.Glob("testdata/*.json")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	for _, name := range files {
		raw, err := os.ReadFile(name) // #nosec G304
		if err != nil {
			t.Fatal(err)
		}
		var v View
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if err := v.Check(); err != nil {
			t.Errorf("%s：%v", name, err)
		}
		again, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var want, got map[string]any
		if json.Unmarshal(raw, &want) != nil || json.Unmarshal(again, &got) != nil {
			t.Fatal("不是 JSON")
		}
		if diff := missing(want, got, ""); diff != "" {
			t.Errorf("%s 编码后少了或变了 %s", name, diff)
		}
	}
}

// 新版插件用了这个版本没有的节点时，保留它和它的 fallback，其他内容照常显示。
func TestUnknown(t *testing.T) {
	const raw = `{"children":[{"type":"hologram","id":"future","fallback":[{"type":"text","text":"更新 MofuBot 后可以看到"}]}]}`
	var v View
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatal(err)
	}
	if err := v.Check(); err != nil {
		t.Error(err)
	}
	if again, err := json.Marshal(v); err != nil || string(again) != raw {
		t.Errorf("%s %v", again, err)
	}
}

// missing 找出 want 里有、got 里没有或不同的内容。
func missing(want, got any, at string) string {
	switch w := want.(type) {
	case map[string]any:
		g, _ := got.(map[string]any)
		for k, v := range w {
			if diff := missing(v, g[k], at+"."+k); diff != "" {
				return diff
			}
		}
		return ""
	case []any:
		g, _ := got.([]any)
		if len(g) != len(w) {
			return at
		}
		for i := range w {
			if diff := missing(w[i], g[i], at); diff != "" {
				return diff
			}
		}
		return ""
	}
	if !reflect.DeepEqual(want, got) {
		return at
	}
	return ""
}

func TestCheck(t *testing.T) {
	deep := Nodes{Text{Text: "底"}}
	for range MaxDepth {
		deep = Nodes{Stack{Children: deep}}
	}
	branch := Branch{Key: "b", Text: "b"}
	for range MaxDepth + 1 {
		branch = Branch{Key: "b", Text: "b", Branches: []Branch{branch}}
	}
	do := Action{Do: "x"}
	many := make(Nodes, MaxNodes+1)
	for i := range many {
		many[i] = Text{}
	}
	for want, list := range map[string]Nodes{
		"界面是空的":            nil,
		"嵌套超过 24 层":        deep,
		"tree t 嵌套超过 24 层": {Tree{ID: "t", Param: "p", Branches: []Branch{branch}}},
		"节点超过 4000 个":      many,
		"id a 重复了":         {Button{ID: "a", Label: "甲", Action: do}, Stack{Children: Nodes{Tag{ID: "a"}}}},
		"button 没有写 id":    {Button{Label: "甲", Action: do}},
		"没有写 label":        {Button{ID: "a", Action: do}},
		"look 不能是":         {Button{ID: "a", Label: "甲", Look: "glow", Action: do}},
		"有 501 项":          {List{ID: "l", Items: make([]ListItem, MaxItems+1)}},
		"要写一项":             {Button{ID: "a", Label: "甲"}},
		"里写一项":             {Button{ID: "a", Label: "甲", Action: Action{Do: "x", To: "/"}}},
		"只能和 do 一起用":       {Link{Action: Action{To: "/", Form: "f"}}},
		"要以 / 开头":          {Link{Action: Action{To: "show"}}},
		"要以 https:// 开头":   {Link{Action: Action{Href: "javascript:alert(1)"}}},
		"要写 title 和 label": {Link{Action: Action{Do: "x", Confirm: &Confirm{}}}},
		"要打开的 d 不在界面里":     {Link{Action: Action{Open: "d"}}},
		"有 1 格，应有 2 格":     {Table{ID: "t", Columns: []Column{{Key: "a"}, {Key: "b"}}, Rows: []TableRow{{Key: "r", Cells: Nodes{Text{}}}}}},
		"与 labels 数量不同":    {Chart{Kind: "bar", Summary: "涨了", Labels: []string{"一"}, Series: []Series{{}}}},
		"asset:../secret":  {Image{Src: "asset:../secret"}},
		"asset:/etc":       {Image{Src: "asset:/etc/passwd"}},
		"http://a.example": {Image{Src: "remote:http://a.example/a.png"}},
		"https://a.exam":   {Image{Src: "https://a.example/a.png"}},
		"data:text/html":   {Avatar{Src: "data:text/html,x"}},
		"要有 2-4 栏":         {Split{ID: "s", Panes: make([]Pane, 1)}},
		"最多 1024 KB":       {Text{Text: strings.Repeat("字", MaxBytes/3)}},
		"时长与进度不能为负数":       {Audio{Title: "坏音频", Duration: -1}},
	} {
		err := View{Children: list}.Check()
		if want == "要写一项" {
			want = "里写一项"
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("想要 %q，得到 %v", want, err)
		}
	}
	if err := (View{Refresh: 1, Children: Nodes{Text{}}}).Check(); err == nil {
		t.Error("刷新不能太快")
	}
	if err := (View{Children: Nodes{nil, Text{Text: "有一项按条件没有放"}}}).Check(); err != nil {
		t.Error(err)
	}
	if err := (View{Children: Nodes{Audio{
		ID: "player", Title: "晚风小调", Subtitle: "莫芙", Src: "data:audio/wav;base64,UklGRg==",
		Cover: "asset:cover.png", Duration: 120, Position: 15, Playing: true, Tone: Lilac,
		OnPlay: &Action{Do: "play"}, OnPause: &Action{Do: "pause"}, OnPrev: &Action{Do: "prev"}, OnNext: &Action{Do: "next"},
	}}}).Check(); err != nil {
		t.Errorf("合法的音频节点不应报错：%v", err)
	}
}

func TestReply(t *testing.T) {
	good := Reply{Ops: []Op{{Op: Replace, ID: "a", Nodes: Nodes{Button{ID: "a", Label: "甲", Action: Action{Open: "已有的弹窗"}}}}, {Op: Remove, ID: "b"}}, Toast: &Toast{Text: "好"}}
	if err := good.Check(); err != nil {
		t.Error(err)
	}
	for _, bad := range []Reply{
		{Ops: []Op{{Op: Replace, ID: "a"}}}, {Ops: []Op{{Op: Remove}}}, {Ops: []Op{{Op: "move", ID: "a"}}}, {Ops: make([]Op, MaxOps+1)},
		{Ops: []Op{{Op: Remove, ID: "a"}}, View: &View{Children: Nodes{Text{}}}}, {View: &View{}}, {To: "https://example.com"},
	} {
		if bad.Check() == nil {
			t.Errorf("不应接受 %+v", bad)
		}
	}
}
