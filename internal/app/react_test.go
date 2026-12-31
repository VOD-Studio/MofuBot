package app

import (
	"testing"

	"github.com/VOD-Studio/mofubot/protocol"
)

func TestOverheardMessagesCanGetOnlyAReaction(t *testing.T) {
	r := newChatRoom(t)
	r.site.Hello.Reactions = []string{"👍", "🎉"}
	r.model.reply("没有人点名叫你", `{"action":"silent"}`)
	r.listen()
	r.quiet()
	r.model.reply("没有人点名叫你", `{"action":"react","message":2,"emoji":"🎉","why":"替他高兴"}`)
	r.say("小明", "驾照考过了！", nil)
	m := r.next()
	if m.Reaction == nil || m.Reaction.Emoji != "🎉" || m.Reaction.MessageID == "" || m.Text != "" {
		t.Fatalf("应当只点一个表情：%+v", m)
	}
	// 刚点过就歇一会儿，这时模型再选 react 也不点。
	r.say("小明", "下午去提车", nil)
	r.quiet()
}

func TestInventedReactionsAreDropped(t *testing.T) {
	r := newChatRoom(t)
	r.site.Hello.Reactions = []string{"👍"}
	r.model.reply("没有人点名叫你", `{"action":"react","message":1,"emoji":"🦄"}`)
	r.listen()
	r.quiet()
}

// 嘴上说点了、其实没有点时，由程序替它点上。
func TestSayingItReactedReallyReacts(t *testing.T) {
	r := newChatRoom(t)
	r.site.Hello.Reactions = []string{"👍", "🤔"}
	r.judge(`{"want":"mofu_react","done":false,"arguments":{"message":"1","emoji":"🤔"}}`)
	r.model.script(reply{text: "点啦，给小爱那条消息点了 🤔"}, reply{text: "嘿嘿，这回真点上了"})
	r.say("小明", "给我这条点个最像我的", mention)
	if m := r.next(); m.Text != "嘿嘿，这回真点上了" {
		t.Fatalf("应按真实结果重新写：%+v", m)
	}
	if m := r.next(); m.Reaction == nil || *m.Reaction != (protocol.ChatReaction{MessageID: m.Reaction.MessageID, Emoji: "🤔"}) {
		t.Fatalf("应当真的点上：%+v", m)
	}
}
