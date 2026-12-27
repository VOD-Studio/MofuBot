package assistant

import (
	"context"
	"strings"
)

// BehaviorRequest 是宿主在决定是否参与聊天之前交给行为扩展的上下文。
type BehaviorRequest struct {
	Scope        Scope
	Unseen       int
	SilentStreak int
	ExplicitTool bool
	Timezone     string
}

// BehaviorDecision 是宿主聚合各扩展后的行为决策建议。宿主始终保留最终裁决权。
type BehaviorDecision struct {
	// FrequencyFactor 是各插件普通群聊参与倍率的累乘结果，钳位到 [0, 2.5]，默认 1。
	FrequencyFactor float64
	Silence         *SilenceDecision
	// DelayBias 为 slower、normal 或 faster。
	DelayBias string
	// LengthHint 为 brief、normal 或 detailed。
	LengthHint string
	// VoiceBias 是主动语音概率倍率，钳位到 [0, 2]，默认 1。
	VoiceBias float64
	// ContextNotes 在宿主决定发言时注入本轮上下文。
	ContextNotes []string
	// VoiceCues 是活跃状态附带的轻量声音提示。
	VoiceCues []VoiceCue
	// Reasons 记录各插件对本次决策的简短原因，供管理员诊断，不含私聊原文。
	Reasons []DecisionReason
}

// SilenceDecision 是聚合后的暂时沉默建议。
type SilenceDecision struct {
	Mode   string   `json:"mode"`
	Until  string   `json:"until,omitempty"`
	WakeOn []string `json:"wake_on,omitempty"`
	Reason string   `json:"reason,omitempty"`
	Source string   `json:"source,omitempty"`
}

// VoiceCue 是角色状态对声音表现的轻量提示。
type VoiceCue struct {
	Plugin string `json:"plugin"`
	Style  string `json:"style,omitempty"`
	Pace   string `json:"pace,omitempty"`
	Tone   string `json:"tone,omitempty"`
	Cue    string `json:"cue,omitempty"`
}

// DecisionReason 记录某插件对本次行为决策的贡献。
type DecisionReason struct {
	Plugin string  `json:"plugin"`
	Reason string  `json:"reason"`
	Factor float64 `json:"factor,omitempty"`
	Silent bool    `json:"silent,omitempty"`
}

// Advisor 由参与发言前行为建议的扩展实现，宿主始终保留最终裁决权。
type Advisor interface {
	Advise(ctx context.Context, req BehaviorRequest) BehaviorDecision
}

// DefaultBehaviorDecision 返回中性默认值（不干预）。
func DefaultBehaviorDecision() BehaviorDecision {
	return BehaviorDecision{FrequencyFactor: 1, DelayBias: "normal", LengthHint: "normal", VoiceBias: 1}
}

// Advise 征询所有实现 Advisor 的扩展并按固定规则合并建议。
func (a *Assistant) Advise(ctx context.Context, req BehaviorRequest) BehaviorDecision {
	out := DefaultBehaviorDecision()
	if a == nil {
		return out
	}
	for _, ext := range a.Extensions {
		d, ok := ext.(Advisor)
		if !ok {
			continue
		}
		got := d.Advise(ctx, req)
		mergeBehavior(&out, got)
	}
	return out
}

func mergeBehavior(dst *BehaviorDecision, add BehaviorDecision) {
	if add.FrequencyFactor >= 0 {
		dst.FrequencyFactor = min(max(dst.FrequencyFactor*add.FrequencyFactor, 0), 2.5)
	}
	if add.VoiceBias >= 0 {
		dst.VoiceBias = min(max(dst.VoiceBias*add.VoiceBias, 0), 2.0)
	}
	if add.Silence != nil && add.Silence.Mode != "" {
		if dst.Silence == nil || (dst.Silence.Mode == "overheard_only" && add.Silence.Mode == "soft") {
			copySilence := *add.Silence
			dst.Silence = &copySilence
		}
	}
	dst.DelayBias = mergeDelay(dst.DelayBias, add.DelayBias)
	dst.LengthHint = mergeLength(dst.LengthHint, add.LengthHint)
	dst.ContextNotes = append(dst.ContextNotes, add.ContextNotes...)
	dst.VoiceCues = append(dst.VoiceCues, add.VoiceCues...)
	dst.Reasons = append(dst.Reasons, add.Reasons...)
}

func mergeDelay(cur, next string) string {
	rank := func(v string) int {
		switch v {
		case "slower":
			return 2
		case "faster":
			return 1
		default:
			return 0
		}
	}
	if rank(next) > rank(cur) {
		return next
	}
	if cur == "" {
		return "normal"
	}
	return cur
}

func mergeLength(cur, next string) string {
	rank := func(v string) int {
		switch v {
		case "brief":
			return 2
		case "detailed":
			return 1
		default:
			return 0
		}
	}
	if rank(next) > rank(cur) {
		return next
	}
	if cur == "" {
		return "normal"
	}
	return cur
}

// CleanText 剥离消息开头的 @提及 前缀，避免各个插件重复手写匹配正则。
func CleanText(text string) string {
	s := strings.TrimSpace(text)
	for {
		switch {
		case strings.HasPrefix(s, "<@"):
			end := strings.IndexByte(s, '>')
			if end < 0 {
				return s
			}
			s = strings.TrimSpace(s[end+1:])
		case strings.HasPrefix(s, "@"):
			_, rest, ok := strings.Cut(s, " ")
			if !ok {
				return s
			}
			s = strings.TrimSpace(rest)
		default:
			return s
		}
	}
}
