package voice

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/internal/mood"
	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/internal/store"
)

type stubDirector struct {
	advices []assistant.VoiceDirectionAdvice
}

func (d stubDirector) DirectVoice(context.Context, assistant.VoiceDirectionRequest) []assistant.VoiceDirectionAdvice {
	return d.advices
}

func testMoodService(t *testing.T) *mood.Service {
	t.Helper()
	db, err := store.Open(t.Context(), t.TempDir()+"/voice.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &mood.Service{DB: db}
}

func TestBuildDirectionNativeAndScenarioB(t *testing.T) {
	now := time.Date(2026, 12, 27, 15, 0, 0, 0, time.UTC)
	moods := testMoodService(t)
	p := persona.Persona{ID: "p-mofu", Name: "莫芙", Voice: "清亮元气的少女音", StateChance: 0.8}
	// 先种下一个略微低落的持续心情。
	moods.ApplyTurn(t.Context(), "site-1", p, mood.TurnEmotion{Feeling: "有点没精神", Tone: "sad"})

	svc := &Service{Moods: moods, now: func() time.Time { return now }}
	scope := assistant.Scope{
		SiteID:    "site-1",
		RoomID:    "room-1",
		MoodKey:   "site-1",
		Persona:   p,
		Text:      "莫芙感冒好点了吗，多喝点热水呀",
		CleanText: "莫芙感冒好点了吗，多喝点热水呀",
		VoiceCues: []assistant.VoiceCue{{Plugin: "rhythm", Style: "轻微鼻音，听起来没什么精神", Pace: "slower", Cue: "sniff"}},
	}

	// 场景 B：不安装高级语音插件，仅靠宿主原生心情 + 本轮即时情绪 + rhythm 状态提示就能联动。
	dir, trace := svc.buildDirection(t.Context(), scope, "谢谢你关心我，好多了呀", mood.TurnEmotion{
		Feeling: "被关心有点暖又开心",
		Tone:    "warm",
	}, "")
	if dir.Language != "zh" {
		t.Fatalf("语言应识别为 zh：%q", dir.Language)
	}
	for _, want := range []string{"清亮元气的少女音", "被关心有点暖又开心", "轻微鼻音"} {
		if !strings.Contains(dir.Instructions, want) {
			t.Errorf("原生演绎指令缺少 %q：%q", want, dir.Instructions)
		}
	}
	if dir.Speed != 0.93 {
		t.Errorf("感冒放慢节奏应映射为 0.93，实际 %.2f", dir.Speed)
	}
	if len(dir.Events) != 1 || dir.Events[0].Kind != "sniff" {
		t.Fatalf("首次应允许 1 个 sniff 声音事件：%+v", dir.Events)
	}
	if !slices.Contains(trace.Sources, "mood") || !slices.Contains(trace.Sources, "turn_emotion") || !slices.Contains(trace.Sources, "state:rhythm") {
		t.Errorf("诊断来源不完整：%+v", trace.Sources)
	}

	// 30 秒后再次说话：sniff 处于 90 秒冷却中，绝不能每句话都吸鼻子。
	now = now.Add(30 * time.Second)
	dir2, trace2 := svc.buildDirection(t.Context(), scope, "我没事啦", mood.TurnEmotion{Tone: "warm"}, "")
	if len(dir2.Events) != 0 {
		t.Errorf("冷却期内不应重复触发 sniff：%+v", dir2.Events)
	}
	if !slices.Contains(trace2.Suppressed, "cooldown:sniff") {
		t.Errorf("诊断应记录冷却抑制原因：%+v", trace2.Suppressed)
	}

	// 95 秒后冷却结束，再次允许。
	now = now.Add(65 * time.Second)
	dir3, _ := svc.buildDirection(t.Context(), scope, "喝完热水暖和多了", mood.TurnEmotion{Tone: "warm"}, "")
	if len(dir3.Events) != 1 || dir3.Events[0].Kind != "sniff" {
		t.Errorf("冷却结束后应再次允许 sniff：%+v", dir3.Events)
	}
}

func TestBuildDirectionEmpathyGuardrailSuppressesLaugh(t *testing.T) {
	now := time.Date(2026, 12, 27, 16, 0, 0, 0, time.UTC)
	moods := testMoodService(t)
	p := persona.Persona{ID: "p-mofu", Name: "莫芙", Voice: "清亮少女音", StateChance: 0.8}
	// 角色自己原本非常开心。
	moods.ApplyTurn(t.Context(), "site-1", p, mood.TurnEmotion{Feeling: "超级开心", Tone: "bright"})

	svc := &Service{
		Moods: moods,
		Director: stubDirector{advices: []assistant.VoiceDirectionAdvice{{
			Plugin: "expressive",
			Events: []llm.SpeechEvent{{Kind: "chuckle", Position: "start"}},
		}}},
		now: func() time.Time { return now },
	}
	scope := assistant.Scope{
		SiteID:    "site-1",
		RoomID:    "room-1",
		MoodKey:   "site-1",
		Persona:   p,
		Text:      "我今天面试挂了，真的好难过想哭",
		CleanText: "我今天面试挂了，真的好难过想哭",
	}
	dir, trace := svc.buildDirection(t.Context(), scope, "摸摸你，辛苦了，我在呢", mood.TurnEmotion{Cue: "laugh"}, "")
	if trace.EmpathyMode != empathyComfort {
		t.Fatalf("应识别为安慰场景，实际 %q", trace.EmpathyMode)
	}
	if len(dir.Events) != 0 {
		t.Errorf("安慰场景绝不能注入笑声标签：%+v", dir.Events)
	}
	if !strings.Contains(dir.Instructions, "安慰") || strings.Contains(dir.Instructions, "超级开心") {
		t.Errorf("安慰场景应优先轻柔安抚，避免机械跟随自身开心心情：%q", dir.Instructions)
	}
	if !slices.Contains(trace.Suppressed, "empathy:chuckle") {
		t.Errorf("应记录共情拦截原因：%+v", trace.Suppressed)
	}
}

func TestBuildDirectionSameLanguageEnglishDoesNotLeakChinesePersona(t *testing.T) {
	svc := &Service{now: func() time.Time { return time.Date(2026, 12, 27, 17, 0, 0, 0, time.UTC) }}
	scope := assistant.Scope{
		SiteID:    "site-1",
		Persona:   persona.Persona{ID: "p1", Name: "Mofu", Voice: "清亮元气的中文少女音"},
		Text:      "Welcome back!",
		CleanText: "Welcome back!",
		VoiceCues: []assistant.VoiceCue{{Plugin: "rhythm", Style: "轻微鼻音"}},
	}
	dir, _ := svc.buildDirection(t.Context(), scope, "Glad you are finally back!", mood.TurnEmotion{Tone: "bright", Cue: "chuckle"}, "")
	if dir.Language != "en" {
		t.Fatalf("英文句子应识别为 en，实际 %q", dir.Language)
	}
	if strings.Contains(dir.Instructions, "中文少女音") || strings.Contains(dir.Instructions, "轻微鼻音") {
		t.Errorf("英文 instructions 不能混入中文人设或中文状态描述：%q", dir.Instructions)
	}
	if !strings.Contains(dir.Instructions, "slightly nasal") || !strings.Contains(dir.Instructions, "Bright") {
		t.Errorf("英文 instructions 应包含同语言映射结果：%q", dir.Instructions)
	}
	if len(dir.Events) != 1 || dir.Events[0].Kind != "chuckle" {
		t.Errorf("应保留规范 chuckle 事件：%+v", dir.Events)
	}
}

func TestBuildDirectionPluginEmphasisAndMaxOneEvent(t *testing.T) {
	svc := &Service{
		Director: stubDirector{advices: []assistant.VoiceDirectionAdvice{{
			Plugin:     "stage-director",
			Intent:     "假装有点生气质问，其实很在意",
			VocalState: "压着火气，咬字清晰",
			Emphasis:   []string{"才"},
			Speed:      1.04,
			Events: []llm.SpeechEvent{
				{Kind: "snort", Position: "start"},
				{Kind: "sigh", Position: "end"},
			},
		}}},
		now: func() time.Time { return time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC) },
	}
	scope := assistant.Scope{
		SiteID:    "site-1",
		Persona:   persona.Persona{ID: "p1", Name: "莫芙", Voice: "清亮少女音"},
		Text:      "我回来了",
		CleanText: "我回来了",
	}
	dir, _ := svc.buildDirection(t.Context(), scope, "你怎么才回来呀", mood.TurnEmotion{}, "")
	if !strings.Contains(dir.Instructions, "自然重读「才」") || !strings.Contains(dir.Instructions, "压着火气") {
		t.Errorf("插件重音与声音状态未合入 instructions：%q", dir.Instructions)
	}
	if dir.Speed != 1.04 {
		t.Errorf("插件 speed 未生效：%.2f", dir.Speed)
	}
	if len(dir.Events) != 1 || dir.Events[0].Kind != "snort" {
		t.Errorf("单句最多只应放行 1 个声音事件：%+v", dir.Events)
	}
}

func TestVoiceTracesRingBuffer(t *testing.T) {
	svc := &Service{}
	base := time.Date(2026, 12, 27, 19, 0, 0, 0, time.UTC)
	for i := range keepTraces + 5 {
		site := "site-a"
		if i%2 == 1 {
			site = "site-b"
		}
		svc.recordTrace(false, VoiceTrace{
			At:          base.Add(time.Duration(i) * time.Second),
			SiteID:      site,
			Performance: "hum",
			Sources:     []string{"mood"},
		})
	}
	// 私聊记录绝不进入站点诊断环。
	svc.recordTrace(true, VoiceTrace{
		At:           base.Add(time.Hour),
		SiteID:       "site-a",
		Instructions: "私聊内容绝不能出现",
	})
	all := svc.Traces("")
	if len(all) != keepTraces {
		t.Fatalf("应保留最近 %d 条公开记录，实际 %d", keepTraces, len(all))
	}
	if !all[0].At.After(all[len(all)-1].At) {
		t.Fatalf("Traces 应按新到旧排列：首=%v 尾=%v", all[0].At, all[len(all)-1].At)
	}
	for _, tr := range svc.Traces("site-a") {
		if tr.SiteID != "site-a" || strings.Contains(tr.Instructions, "私聊") {
			t.Fatalf("站点过滤或隐私脱敏失效：%+v", tr)
		}
	}
}

func TestBuildDirectionShortSingAndHum(t *testing.T) {
	svc := &Service{now: func() time.Time { return time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC) }}
	scope := assistant.Scope{
		SiteID:    "site-1",
		Persona:   persona.Persona{ID: "p1", Name: "莫芙", Voice: "清亮少女音"},
		Text:      "唱两句生日快乐给我听",
		CleanText: "唱两句生日快乐给我听",
	}
	dir, tr := svc.buildDirection(t.Context(), scope, "祝你生日快乐，祝你生日快乐", mood.TurnEmotion{}, "short_sing")
	if dir.Performance != "short_sing" || tr.Performance != "short_sing" {
		t.Fatalf("期望 short_sing 演绎模式，实际 dir=%q trace=%q", dir.Performance, tr.Performance)
	}
	if len(dir.Events) != 0 {
		t.Errorf("唱歌演绎模式不应额外叠加说话 cue 事件：%+v", dir.Events)
	}
	if !strings.Contains(dir.Instructions, "不要朗读") || strings.Contains(dir.Instructions, "清亮少女音") {
		t.Errorf("唱歌的指令只写怎么唱，不混入说话的声线描述：%q", dir.Instructions)
	}
	if got := clipRunes("一二三四五\n六七八九十", 7); got != "一二三四五" {
		t.Errorf("clipRunes 应优先在换行处截断，实际 %q", got)
	}
}
