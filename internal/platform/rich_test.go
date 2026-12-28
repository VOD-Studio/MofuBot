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
