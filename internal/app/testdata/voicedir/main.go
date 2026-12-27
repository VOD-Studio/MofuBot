package main

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func main() {
	mode := strings.TrimSpace(string(mustRead("mode")))
	if mode == "" {
		mode = "normal"
	}
	(&plugin.Plugin{
		Init: func(_ context.Context, _ *plugin.Host, p plugin.InitializeParams) error {
			if m, _ := p.Config["mode"].(string); m != "" {
				mode = m
			}
			return nil
		},
		Voice: func(ctx context.Context, p plugin.VoiceParams) (plugin.VoiceAdvice, error) {
			if mode == "hang" {
				select {
				case <-ctx.Done():
					return plugin.VoiceAdvice{}, ctx.Err()
				case <-time.After(3 * time.Second):
					return plugin.VoiceAdvice{}, nil
				}
			}
			hasCold := false
			for _, st := range p.States {
				if st.Snapshot.Traits != nil {
					for _, tag := range st.Snapshot.Traits.PhysicalTags {
						if tag == "cold" {
							hasCold = true
						}
					}
				}
			}
			speed := 0.94
			adv := plugin.VoiceAdvice{
				Intent: "带着关心与亲近感回应",
				Speed:  &speed,
				Reason: "高级语音演绎插件生效",
			}
			if strings.Contains(p.Text, "才回来") {
				adv.Emphasis = []string{"才"}
			}
			if hasCold {
				adv.VocalState = "略带感冒鼻音但语气柔和"
				adv.Events = []plugin.VoiceEvent{{Kind: plugin.VoiceEventSniff, Position: plugin.VoicePosStart}}
			} else if p.EmpathyMode == "" {
				adv.Events = []plugin.VoiceEvent{{Kind: plugin.VoiceEventChuckle, Position: plugin.VoicePosStart}}
			}
			return adv, nil
		},
	}).Serve()
}

func mustRead(path string) []byte {
	data, _ := os.ReadFile(path)
	return data
}
