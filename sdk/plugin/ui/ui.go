// Package ui 是插件界面的组件树。插件只说明有什么、怎么摆，样子、主题、键盘和读屏由 MofuBot 负责。
//
// 会变化、能操作或保存输入的节点要有 ID，同一棵树里不能重复，局部更新按它找到位置。
package ui

import (
	"encoding/json"
	"fmt"
	"reflect"
)

// Node 是组件树的一个节点，由本包里的各个类型实现。
type Node interface{ kind() string }

// Nodes 是一组节点，空的一项会被去掉，方便按条件放入。
type Nodes []Node

// View 是整个界面。
type View struct {
	Title string `json:"title,omitempty"`
	// Nav 是应用里的几个部分，手机上排在底部。只用在 app。
	Nav []NavItem `json:"nav,omitempty"`
	// Tools 显示在最上面一行的右边，例如搜索。只用在 app。
	Tools Nodes `json:"tools,omitempty"`
	// Tone 是整页的底色，Dots 加上圆点。只用在有自己网页的 app，后台里不变。
	Tone     string `json:"tone,omitempty" enum:"mint,lemon,lilac,pink,sky,muted"`
	Dots     bool   `json:"dots,omitempty"`
	Children Nodes  `json:"children"`
	// Refresh 是多少秒后重新索取，0 表示不自动刷新，最短 5 秒。能推送时不要用它。
	Refresh int `json:"refresh,omitempty"`
}

// NavItem 是应用的一个部分，To 是它的路径。现在的路径在它下面时显示成选中，几个都符合时取最长的。
type NavItem struct {
	Label string `json:"label" ui:"required"`
	To    string `json:"to" ui:"required"`
	Icon  string `json:"icon,omitempty"`
}

// 间距和尺寸只有几档，具体多大由 MofuBot 决定。
const (
	None = "none"
	XS   = "xs"
	S    = "s"
	M    = "m"
	L    = "l"
	XL   = "xl"
	// Fill 占满剩下的宽度。
	Fill = "fill"
)

// 语气决定颜色。
const (
	Mint  = "mint"
	Lemon = "lemon"
	Lilac = "lilac"
	Pink  = "pink"
	Sky   = "sky"
	// Muted 是不重要的文字，Danger 是出错或不能撤销的。
	Muted  = "muted"
	Danger = "danger"
)

// Action 是点下之后做什么，Do、To、Href、Set、Open 里只写一项。
type Action struct {
	// Do 交给插件的 Act 处理，Args 一起带上。
	Do   string         `json:"do,omitempty"`
	Args map[string]any `json:"args,omitempty"`
	// Form 是要一起提交的表单的 ID，填得不对时不提交。
	Form string `json:"form,omitempty"`
	// To 换到界面里的另一个路径，例如 /show/42。
	To string `json:"to,omitempty"`
	// Href 打开外面的 https 网址，打开前会显示域名。
	Href string `json:"href,omitempty"`
	// Set 改动地址里的参数，空字符串表示去掉。
	Set map[string]string `json:"set,omitempty"`
	// Open 打开同一棵树里的 Dialog 或 Drawer。
	Open string `json:"open,omitempty"`
	// Confirm 先问一遍再执行。
	Confirm *Confirm `json:"confirm,omitempty"`
}

// Confirm 是执行之前问的话。
type Confirm struct {
	Title string `json:"title"`
	Text  string `json:"text,omitempty"`
	// Label 是同意的按钮，写清做什么，例如“删除 3 条”。
	Label  string `json:"label"`
	Danger bool   `json:"danger,omitempty"`
}

// Option 是一个可以选的值。
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
	// Big 是名称下面的大字，只在 Tabs 的 days 里显示，例如几号。
	Big string `json:"big,omitempty"`
	// Note 是跟在后面的小字，例如数量。
	Note string `json:"note,omitempty"`
}

// Paging 说明列表的分页，翻页时改动地址里的 Param。
type Paging struct {
	Param string `json:"param"`
	// Prev 和 Next 是上一页、下一页的值，空的不能翻。
	Prev string `json:"prev,omitempty"`
	Next string `json:"next,omitempty"`
	// Note 例如“第 2 页，共 5 页”。
	Note string `json:"note,omitempty"`
}

// 局部更新的做法。
const (
	Replace = "replace"
	Remove  = "remove"
	// Append 和 Prepend 加在 ID 所指节点的 children 的末尾或开头。
	Append  = "append"
	Prepend = "prepend"
)

// Op 是一处局部更新。
type Op struct {
	Op    string `json:"op" enum:"replace,remove,append,prepend"`
	ID    string `json:"id"`
	Nodes Nodes  `json:"nodes,omitempty"`
}

// Toast 是一句提示，Tone 为空时是普通的提示。
type Toast struct {
	Text string `json:"text"`
	Tone string `json:"tone,omitempty" enum:"mint,lemon,lilac,pink,sky,muted,danger"`
}

// Reply 是一次操作的结果，几项可以同时写。全部为空表示没有变化。
type Reply struct {
	Ops []Op `json:"ops,omitempty"`
	// View 换掉整个界面。
	View  *View  `json:"view,omitempty"`
	Toast *Toast `json:"toast,omitempty"`
	// To 换到另一个路径，Reload 按现在的地址重新索取。
	To     string `json:"to,omitempty"`
	Reload bool   `json:"reload,omitempty"`
	// Close 关掉这个 ID 的 Dialog 或 Drawer。
	Close string `json:"close,omitempty"`
	// Errors 是表单里各项的错误，键是 Field 的 Key。有错误时填的内容会留着。
	Errors map[string]string `json:"errors,omitempty"`
}

// Unknown 是这个版本不认识的节点，有 Fallback 时显示它。新版 SDK 用它兼容旧版的 MofuBot。
type Unknown struct {
	Type     string `json:"-"`
	ID       string `json:"id,omitempty"`
	Fallback Nodes  `json:"fallback,omitempty"`
}

func (u Unknown) kind() string { return u.Type }

// MarshalJSON 实现 json.Marshaler。
func (list Nodes) MarshalJSON() ([]byte, error) {
	out := make([]json.RawMessage, 0, len(list))
	for _, n := range list {
		if n == nil {
			continue
		}
		raw, err := encode(n)
		if err != nil {
			return nil, err
		}
		out = append(out, raw)
	}
	return json.Marshal(out)
}

// UnmarshalJSON 实现 json.Unmarshaler。
func (list *Nodes) UnmarshalJSON(raw []byte) error {
	var in []json.RawMessage
	if err := json.Unmarshal(raw, &in); err != nil {
		return err
	}
	*list = make(Nodes, len(in))
	for i, v := range in {
		n, err := decode(v)
		if err != nil {
			return err
		}
		(*list)[i] = n
	}
	return nil
}

// encode 在节点的内容前面加上 type。
func encode(n Node) (json.RawMessage, error) {
	body, err := json.Marshal(n)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", n.kind(), err)
	}
	name, err := json.Marshal(n.kind())
	if err != nil {
		return nil, err
	}
	out := append([]byte(`{"type":`), name...)
	if len(body) > len("{}") {
		out = append(out, ',')
	}
	return append(out, body[1:]...), nil
}

func decode(raw json.RawMessage) (Node, error) {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, err
	}
	sample, ok := kinds[head.Type]
	if !ok {
		out := Unknown{Type: head.Type}
		err := json.Unmarshal(raw, &out)
		return out, err
	}
	v := reflect.New(reflect.TypeOf(sample))
	if err := json.Unmarshal(raw, v.Interface()); err != nil {
		return nil, fmt.Errorf("%s: %w", head.Type, err)
	}
	return v.Elem().Interface().(Node), nil
}
