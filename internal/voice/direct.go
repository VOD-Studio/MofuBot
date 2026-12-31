package voice

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/internal/mood"
)

// VoiceTrace 记录单次语音演绎的脱敏来源信息，供管理诊断定位“为何这样发声”，绝不含用户原文。
type VoiceTrace struct {
	At           time.Time `json:"at"`
	SiteID       string    `json:"site_id"`
	PersonaID    string    `json:"persona_id"`
	RoomID       string    `json:"room_id,omitempty"`
	Language     string    `json:"language"`
	EmpathyMode  string    `json:"empathy_mode,omitempty"`
	Performance  string    `json:"performance,omitempty"`
	Sources      []string  `json:"sources,omitempty"`
	Instructions string    `json:"instructions,omitempty"`
	Speed        float64   `json:"speed,omitempty"`
	Events       []string  `json:"events,omitempty"`
	Suppressed   []string  `json:"suppressed,omitempty"`
}

const (
	empathyComfort = "comfort"

	cooldownPhysical = 90 * time.Second
	cooldownMoodCue  = 45 * time.Second
	cooldownSubtle   = 30 * time.Second
)

var (
	// distressCue 识别用户正在倾诉难过、焦虑或坏消息，此时优先照顾共情场景，压制角色自身的欢快笑声。
	distressCue = regexp.MustCompile(`难过|伤心|想哭|好累|委屈|崩溃|抑郁|焦虑|失恋|分手|去世|生病了|发烧了|压力好?大|撑不住|好痛|安慰|(?i:\b(sad|crying|depressed|heartbroken|grieving|overwhelmed|anxious|stressed)\b)|つらい|悲しい|泣きたい|しんどい`)
	// whisperAsk 识别用户明确要求小声或悄悄说。
	whisperAsk = regexp.MustCompile(`小声(一点|点|说)?|悄悄(说|告诉)|轻声(说|一点)|耳语|(?i:\bwhisper\b|softly|quietly)|ささや|小声`)
	// slowAsk 识别用户明确要求说慢一点。
	slowAsk = regexp.MustCompile(`慢一点(说|读)?|慢慢(说|念)|(?i:\bslowly\b)|ゆっくり`)
)

// allowedVoiceEvents 限定允许通过门控进入语音合成的规范声音事件。
var allowedVoiceEvents = map[string]time.Duration{
	"cough":        cooldownPhysical,
	"sneeze":       cooldownPhysical,
	"yawn":         cooldownPhysical,
	"sniff":        cooldownPhysical,
	"clear_throat": cooldownPhysical,
	"laugh":        cooldownMoodCue,
	"chuckle":      cooldownMoodCue,
	"giggle":       cooldownMoodCue,
	"sigh":         cooldownMoodCue,
	"gasp":         cooldownMoodCue,
	"snort":        cooldownMoodCue,
	"whisper":      cooldownSubtle,
	"pause":        cooldownSubtle,
	"inhale":       cooldownSubtle,
	"exhale":       cooldownSubtle,
}

var blockedInComfort = map[string]bool{
	"laugh":   true,
	"chuckle": true,
	"giggle":  true,
	"snort":   true,
}

type cueKey struct {
	siteID    string
	personaID string
	roomID    string
	kind      string
}

type cueLimiter struct {
	mu   sync.Mutex
	last map[cueKey]time.Time
}

func (l *cueLimiter) allow(siteID, personaID, roomID, kind string, now time.Time) (ok bool, reason string) {
	cd, known := allowedVoiceEvents[kind]
	if !known {
		return false, "unknown:" + kind
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last == nil {
		l.last = map[cueKey]time.Time{}
	}
	k := cueKey{siteID: siteID, personaID: personaID, roomID: roomID, kind: kind}
	if prev, exists := l.last[k]; exists && now.Sub(prev) < cd {
		return false, "cooldown:" + kind
	}
	// 顺带清理过期条目，避免长期运行后缓存无限增长。
	if len(l.last) > 512 {
		for oldK, oldT := range l.last {
			if now.Sub(oldT) > cooldownPhysical*2 {
				delete(l.last, oldK)
			}
		}
	}
	l.last[k] = now
	return true, ""
}

func detectEmpathyMode(incoming, turnTone string) string {
	if strings.EqualFold(strings.TrimSpace(turnTone), "comforting") || distressCue.MatchString(incoming) {
		return empathyComfort
	}
	return ""
}

// buildDirection 融合人设基础声线、持续动态心情、本轮即时情绪、状态提示与可选 hook/voice 插件建议，
// 生成供应商无关的 SpeechDirection 与脱敏诊断记录。不装任何插件时照样提供完整的原生动态心情联动。
func (s *Service) buildDirection(ctx context.Context, t assistant.Scope, cleanText string, turn mood.TurnEmotion, performance string) (llm.SpeechDirection, VoiceTrace) {
	now := time.Now()
	if s.now != nil {
		now = s.now()
	}
	lang := llm.DetectSpeechLanguage(cleanText, t.Lang)
	if turn.Feeling == "" && turn.Tone == "" && turn.Cue == "" {
		turn = t.TurnEmotion
	}
	incoming := cmp.Or(t.CleanText, t.Text)
	empathy := detectEmpathyMode(incoming, turn.Tone)

	var mState mood.Mood
	if s.Moods != nil {
		key := cmp.Or(t.MoodKey, t.SiteID)
		mState = s.Moods.Current(ctx, key, t.Persona)
	}

	var sources []string
	addSource := func(src string) {
		if src != "" && !slices.Contains(sources, src) {
			sources = append(sources, src)
		}
	}
	if strings.TrimSpace(t.Persona.Voice) != "" {
		addSource("persona")
	}
	if mState.Text != "" {
		addSource("mood")
	}
	if turn.Feeling != "" || turn.Tone != "" {
		addSource("turn_emotion")
	}
	if empathy != "" {
		addSource("empathy:" + empathy)
	}

	// 汇总活跃状态附带的轻量声音提示（如生活插件报告感冒鼻音/困倦）。
	var vocalStates []string
	var pace string
	var stateCandidates []llm.SpeechEvent
	for _, vc := range t.VoiceCues {
		addSource("state:" + vc.Plugin)
		if vc.Style != "" {
			vocalStates = append(vocalStates, vc.Style)
		}
		if vc.Pace != "" && pace == "" {
			pace = normalizePace(vc.Pace)
		}
		if vc.Cue != "" {
			stateCandidates = append(stateCandidates, llm.SpeechEvent{Kind: strings.ToLower(strings.TrimSpace(vc.Cue)), Position: "start"})
		}
	}

	// 可选调用 hook/voice 高级语音演绎插件（300ms 超时、失败自动回退原生联动）。
	var (
		pluginInstructions []string
		intent             string
		emotionOverride    string
		emphasis           []string
		pauseNote          string
		speed              float64
		pluginEvents       []llm.SpeechEvent
	)
	if s.Director != nil {
		advices := s.Director.DirectVoice(ctx, assistant.VoiceDirectionRequest{
			Scope:       t,
			CleanText:   cleanText,
			Language:    lang,
			Mood:        mState,
			TurnEmotion: turn,
			Performance: cmp.Or(performance, "speech"),
			EmpathyMode: empathy,
		})
		for _, adv := range advices {
			addSource("voice:" + adv.Plugin)
			if adv.Intent != "" && intent == "" {
				intent = adv.Intent
			}
			if adv.Emotion != "" {
				emotionOverride = adv.Emotion
			}
			if adv.VocalState != "" {
				vocalStates = append(vocalStates, adv.VocalState)
			}
			if adv.Pace != "" {
				pace = normalizePace(adv.Pace)
			}
			if adv.Speed > 0 {
				speed = llm.ClampSpeed(adv.Speed)
			}
			emphasis = append(emphasis, adv.Emphasis...)
			if adv.PauseNote != "" && pauseNote == "" {
				pauseNote = adv.PauseNote
			}
			if adv.Instructions != "" {
				pluginInstructions = append(pluginInstructions, adv.Instructions)
			}
			pluginEvents = append(pluginEvents, adv.Events...)
		}
	}

	// 用户明确请求的轻声或放慢语速。
	wantWhisper := whisperAsk.MatchString(incoming)
	if slowAsk.MatchString(incoming) && pace == "" {
		pace = "slow"
	}

	// 计算语速微调：显式插件 speed > 明确 pace > 语气倾向。
	if speed == 0 {
		switch {
		case pace == "slow" || empathy == empathyComfort || turn.Tone == "sleepy" || turn.Tone == "sad":
			speed = 0.93
		case pace == "fast" || turn.Tone == "bright":
			speed = 1.05
		}
	}

	// 组合同语言演绎 instructions（确保与正文语言一致，不跨语言混拼）。
	instructions := composeInstructions(instructionInput{
		Lang:               lang,
		BaseManner:         strings.TrimSpace(t.Persona.Voice),
		Mood:               mState,
		Turn:               turn,
		EmpathyMode:        empathy,
		Performance:        performance,
		Intent:             intent,
		EmotionOverride:    emotionOverride,
		VocalStates:        vocalStates,
		Pace:               pace,
		Emphasis:           emphasis,
		PauseNote:          pauseNote,
		WantWhisper:        wantWhisper,
		PluginInstructions: pluginInstructions,
	})

	// 声音事件门控：最多 1 个事件，严格校验白名单、共情禁止与冷却时间。
	var candidates []llm.SpeechEvent
	candidates = append(candidates, pluginEvents...)
	if cue := strings.ToLower(strings.TrimSpace(turn.Cue)); cue != "" {
		candidates = append(candidates, llm.SpeechEvent{Kind: cue, Position: "start"})
	}
	candidates = append(candidates, stateCandidates...)
	if wantWhisper {
		candidates = append(candidates, llm.SpeechEvent{Kind: "whisper", Position: "start"})
	}

	var admitted []llm.SpeechEvent
	var appliedNames, suppressed []string
	if performance == "" || performance == "speech" {
		for _, cand := range candidates {
			kind := strings.ToLower(strings.TrimSpace(cand.Kind))
			if kind == "" {
				continue
			}
			if empathy == empathyComfort && blockedInComfort[kind] {
				suppressed = append(suppressed, "empathy:"+kind)
				continue
			}
			ok, why := s.cues.allow(t.SiteID, t.Persona.ID, t.RoomID, kind, now)
			if !ok {
				suppressed = append(suppressed, why)
				continue
			}
			cand.Kind = kind
			admitted = append(admitted, cand)
			appliedNames = append(appliedNames, kind)
			break // 每句话最多 1 个声音事件
		}
	}

	dir := llm.SpeechDirection{
		Language:     lang,
		Instructions: llm.TruncateRunes(instructions, 1000),
		Speed:        speed,
		Events:       admitted,
		Performance:  performance,
	}
	trace := VoiceTrace{
		At:           now,
		SiteID:       t.SiteID,
		PersonaID:    t.Persona.ID,
		RoomID:       t.RoomID,
		Language:     lang,
		EmpathyMode:  empathy,
		Performance:  cmp.Or(performance, "speech"),
		Sources:      sources,
		Instructions: dir.Instructions,
		Speed:        dir.Speed,
		Events:       appliedNames,
		Suppressed:   suppressed,
	}
	return dir, trace
}

func normalizePace(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "slow", "slower":
		return "slow"
	case "fast", "faster":
		return "fast"
	default:
		return ""
	}
}

type instructionInput struct {
	Lang               string
	BaseManner         string
	Mood               mood.Mood
	Turn               mood.TurnEmotion
	EmpathyMode        string
	Performance        string
	Intent             string
	EmotionOverride    string
	VocalStates        []string
	Pace               string
	Emphasis           []string
	PauseNote          string
	WantWhisper        bool
	PluginInstructions []string
}

func sameLangText(text, targetLang string) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	return llm.DetectSpeechLanguage(text, targetLang) == llm.NormalizeLang(targetLang)
}

func composeInstructions(in instructionInput) string {
	lang := llm.NormalizeLang(in.Lang)
	if in.Performance == "hum" || in.Performance == "short_sing" {
		return composeSinging(in, lang)
	}
	switch lang {
	case "en":
		return composeEN(in)
	case "ja":
		return composeJA(in)
	default:
		return composeZH(in)
	}
}

// composeSinging 只写怎么唱。人设的声线描述、语速和语气说的都是怎么说话，混进来会把唱歌带回朗读。
func composeSinging(in instructionInput, lang string) string {
	hum := in.Performance == "hum"
	feeling := cmp.Or(in.EmotionOverride, in.Turn.Feeling)
	pick := func(sing, hummed string) string {
		if hum {
			return hummed
		}
		return sing
	}
	var parts []string
	sep := "；"
	switch lang {
	case "en":
		sep = ". "
		parts = append(parts, pick("Sing these lyrics as a song, do not read them aloud: a clear melody that rises and falls, a steady beat, and held notes at the end of each line",
			"Hum this as a tune, do not read it aloud: a soft, relaxed melody that rises and falls"), "A cappella, in your own natural voice")
	case "ja":
		sep = "。"
		parts = append(parts, pick("歌詞を朗読せず、歌として歌う。はっきりしたメロディーの起伏と一定のリズムをつけ、各行の終わりの音を伸ばす",
			"朗読せず、鼻歌としてメロディーを口ずさむ。力を抜いて、ゆるやかに音を上下させる"), "伴奏なしで、自分の自然な声のまま")
	default:
		parts = append(parts, pick("把这几句当成歌唱出来，不要朗读：有清楚的旋律起伏和稳定的节拍，每句最后一个字拖长",
			"把这几句哼成一段小调，不要朗读：放松，旋律轻轻起伏"), "没有伴奏，用自己本来的声音")
	}
	if feeling != "" && sameLangText(feeling, lang) {
		switch lang {
		case "en":
			parts = append(parts, "Mood of the song: "+feeling)
		case "ja":
			parts = append(parts, "歌の気持ち："+feeling)
		default:
			parts = append(parts, "唱的时候心里想着："+feeling)
		}
	}
	return strings.Join(parts, sep)
}

func composeZH(in instructionInput) string {
	var parts []string
	if in.BaseManner != "" && sameLangText(in.BaseManner, "zh") {
		parts = append(parts, in.BaseManner)
	}
	if in.EmpathyMode == empathyComfort {
		parts = append(parts, "对方此刻心情低落，请用轻柔、温暖、耐心安慰的语气说话，不要带嬉笑感")
	} else {
		if in.EmotionOverride != "" {
			parts = append(parts, "本次情绪表现："+in.EmotionOverride)
		} else {
			if in.Mood.Text != "" {
				parts = append(parts, "当前底色心情："+in.Mood.Text)
			}
			if in.Turn.Feeling != "" {
				parts = append(parts, "这句话的即时感受："+in.Turn.Feeling)
			}
		}
		if toneDesc := zhTone(in.Turn.Tone); toneDesc != "" {
			parts = append(parts, toneDesc)
		} else if in.Turn.Feeling == "" && in.EmotionOverride == "" {
			if moodTone := zhMoodProsody(in.Mood); moodTone != "" {
				parts = append(parts, moodTone)
			}
		}
	}
	if in.Intent != "" {
		parts = append(parts, "表达意图："+in.Intent)
	}
	if len(in.VocalStates) > 0 {
		parts = append(parts, "声音状态："+strings.Join(uniqueNonEmpty(in.VocalStates), "，"))
	}
	if in.WantWhisper {
		parts = append(parts, "压低音量，轻声细语地说")
	}
	switch in.Pace {
	case "slow":
		parts = append(parts, "语速略微放慢，尾音自然舒缓")
	case "fast":
		parts = append(parts, "语速稍轻快，显得有精神")
	}
	if len(in.Emphasis) > 0 {
		parts = append(parts, "自然重读「"+strings.Join(uniqueNonEmpty(in.Emphasis), "」「")+"」")
	}
	if in.PauseNote != "" {
		parts = append(parts, in.PauseNote)
	}
	for _, extra := range in.PluginInstructions {
		if sameLangText(extra, "zh") {
			parts = append(parts, extra)
		}
	}
	return strings.Join(parts, "；")
}

func composeEN(in instructionInput) string {
	var parts []string
	if in.BaseManner != "" && sameLangText(in.BaseManner, "en") {
		parts = append(parts, in.BaseManner)
	}
	if in.EmpathyMode == empathyComfort {
		parts = append(parts, "Speak softly, gently, and reassuringly to comfort the listener; avoid playful laughter")
	} else {
		if in.EmotionOverride != "" && sameLangText(in.EmotionOverride, "en") {
			parts = append(parts, "Emotion: "+in.EmotionOverride)
		} else if toneDesc := enTone(in.Turn.Tone); toneDesc != "" {
			parts = append(parts, toneDesc)
		} else if moodTone := enMoodProsody(in.Mood); moodTone != "" {
			parts = append(parts, moodTone)
		}
		if in.Turn.Feeling != "" && sameLangText(in.Turn.Feeling, "en") {
			parts = append(parts, "Immediate feeling: "+in.Turn.Feeling)
		}
	}
	if in.Intent != "" && sameLangText(in.Intent, "en") {
		parts = append(parts, "Intent: "+in.Intent)
	}
	var enVocal []string
	for _, vs := range uniqueNonEmpty(in.VocalStates) {
		if sameLangText(vs, "en") {
			enVocal = append(enVocal, vs)
		} else if mapped := mapVocalCueEN(vs); mapped != "" {
			enVocal = append(enVocal, mapped)
		}
	}
	if len(enVocal) > 0 {
		parts = append(parts, "Vocal state: "+strings.Join(enVocal, ", "))
	}
	if in.WantWhisper {
		parts = append(parts, "Lower the volume and speak in a gentle whisper")
	}
	switch in.Pace {
	case "slow":
		parts = append(parts, "Slightly slower, unhurried pace")
	case "fast":
		parts = append(parts, "Slightly brisk, lively pace")
	}
	if len(in.Emphasis) > 0 {
		parts = append(parts, "Emphasize \""+strings.Join(uniqueNonEmpty(in.Emphasis), "\", \"")+"\"")
	}
	if in.PauseNote != "" && sameLangText(in.PauseNote, "en") {
		parts = append(parts, in.PauseNote)
	}
	for _, extra := range in.PluginInstructions {
		if sameLangText(extra, "en") {
			parts = append(parts, extra)
		}
	}
	return strings.Join(parts, ". ")
}

func composeJA(in instructionInput) string {
	var parts []string
	if in.BaseManner != "" && sameLangText(in.BaseManner, "ja") {
		parts = append(parts, in.BaseManner)
	}
	if in.EmpathyMode == empathyComfort {
		parts = append(parts, "相手を安心させるように、優しく落ち着いたトーンで寄り添って話す")
	} else {
		if in.EmotionOverride != "" && sameLangText(in.EmotionOverride, "ja") {
			parts = append(parts, "感情："+in.EmotionOverride)
		} else if toneDesc := jaTone(in.Turn.Tone); toneDesc != "" {
			parts = append(parts, toneDesc)
		} else if moodTone := jaMoodProsody(in.Mood); moodTone != "" {
			parts = append(parts, moodTone)
		}
	}
	if in.WantWhisper {
		parts = append(parts, "声を落としてささやくように話す")
	}
	switch in.Pace {
	case "slow":
		parts = append(parts, "ややゆっくりめのテンポで話す")
	case "fast":
		parts = append(parts, "少し軽快なテンポで話す")
	}
	if len(in.Emphasis) > 0 {
		parts = append(parts, "「"+strings.Join(uniqueNonEmpty(in.Emphasis), "」「")+"」を自然に強調する")
	}
	for _, extra := range in.PluginInstructions {
		if sameLangText(extra, "ja") {
			parts = append(parts, extra)
		}
	}
	return strings.Join(parts, "。")
}

func zhTone(tone string) string {
	switch strings.ToLower(strings.TrimSpace(tone)) {
	case "bright":
		return "声音明亮轻快，带着藏不住的笑意"
	case "warm":
		return "语气柔和温暖，透着亲近感"
	case "gentle":
		return "声音放轻，柔声细语"
	case "shy":
		return "声音比平时轻一点，略带不好意思的停顿"
	case "teasing":
		return "带一点调皮打趣、略带傲娇的语调"
	case "sleepy":
		return "声音慵懒放松，语速偏慢，尾音略微拉长"
	case "sad":
		return "语速放慢，声音略低，带着一点委屈和低落"
	case "annoyed":
		return "略带一点小脾气和不服气，咬字比平时紧一点"
	case "comforting":
		return "语气温柔平稳，充满安抚感"
	case "surprised":
		return "语调微微上扬，带着自然的惊喜感"
	default:
		return ""
	}
}

func enTone(tone string) string {
	switch strings.ToLower(strings.TrimSpace(tone)) {
	case "bright":
		return "Bright and cheerful with a light smile in the voice"
	case "warm":
		return "Warm, affectionate, and welcoming tone"
	case "gentle":
		return "Soft, gentle, and unhurried delivery"
	case "shy":
		return "Slightly softer voice with a hint of bashful hesitation"
	case "teasing":
		return "Playful and lightly teasing tone"
	case "sleepy":
		return "Drowsy, relaxed voice with slightly drawn-out endings"
	case "sad":
		return "Quiet, subdued, and slightly downcast delivery"
	case "annoyed":
		return "Mildly exasperated with tighter phrasing, without shouting"
	case "comforting":
		return "Calm, gentle, and reassuring delivery"
	case "surprised":
		return "Naturally surprised with a lifted intonation"
	default:
		return ""
	}
}

func jaTone(tone string) string {
	switch strings.ToLower(strings.TrimSpace(tone)) {
	case "bright":
		return "明るく楽しげで、少し笑みを含んだ声で話す"
	case "warm":
		return "温かく親しみやすい口調で話す"
	case "gentle":
		return "柔らかく穏やかな声で話す"
	case "shy":
		return "少し照れたように声を少し控えめにして話す"
	case "teasing":
		return "少し茶目っ気のある軽やかな口調で話す"
	case "sleepy":
		return "眠そうでゆったりした声で、語尾を少し伸ばして話す"
	case "sad":
		return "少し寂しげで落ち着いた低いトーンで話す"
	case "annoyed":
		return "少しむっとしたニュアンスを含めつつ、怒鳴らずに話す"
	case "comforting":
		return "相手を労わるように優しく穏やかに話す"
	case "surprised":
		return "自然な驚きを込めて少し声を高めにして話す"
	default:
		return ""
	}
}

func zhMoodProsody(m mood.Mood) string {
	switch {
	case m.Valence >= 0.4 && m.Arousal >= 0.25:
		return "声音轻快明亮，透着好心情"
	case m.Valence >= 0.35:
		return "语气温和舒展，听起来心情不错"
	case m.Valence <= -0.35 && m.Arousal >= 0.25:
		return "语气略显急促紧绷，带着一点不开心"
	case m.Valence <= -0.35:
		return "声音略微放低放慢，听起来有点没精神"
	case m.Arousal <= -0.35:
		return "声音偏轻偏慢，带着一点慵懒"
	default:
		return ""
	}
}

func enMoodProsody(m mood.Mood) string {
	switch {
	case m.Valence >= 0.4 && m.Arousal >= 0.25:
		return "Upbeat and bright delivery reflecting a good mood"
	case m.Valence >= 0.35:
		return "Relaxed and pleasant tone"
	case m.Valence <= -0.35 && m.Arousal >= 0.25:
		return "Slightly tense and mildly frustrated tone"
	case m.Valence <= -0.35:
		return "Quiet and slightly low-spirited tone"
	case m.Arousal <= -0.35:
		return "Calm, drowsy, unhurried delivery"
	default:
		return ""
	}
}

func jaMoodProsody(m mood.Mood) string {
	switch {
	case m.Valence >= 0.4 && m.Arousal >= 0.25:
		return "機嫌がよく明るく軽やかな声で話す"
	case m.Valence >= 0.35:
		return "穏やかで心地よいトーンで話す"
	case m.Valence <= -0.35 && m.Arousal >= 0.25:
		return "少し張りつめた不機嫌なニュアンスを含める"
	case m.Valence <= -0.35:
		return "少し元気がない落ち着いた声で話す"
	case m.Arousal <= -0.35:
		return "ゆったりと少し眠そうな声で話す"
	default:
		return ""
	}
}

func mapVocalCueEN(s string) string {
	switch {
	case strings.Contains(s, "鼻音") || strings.Contains(s, "感冒"):
		return "slightly nasal and low-energy voice as if having a mild cold"
	case strings.Contains(s, "困") || strings.Contains(s, "睡醒") || strings.Contains(s, "慵懒"):
		return "drowsy, slightly sleepy voice"
	case strings.Contains(s, "疲") || strings.Contains(s, "累"):
		return "slightly tired and low-energy voice"
	default:
		return ""
	}
}

func uniqueNonEmpty(list []string) []string {
	var out []string
	for _, s := range list {
		s = strings.TrimSpace(s)
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
