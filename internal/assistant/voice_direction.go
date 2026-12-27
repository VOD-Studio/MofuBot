package assistant

import (
	"context"

	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/internal/mood"
)

// VoiceDirectionRequest 是语音合成前传给语音演绎扩展的只读上下文。
type VoiceDirectionRequest struct {
	Scope       Scope
	CleanText   string
	Language    string
	Mood        mood.Mood
	TurnEmotion mood.TurnEmotion
	Performance string
	EmpathyMode string
}

// VoiceDirectionAdvice 是单个语音演绎扩展返回的供应商无关建议。
type VoiceDirectionAdvice struct {
	Plugin       string
	Intent       string
	Emotion      string
	Intensity    float64
	HasIntensity bool
	Pace         string
	Speed        float64
	VocalState   string
	Emphasis     []string
	PauseNote    string
	Instructions string
	Events       []llm.SpeechEvent
	Reason       string
}

// VoiceDirector 由在语音合成前提供演绎建议的扩展实现。
type VoiceDirector interface {
	DirectVoice(ctx context.Context, req VoiceDirectionRequest) []VoiceDirectionAdvice
}
