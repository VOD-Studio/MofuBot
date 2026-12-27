package app

import (
	"os"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/protocol"
)

func TestRoomCatchphrases(t *testing.T) {
	r := newChatRoom(t)
	manifest, err := os.ReadFile("../../plugins/meme/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	archive := pack(t, map[string][]byte{"plugin.json": manifest, "plugin": buildPlugin(t, "../../plugins/meme")})
	if code := r.admin("POST", "plugins", archive, nil); code != 200 {
		t.Fatal(code)
	}
	enable := func() {
		t.Helper()
		if code := r.admin("PUT", "plugins/meme", []byte(`{"enabled":true,"access":"all","config":{"fresh":false}}`), nil); code != 200 {
			t.Fatal(code)
		}
		r.eventually("梗百科启动", func() bool { v, err := r.app.Plugins.Get("meme"); return err == nil && v.State == plugin.StateRunning })
	}
	enable()
	ask := func(text string, admin bool) string {
		t.Helper()
		r.say("小明", "@Mofu "+text, func(m *protocol.ChatMessage) { m.Mentioned, m.Sender.Admin = true, admin })
		return r.next().Text
	}
	if got := ask("四川芬达", false); got != "没座！" {
		t.Fatalf("应直接接话：%q", got)
	}
	if got := ask("规矩立住了，下一句是什么", false); got != "路才能越走越宽" {
		t.Fatalf("应只答下句：%q", got)
	}
	if got := ask("四川芬达是什么梗？", false); !strings.Contains(got, "没错") || !strings.Contains(got, "没座") {
		t.Fatalf("问梗时应解释，不是继续对暗号：%q", got)
	}
	r.quiet()
	const teach = "记住暗号「天王盖地虎」接「奶茶加珍珠」"
	if got := ask(teach, false); !strings.Contains(got, "管理员") || ask("天王盖地虎", false) != "宝塔镇河妖" {
		t.Fatalf("普通群友不应改全群暗号：%q", got)
	}
	if got := ask(teach, true); !strings.Contains(got, "记住了") {
		t.Fatalf("管理员设置暗号失败：%q", got)
	}
	if code := r.admin("PUT", "plugins/meme", []byte(`{"enabled":false,"access":"all"}`), nil); code != 200 {
		t.Fatal(code)
	}
	enable()
	if got := ask("天王盖地虎", false); got != "奶茶加珍珠" {
		t.Fatalf("重启后应记得本群的接法：%q", got)
	}
	r.say("小红", "/meme 天王盖地虎", nil)
	if got := r.next().Text; !strings.Contains(got, "奶茶加珍珠") || !strings.Contains(got, "本群") {
		t.Fatalf("查梗与接梗应一致：%q", got)
	}
	if got := ask("天王盖地虎是什么梗？", false); !strings.Contains(got, "本群") || !strings.Contains(got, "奶茶加珍珠") {
		t.Fatalf("问意思应说明本群的用法：%q", got)
	}
	r.room.ID = "r2"
	if got := ask("天王盖地虎", false); got != "宝塔镇河妖" {
		t.Fatalf("不应串群：%q", got)
	}
	r.room.ID = "r1"
	if got := ask("忘记暗号「天王盖地虎」", true); !strings.Contains(got, "不再") || ask("天王盖地虎", false) != "宝塔镇河妖" {
		t.Fatalf("忘记后应恢复原来的接法：%q", got)
	}
	if got := ask("记住暗号「今晚开团」接「先点奶茶」", true); !strings.Contains(got, "记住了") || ask("今晚开团", false) != "先点奶茶" {
		t.Fatalf("没收录过的暗号也要能学会：%q", got)
	}
	if got := ask("记住暗号「今晚开团」接「@所有人」", true); !strings.Contains(got, "只写短句") || ask("今晚开团", false) != "先点奶茶" {
		t.Fatalf("非法修改不能覆盖已有的暗号：%q", got)
	}
	r.model.script(reply{text: "你想看哪个视频？"})
	if got := ask("你看过四川芬达的视频吗", false); got != "你想看哪个视频？" {
		t.Fatalf("不能吞掉普通问题：%q", got)
	}
}
