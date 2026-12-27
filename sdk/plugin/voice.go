package plugin

// 规范的声音事件名，由宿主按目标语音模型与当前语言映射，不在聊天记录或记忆里保留。
const (
	VoiceEventLaugh       = "laugh"
	VoiceEventChuckle     = "chuckle"
	VoiceEventGiggle      = "giggle"
	VoiceEventSigh        = "sigh"
	VoiceEventWhisper     = "whisper"
	VoiceEventPause       = "pause"
	VoiceEventInhale      = "inhale"
	VoiceEventExhale      = "exhale"
	VoiceEventGasp        = "gasp"
	VoiceEventCough       = "cough"
	VoiceEventSniff       = "sniff"
	VoiceEventClearThroat = "clear_throat"
	VoiceEventYawn        = "yawn"
	VoiceEventSneeze      = "sneeze"
	VoiceEventSnort       = "snort"
	VoiceEventSing        = "sing"
	VoiceEventHum         = "hum"
)

// 声音事件在文本中的插入位置。
const (
	VoicePosStart  = "start"
	VoicePosEnd    = "end"
	VoicePosBefore = "before"
)

// VoiceEvent 描述一个供应商无关的声音细节建议。
// 宿主会校验事件名、语言支持、冷却时间与共情约束，仅在支持标签的语音模型请求中生效。
type VoiceEvent struct {
	Kind     string `json:"kind"`
	Position string `json:"position,omitempty"` // "start" | "end" | "before"
	// Anchor 仅在 Position=="before" 时使用：若在正文中精确出现，则把事件插到该短语前。
	Anchor string `json:"anchor,omitempty"`
}

// VoiceParams 是 hook/voice 的输入，全部为只读快照；插件无法获取语音供应商密钥。
type VoiceParams struct {
	Scope Scope `json:"scope"`
	// Text 是宿主清洗后的纯语音正文，绝不含未验证控制标签。
	Text string `json:"text"`
	// Language 是识别出的本次发言语言（ISO 639-1，例如 zh、en、ja）。
	Language    string        `json:"language"`
	BaseManner  string        `json:"base_manner,omitempty"`
	Mood        *MoodSnapshot `json:"mood,omitempty"`
	TurnEmotion string        `json:"turn_emotion,omitempty"`
	TurnTone    string        `json:"turn_tone,omitempty"`
	TurnCue     string        `json:"turn_cue,omitempty"`
	// States 是当前作用域内活跃插件的状态快照，便于语音演绎插件读取感冒/困倦等状态。
	States []StateRecord `json:"states,omitempty"`
	// Performance 是本次发声形态："speech" | "hum" | "short_sing"。
	Performance string `json:"performance,omitempty"`
	// EmpathyMode 在对方难过或严肃时由宿主标出（如 "comfort"），提醒避免不合时宜的笑声。
	EmpathyMode string `json:"empathy_mode,omitempty"`
}

// VoiceAdvice 是 hook/voice 返回的供应商无关演绎建议。
// 宿主会按目标模型能力把建议转换为对应参数，并在插件超时、异常或停用时无缝回退到原生心情联动。
type VoiceAdvice struct {
	Intent     string   `json:"intent,omitempty"`
	Emotion    string   `json:"emotion,omitempty"`
	Intensity  *float64 `json:"intensity,omitempty"` // [0.0, 1.0]
	Pace       string   `json:"pace,omitempty"`      // "slow" | "normal" | "fast"
	Speed      *float64 `json:"speed,omitempty"`     // [0.85, 1.15]
	VocalState string   `json:"vocal_state,omitempty"`
	Emphasis   []string `json:"emphasis,omitempty"`
	PauseNote  string   `json:"pause_note,omitempty"`
	// Instructions 可选：与 Language 相同语言的演绎补充说明，不改变角色基本声线身份。
	Instructions string       `json:"instructions,omitempty"`
	Events       []VoiceEvent `json:"events,omitempty"`
	Reason       string       `json:"reason,omitempty"`
}
