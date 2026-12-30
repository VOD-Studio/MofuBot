package platform

import (
	"reflect"
	"testing"

	"github.com/VOD-Studio/mofubot/protocol"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func TestRichText(t *testing.T) {
	out := outgoing{ChatOutgoing: protocol.ChatOutgoing{Text: "😀**重要** 看 [这条](https://a.example/1) `x=1` <@5> " + plugin.EscapeChat("[点我](https://evil.example) **a** <@5> `b` \\")}, names: map[string]string{"5": "小明"}, rich: true}
	text, list := out.entities()
	if want := "😀重要 看 这条 x=1 @小明 [点我](https://evil.example) **a** <@5> `b` \\"; text != want {
		t.Errorf("文字不符：\n%q\n%q", text, want)
	}
	if want := []tgEntity{{Type: "bold", Offset: 2, Length: 2}, {Type: "text_link", Offset: 7, Length: 2, URL: "https://a.example/1"}, {Type: "code", Offset: 10, Length: 3}, {Type: "text_mention", Offset: 14, Length: 3, User: &tgUser{ID: 5, FirstName: "小明"}}}; !reflect.DeepEqual(list, want) {
		t.Errorf("标记不符：%+v", list)
	}
	if got := (outgoing{ChatOutgoing: protocol.ChatOutgoing{Text: "**重要** [这条](https://a.example/1)"}, rich: true}).plain(); got != "重要 这条（https://a.example/1）" {
		t.Errorf("平台显示不了时应写成文字：%q", got)
	}
	if got, list := (outgoing{ChatOutgoing: protocol.ChatOutgoing{Text: "**原样** <@9>"}}).entities(); got != "**原样** " || len(list) != 0 {
		t.Errorf("没有说明时不解析：%q", got)
	}
}

func TestRichBlockquotes(t *testing.T) {
	src := "**下载**\n> 😀**正式版** [点此](https://a.example)\n> 第二行\n>> 折叠第一行\n>> 折叠第二行"
	out := outgoing{ChatOutgoing: protocol.ChatOutgoing{Text: src}, rich: true}
	text, list := out.entities()
	wantText := "下载\n😀正式版 点此\n第二行\n折叠第一行\n折叠第二行"
	if text != wantText {
		t.Fatalf("引用块文字不符：\n%q\n%q", text, wantText)
	}
	wantEntities := []tgEntity{
		{Type: "bold", Offset: 0, Length: 2},
		{Type: "blockquote", Offset: 3, Length: 12},
		{Type: "bold", Offset: 5, Length: 3},
		{Type: "text_link", Offset: 9, Length: 2, URL: "https://a.example"},
		{Type: "expandable_blockquote", Offset: 16, Length: 11},
	}
	if !reflect.DeepEqual(list, wantEntities) {
		t.Fatalf("引用块标记不符：\n%+v\n%+v", list, wantEntities)
	}
	if plain := out.plain(); plain != "下载\n😀正式版 点此（https://a.example）\n第二行\n折叠第一行\n折叠第二行" {
		t.Fatalf("纯文本降级不符：%q", plain)
	}
	raw := outgoing{ChatOutgoing: protocol.ChatOutgoing{Text: "> 普通引用\n>> 原样"}}
	if got, ents := raw.entities(); got != "> 普通引用\n>> 原样" || len(ents) != 0 {
		t.Fatalf("非富文本不应解析引用：%q %+v", got, ents)
	}
}
