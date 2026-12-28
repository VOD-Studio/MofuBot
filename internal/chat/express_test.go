package chat

import (
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/protocol"
)

func TestExpressKeepsRequestedRepeats(t *testing.T) {
	const unchanged = "报名地点在展厅三楼"
	tr := newTranscript([]Message{{ID: "1", Sender: protocol.ChatSender{Self: true}, Text: unchanged}, {ID: "2", Text: "地点原样保留，下一行补上截止时间"}}, time.UTC, time.Time{})
	got := tr.express(unchanged+"\n周四截止", true)
	if len(got) != 2 || got[0].text != unchanged || got[1].text != "周四截止" {
		t.Fatalf("保留未改动的部分：%v", got)
	}
}
