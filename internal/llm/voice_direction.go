package llm

import (
	"context"
	"strings"
	"unicode"
)

// SpeechCapabilities 描述后台为语音模型配置的能力，不按模型名称硬编码判断。
// 指针为 nil 表示按来源协议的默认行为尝试（400/422 时自动回退）。
type SpeechCapabilities struct {
	// Instructions 表示模型接受自然语言语气/情绪演绎指令。
	Instructions *bool `json:"instructions,omitempty"`
	// AudioTags 表示模型支持在发往供应商的正文中插入声音事件标签。
	AudioTags *bool `json:"audio_tags,omitempty"`
	// TagDialect 指定声音事件标签方言（如 "breeze"），留空时按来源默认处理。
	TagDialect string `json:"tag_dialect,omitempty"`
	// Expressiveness 控制演绎强度档位：""/"steady"（优先稳定音色）| "vivid"（更强表现力）。
	Expressiveness string `json:"expressiveness,omitempty"`
	// Languages 是模型支持的 ISO 639-1 语言列表（来自来源接口或后台配置）。
	Languages []string `json:"languages,omitempty"`
}

// SpeechEvent 描述经过宿主门控校验后的供应商无关声音事件。
type SpeechEvent struct {
	Kind     string
	Position string // "start" | "end" | "before"
	Anchor   string
}

// SpeechDirection 是一次语音合成的供应商无关演绎指令。
// 文本正文本身始终保持干净（cleanText），标签仅由支持它的供应商适配器在出站请求体中编译注入。
type SpeechDirection struct {
	// Language 是本次发言正文的主语言（ISO 639-1，如 zh、en、ja）。
	Language string
	// Instructions 是与 Language 一致的自然语言演绎指令（<= 1000 字）。
	Instructions string
	// Speed 是建议语速倍率，0 表示不调整，非 0 钳位到 [0.85, 1.15]。
	Speed float64
	// Events 是经过冷却与共情门控后的声音事件。
	Events []SpeechEvent
	// Performance 是发声形态：""/"speech" | "hum" | "short_sing"。
	Performance string
	// Caps 是目标语音模型的能力设置（由 models 层合入）。
	Caps SpeechCapabilities
}

// ExpressiveSpeaker 由能消费结构化 SpeechDirection 的语音来源实现。
// 未实现该接口的来源继续通过 Speaker.Speak 使用纯正文与 manner。
type ExpressiveSpeaker interface {
	Speaker
	SpeakDirected(ctx context.Context, model, text string, dir SpeechDirection, extra map[string]any) (*Sound, Usage, error)
}

// PerformanceCapable 由支持轻量化哼唱或短句清唱的语音来源实现，不按模型名称硬编码判断。
type PerformanceCapable interface {
	SupportsPerformance(caps SpeechCapabilities, performance, lang string) bool
}

// AllowInstructions 返回该能力配置是否允许发送演绎指令，defaultOn 是来源的默认能力。
func (c SpeechCapabilities) AllowInstructions(defaultOn bool) bool {
	if c.Instructions != nil {
		return *c.Instructions
	}
	return defaultOn
}

// AllowAudioTags 返回该能力配置是否允许插入声音事件标签，defaultOn 是来源的默认能力。
func (c SpeechCapabilities) AllowAudioTags(defaultOn bool) bool {
	if c.AudioTags != nil {
		return *c.AudioTags
	}
	return defaultOn
}

// ClampSpeed 将语速倍率限制在安全自然区间 [0.85, 1.15]，0 表示未指定。
func ClampSpeed(speed float64) float64 {
	if speed <= 0 {
		return 0
	}
	if speed < 0.85 {
		return 0.85
	}
	if speed > 1.15 {
		return 1.15
	}
	return speed
}

// TruncateRunes 将文本截断到最多 max 个 Unicode 字符。
func TruncateRunes(s string, limit int) string {
	s = strings.TrimSpace(s)
	if limit <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return strings.TrimSpace(string(r[:limit]))
}

// DetectSpeechLanguage 按文字脚本识别本次语音的主要语言（ISO 639-1）。
func DetectSpeechLanguage(text, fallback string) string {
	var han, kana, hangul, latin, cyrillic int
	for _, r := range text {
		switch {
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			kana++
		case unicode.In(r, unicode.Hangul):
			hangul++
		case unicode.In(r, unicode.Han):
			han++
		case unicode.In(r, unicode.Cyrillic):
			cyrillic++
		case unicode.In(r, unicode.Latin):
			latin++
		}
	}
	switch {
	case kana > 0:
		return "ja"
	case hangul > 0:
		return "ko"
	case han > 0:
		return "zh"
	case cyrillic > 0 && cyrillic >= latin:
		return "ru"
	case latin > 0:
		base := NormalizeLang(fallback)
		if base == "fr" || base == "de" || base == "es" || base == "it" || base == "pt" {
			return base
		}
		return "en"
	}
	if base := NormalizeLang(fallback); base != "" {
		return base
	}
	return "zh"
}

// NormalizeLang 将 zh-CN、en_US 等规范为小写 ISO 639-1 主语言代码。
func NormalizeLang(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	if i := strings.IndexAny(s, "-_"); i > 0 {
		s = s[:i]
	}
	return s
}
