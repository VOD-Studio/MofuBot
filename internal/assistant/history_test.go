package assistant

import (
	"strings"
	"testing"
	"time"
)

func TestHistoryExchangesOnlyCountVisibleTurns(t *testing.T) {
	old, since, now := time.Unix(10, 0), time.Unix(20, 0), time.Unix(30, 0)
	messages := []StoredMessage{
		{Role: "user", Text: "跟前一位的约定", CreatedAt: old},
		{Role: "assistant", Text: "我记着了", CreatedAt: old},
		{Role: "user", Text: "没等到回复就改口", CreatedAt: now},
		{Role: "user", Text: "请发附件", CreatedAt: now},
		{Role: "assistant", Data: Extra{Files: []Attachment{{Name: "图纸"}}}, CreatedAt: now},
		{Role: "user", Text: "今天画完了", CreatedAt: now},
		{Role: "assistant", Text: "好厉害", CreatedAt: now},
	}
	out, exchanges := history(messages, since, "前一份图纸呢")
	if exchanges.turns != 1 || !strings.Contains(out[1].Text(), "换人设之前") || !strings.Contains(out[1].Text(), "我记着了") {
		t.Fatalf("换人前记录应保留但不冒认，附件和没有回答的消息不能多算：%d %+v", exchanges.turns, out)
	}
	messages[len(messages)-2].Text = strings.Repeat("星", historyRunes)
	if _, e := history(messages, since, "上次说到哪了"); e.turns != 0 {
		t.Fatalf("原话被截断后不应按熟人回应：%d", e.turns)
	}
}

func TestExchangesRestAfterVolunteeringAnOldDetail(t *testing.T) {
	for _, tc := range []struct {
		ask   string
		reply string
		rest  bool
	}{
		{"这次来的是喜鹊", "连那只白鹡鸰都得挪窝了", true},
		{"白鹡鸰呢", "白鹡鸰飞走了", false},
		{"这次来的是喜鹊", "还是老位置吗", false},
		{"Back to the Old Bridge", "I remember the old bridge", false},
		{"地图上传了吗", "出口那张，已经传给同事了", false},
	} {
		e := Exchanges{Current: "车上有只乌鸫"}
		e.Add(12, tc.ask, tc.reply)
		e.Add(10, "出口在南边，先问同事", "收到")
		e.Add(8, strings.Repeat("长文", 500), "看完了")
		e.Add(2, "白鹡鸰停在车上，旁边写着 OLD BRIDGE", "又来一只")
		want := 2
		if tc.rest {
			want = 0
		}
		if e.lookedBack != tc.rest || e.related != want {
			t.Errorf("对方说 %q，回复 %q，主动联想到旧事=%t，下一次候选=%d", tc.ask, tc.reply, e.lookedBack, e.related)
		}
	}
}

func TestExchangesChooseOnlyOneRelevantExchange(t *testing.T) {
	for _, tc := range []struct {
		current string
		want    int
	}{
		{"我把另一把伞也忘在了地铁站。", 3},
		{"南门又下起了雨，地铁站也积水了。", 3},
		{"今天拍了很漂亮的月亮。", 0},
		{"南门见。", 0},
		{"都写着出口。", 0},
		{"去看 ORCHIDS 了", 4},
	} {
		e := Exchanges{Current: tc.current}
		e.Add(11, "到了南门", "好")
		e.Add(9, "出口附近有人", "知道了")
		e.Add(4, "出口有 orchids", "去看看")
		e.Add(3, "昨天把雨伞忘在地铁站。", "先找失物招领")
		if e.related != tc.want {
			t.Errorf("%s：应该提示第 %d 条，实际为 %d", tc.current, tc.want, e.related)
		}
	}
}
