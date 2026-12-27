// 示例插件：插件界面能用的每一种组件，以及每个位置和每种观众的写法。
//
// 不随镜像提供，打包方式见 sdk/plugin/README.md。
package main

import (
	"context"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

// app 只留下和 MofuBot 的连接。谁选了什么都在地址里，不能放在这里。
type app struct{ host *plugin.Host }

func main() { build().Serve() }

func build() *plugin.Plugin {
	a := &app{}
	return &plugin.Plugin{
		Init: func(_ context.Context, h *plugin.Host, _ plugin.InitializeParams) error {
			a.host = h
			return nil
		},
		UI: []plugin.UIHandler{
			{ID: "feeds", Open: a.openFeeds, Act: a.actFeeds},
			{ID: "gallery", Open: a.openGallery, Act: a.actGallery},
			{ID: "today", Open: a.openToday, Act: a.actFeeds},
			{ID: "note", Open: a.openNote, Act: a.actNote},
			{ID: "notebook", Open: a.openNotebook, Act: a.actNotebook},
			{ID: "keep", Act: a.keep},
			{ID: "lot", Act: a.lot},
			{ID: "board", Open: a.openBoard, Act: a.actBoard},
			{ID: "pad", Call: a.callPad},
		},
	}
}

// word 按界面的语言挑一种写法。
func word(r plugin.UIRequest, zh, en, ja string) string {
	switch r.Lang {
	case "en":
		return en
	case "ja":
		return ja
	}
	return zh
}
