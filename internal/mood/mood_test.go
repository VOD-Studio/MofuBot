package mood

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/internal/store"
)

func TestMood(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	s := &Service{DB: db, Now: clock}
	ctx, site := t.Context(), Key("s1", "g", false, "")
	p := persona.Persona{ID: "a", States: []string{"犯困"}, StateChance: 1}
	if line := s.Line(ctx, site, p); !strings.Contains(line, "犯困") {
		t.Fatalf("拉满时应一直有心情：%q", line)
	}

	// 开放式表达 + 连续维度
	s.Apply(ctx, site, p, "被夸了，有点得意又不好意思", 0.8, 0.4, "chat")
	private := Key("s1", "d", true, "")
	s.Apply(ctx, private, p, "替朋友难过", -0.7, -0.3, "chat")
	widget := WidgetKey("s1", "user:1", "")
	s.Apply(ctx, widget, p, "被小窗口聊得很开心", 0.9, 0.5, "chat")

	if m := s.Current(ctx, site, p); m.Text != "被夸了，有点得意又不好意思" || m.Valence <= 0.5 {
		t.Errorf("私聊和窗口心情不应影响公开站点：%+v", m)
	}

	// 重启后：公开、私聊、窗口均各自持久保留且严格隔离
	again := &Service{DB: db, Now: clock}
	if m := again.Current(ctx, site, p); m.Text != "被夸了，有点得意又不好意思" {
		t.Errorf("重启后应记得公开心情：%+v", m)
	}
	if m := again.Current(ctx, private, p); m.Text != "替朋友难过" {
		t.Errorf("重启后私聊应保留自己的隔离心情：%+v", m)
	}
	if m := again.Current(ctx, widget, p); m.Text != "被小窗口聊得很开心" {
		t.Errorf("重启后窗口应保留自己的隔离心情：%+v", m)
	}

	// 换人设后不应沿用
	other := p
	other.ID = "b"
	if m := s.Current(ctx, site, other); m.Text != "犯困" {
		t.Errorf("换人设后不应沿用：%+v", m)
	}

	// 连续指数衰减：半衰过程中强度逐步下降，足够久后自然回到基础心情
	mid := now.Add(2 * time.Hour)
	now = mid
	mMid := s.Current(ctx, site, p)
	if mMid.Text != "被夸了，有点得意又不好意思" || mMid.Intensity >= 0.7 || mMid.Intensity <= minIntensity {
		t.Errorf("2 小时后应保留衰减中的余韵：%+v", mMid)
	}
	now = now.Add(10 * time.Hour)
	if m := s.Current(ctx, site, p); m.Text != "犯困" {
		t.Errorf("长时间后应自然平复回基础心情：%+v", m)
	}
	if err := s.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}

	// 惯性融合与有界插件 nudge
	now = now.Add(time.Hour)
	mild := persona.Persona{ID: "a", States: []string{"犯困"}, StateChance: 0.4}
	s.Apply(ctx, site, mild, "心情不错", 0.7, 0.3, "chat")
	before := s.Current(ctx, site, mild)
	s.Apply(ctx, site, mild, "有点小插曲", -0.1, 0.0, "chat")
	after := s.Current(ctx, site, mild)
	if after.Valence <= 0 {
		t.Errorf("温和变化不应瞬间反转正情绪，需体现惯性：before=%+v after=%+v", before, after)
	}

	// 插件 nudge 必须被限幅，且不能粗暴抹掉强聊天心情
	s.Apply(ctx, site, mild, "刚办成大事很开心", 0.9, 0.6, "chat")
	s.Nudge(ctx, site, mild, -5.0, -5.0, "感冒难受", "rhythm")
	nudged := s.Current(ctx, site, mild)
	if nudged.Valence < 0.4 {
		t.Errorf("插件极端 nudge 应被限幅：%+v", nudged)
	}
	if nudged.Text != "刚办成大事很开心" {
		t.Errorf("强聊天心情不应被插件摘要粗暴覆盖：%+v", nudged)
	}
	if f := s.ActivityFactor(ctx, site, mild); f <= 1.0 || f > 1.2 {
		t.Errorf("活跃度系数应在 (1.0, 1.2]：%.2f", f)
	}

	// 即时情绪提示不能暴露原始数字
	line := s.LineWithTurn(ctx, site, mild, TurnEmotion{Feeling: "突然被夸有点害羞"})
	if !strings.Contains(line, "突然被夸有点害羞") || strings.Contains(line, "valence") || strings.Contains(line, "0.") {
		t.Errorf("提示应只含自然语言不含数值：%q", line)
	}

	// StateChance 为 0 时永远平静
	p.StateChance = 0
	s.Set(ctx, site, p, "生气")
	if line := s.Line(ctx, site, p); line != "" {
		t.Errorf("起伏为 0 时应一直平静：%q", line)
	}
}
