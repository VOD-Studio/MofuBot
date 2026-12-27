package plugin

import (
	"context"
	"slices"
)

// HasFeature 判断当前 MofuBot 是否支持某项能力，便于插件软协商优雅降级。
func (p InitializeParams) HasFeature(name string) bool { return slices.Contains(p.Features, name) }

// HasPermission 判断插件是否已获授某项权限。
func (p InitializeParams) HasPermission(name string) bool { return slices.Contains(p.Granted, name) }

// 沉默模式。宿主始终按权威层级仲裁，插件不能静音管理员命令、斜杠命令或私聊。
const (
	SilenceNone          = ""
	SilenceOverheardOnly = "overheard_only"
	SilenceSoft          = "soft"
)

// 延迟与回复长度倾向。
const (
	DelaySlower = "slower"
	DelayNormal = "normal"
	DelayFaster = "faster"

	LengthBrief    = "brief"
	LengthNormal   = "normal"
	LengthDetailed = "detailed"
)

// StateParams 是 state/snapshot 的参数。
type StateParams struct {
	Scope    Scope  `json:"scope"`
	NowUnix  int64  `json:"now_unix"`
	Timezone string `json:"timezone,omitempty"`
}

// StateSnapshot 是插件在自身命名空间下维护的通用角色状态快照。
//
// 既可由无定时器的惰性插件（如角色日常）响应 state/snapshot 按需返回并由宿主缓存至 ValidUntil，
// 也可由事件驱动插件通过 host/state.publish 主动推送。宿主不硬编码具体生活业务字段。
type StateSnapshot struct {
	// ScopeKind 为 persona、site、room 或 user，留空默认为 persona。
	ScopeKind string `json:"scope_kind,omitempty"`
	// ValidUntil 是 RFC3339 有效期，宿主在此之前直接复用缓存，减少重复 RPC。
	ValidUntil string `json:"valid_until,omitempty"`
	// Summary 是一句自然语言状态摘要，供上下文参考和管理员诊断，不含原始数值或私聊原文。
	Summary string `json:"summary,omitempty"`
	// Traits 是可选的标准化特征提示，便于跨插件弱耦合协作。
	Traits *StateTraits `json:"traits,omitempty"`
	// Data 是插件自定义的结构化状态，其他获授 state.read 的插件只读可见。
	Data map[string]any `json:"data,omitempty"`
	// Behavior 可选附带当前状态对应的行为建议，静态/按时段变化的状态无需再声明 hook/decide。
	Behavior *BehaviorAdvice `json:"behavior,omitempty"`
	// VoiceCue 可选附带轻量声音状态提示，宿主原生语音联动和高级语音插件可读取。
	VoiceCue *VoiceCueHint `json:"voice_cue,omitempty"`
}

// StateTraits 是跨插件弱耦合协作的可选标准特征提示。
type StateTraits struct {
	Activity     string   `json:"activity,omitempty"`
	PhysicalTags []string `json:"physical_tags,omitempty"`
	// Energy 是可选的精力水平（0 到 1），由生活类插件自行维护。
	Energy *float64 `json:"energy,omitempty"`
	// WakeState 为 awake、sleeping、waking 等。
	WakeState string `json:"wake_state,omitempty"`
}

// VoiceCueHint 是状态对声音表现的轻量自然语言建议。
type VoiceCueHint struct {
	// Style 是简短声音状态说明，例如“轻微鼻音，听起来没什么精神”。
	Style string `json:"style,omitempty"`
	// Pace 为 slower、normal 或 faster。
	Pace string `json:"pace,omitempty"`
	// Tone 为 warm、drowsy、soft、bright 等。
	Tone string `json:"tone,omitempty"`
	// Cue 是可选的标准声音事件倾向，例如 sniff、yawn、cough、chuckle、sigh，受宿主冷却与门控约束。
	Cue string `json:"cue,omitempty"`
}

// DecideParams 是 hook/decide 的参数。
type DecideParams struct {
	Scope        Scope  `json:"scope"`
	Unseen       int    `json:"unseen,omitempty"`
	SilentStreak int    `json:"silent_streak,omitempty"`
	ExplicitTool bool   `json:"explicit_tool,omitempty"`
	NowUnix      int64  `json:"now_unix"`
	Timezone     string `json:"timezone,omitempty"`
}

// BehaviorAdvice 是插件在宿主决定是否发言之前给出的行为建议。
//
// 宿主拥有最终裁决权：安全策略、管理员操作、明确命令与私聊始终优先于插件建议。
type BehaviorAdvice struct {
	// FrequencyFactor 调整普通群聊旁听参与倍率，范围 [0.0, 2.5]，nil 表示不干预（1.0）。
	// 多插件建议采用累乘合并，仅作用于 overheard 场景。
	FrequencyFactor *float64       `json:"frequency_factor,omitempty"`
	Silence         *SilenceAdvice `json:"silence,omitempty"`
	DelayBias       string         `json:"delay_bias,omitempty"`
	LengthHint      string         `json:"length_hint,omitempty"`
	// VoiceBias 调整主动发语音的概率倍率，范围 [0.0, 2.0]，不影响用户明确要求发语音。
	VoiceBias *float64 `json:"voice_bias,omitempty"`
	// ContextNote 在宿主决定发言时附加到本轮提示中。
	ContextNote string `json:"context_note,omitempty"`
	// TTLSeconds 可选建议有效期（秒），供诊断展示。
	TTLSeconds int `json:"ttl_seconds,omitempty"`
	// Reason 是给管理员诊断看的简短原因，不得包含私聊原文。
	Reason string `json:"reason,omitempty"`
}

// SilenceAdvice 建议暂时沉默及其唤醒边界。
type SilenceAdvice struct {
	// Mode 为 overheard_only（仅压制普通旁听）或 soft（允许提及/私聊唤醒并带入刚被叫醒语境）。
	Mode   string   `json:"mode"`
	Until  string   `json:"until,omitempty"`
	WakeOn []string `json:"wake_on,omitempty"`
	Reason string   `json:"reason,omitempty"`
}

// StatePublishParams 是 host/state.publish 的参数。
type StatePublishParams struct {
	Call      string        `json:"call,omitempty"`
	SiteID    string        `json:"site_id,omitempty"`
	PersonaID string        `json:"persona_id,omitempty"`
	RoomID    string        `json:"room_id,omitempty"`
	Clear     bool          `json:"clear,omitempty"`
	Snapshot  StateSnapshot `json:"snapshot"`
}

// StateQueryParams 是 host/state.query 的参数，需要 state.read 权限。
type StateQueryParams struct {
	Call      string `json:"call,omitempty"`
	SiteID    string `json:"site_id,omitempty"`
	PersonaID string `json:"persona_id,omitempty"`
	RoomID    string `json:"room_id,omitempty"`
	// Namespace 留空时返回当前角色下所有插件发布的活跃状态，填插件 ID 时只查该插件。
	Namespace string `json:"namespace,omitempty"`
}

// StateRecord 是一条由插件维护的活跃状态记录。
type StateRecord struct {
	Plugin    string        `json:"plugin"`
	UpdatedAt string        `json:"updated_at"`
	Snapshot  StateSnapshot `json:"snapshot"`
}

// MoodGetParams 是 host/mood.get 的参数，需要 mood.read 权限。
type MoodGetParams struct {
	Call      string `json:"call,omitempty"`
	SiteID    string `json:"site_id,omitempty"`
	RoomID    string `json:"room_id,omitempty"`
	Direct    bool   `json:"direct,omitempty"`
	PersonaID string `json:"persona_id,omitempty"`
}

// MoodSnapshot 是宿主维护的动态心情快照。
type MoodSnapshot struct {
	PersonaID string  `json:"persona_id"`
	Summary   string  `json:"summary"`
	Valence   float64 `json:"valence"`
	Arousal   float64 `json:"arousal"`
	Intensity float64 `json:"intensity"`
	UpdatedAt string  `json:"updated_at,omitempty"`
	Source    string  `json:"source,omitempty"`
}

// MoodNudgeParams 是 host/mood.nudge 的参数，需要 mood.nudge 权限。
// 宿主会对偏移量限幅并按人设起伏与惯性融合，插件不能直接覆盖核心心情。
type MoodNudgeParams struct {
	Call         string  `json:"call,omitempty"`
	SiteID       string  `json:"site_id,omitempty"`
	RoomID       string  `json:"room_id,omitempty"`
	Direct       bool    `json:"direct,omitempty"`
	PersonaID    string  `json:"persona_id,omitempty"`
	DeltaValence float64 `json:"delta_valence,omitempty"`
	DeltaArousal float64 `json:"delta_arousal,omitempty"`
	Summary      string  `json:"summary,omitempty"`
	Reason       string  `json:"reason,omitempty"`
}

func callFrom(ctx context.Context, explicit string) string {
	if explicit != "" {
		return explicit
	}
	v, _ := ctx.Value(callKey{}).(string)
	return v
}

// PublishState 发布插件自己命名空间下的角色状态，归属优先取当前调用的上下文。
func (h *Host) PublishState(ctx context.Context, p StatePublishParams) error {
	p.Call = callFrom(ctx, p.Call)
	return h.conn.Call(ctx, MethodHostStatePublish, p, nil)
}

// QueryStates 只读查询当前角色在各插件中的活跃状态，需要 state.read 权限。
func (h *Host) QueryStates(ctx context.Context, p StateQueryParams) ([]StateRecord, error) {
	p.Call = callFrom(ctx, p.Call)
	var out []StateRecord
	err := h.conn.Call(ctx, MethodHostStateQuery, p, &out)
	return out, err
}

// GetMood 读取宿主维护的动态心情，需要 mood.read 权限。
func (h *Host) GetMood(ctx context.Context, p MoodGetParams) (MoodSnapshot, error) {
	p.Call = callFrom(ctx, p.Call)
	var out MoodSnapshot
	err := h.conn.Call(ctx, MethodHostMoodGet, p, &out)
	return out, err
}

// NudgeMood 向宿主提交有界的心情影响建议，需要 mood.nudge 权限。
func (h *Host) NudgeMood(ctx context.Context, p MoodNudgeParams) error {
	p.Call = callFrom(ctx, p.Call)
	return h.conn.Call(ctx, MethodHostMoodNudge, p, nil)
}
