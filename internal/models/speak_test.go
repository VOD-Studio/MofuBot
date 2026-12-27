package models

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/llm"
)

func TestSpeakTriesAgainWhenDropped(t *testing.T) {
	var asked atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if asked.Add(1) > 1 {
			_, _ = w.Write(llm.Silence(time.Second).Data)
			return
		}
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	}))
	defer server.Close()
	s := newService(t)
	p, err := s.SaveProvider(t.Context(), Provider{Kind: "breeze", BaseURL: server.URL, APIKey: "k", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	m, err := s.SaveModel(t.Context(), Model{ProviderID: p.ID, Model: "tts", Extra: map[string]any{"voice": "v"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Audition(t.Context(), m.ID, "你好", Timbre{}); err != nil {
		t.Fatalf("连接断开后应再试一次：%v", err)
	}
	if n := asked.Load(); n != 2 {
		t.Errorf("共请求 %d 次", n)
	}
}

func TestSpeakForwardsDirectionAndModelSpeechCaps(t *testing.T) {
	var seen map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = nil
		_ = json.NewDecoder(r.Body).Decode(&seen)
		_, _ = w.Write(llm.Silence(time.Second).Data)
	}))
	defer server.Close()
	s := newService(t)
	p, err := s.SaveProvider(t.Context(), Provider{Kind: "breeze", BaseURL: server.URL, APIKey: "k", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	noTags := false
	m, err := s.SaveModel(t.Context(), Model{
		ProviderID: p.ID,
		Model:      "tts",
		Extra:      map[string]any{"voice": "v"},
		Speech: llm.SpeechCapabilities{
			AudioTags:      &noTags,
			Expressiveness: "vivid",
			Languages:      []string{"zh", "en"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := s.Models(t.Context())
	if err != nil || len(loaded) != 1 || loaded[0].Speech.AudioTags == nil || *loaded[0].Speech.AudioTags || loaded[0].Speech.Expressiveness != "vivid" {
		t.Fatalf("模型语音能力未持久化：%+v %v", loaded, err)
	}
	dir := llm.SpeechDirection{
		Language:     "zh",
		Instructions: "带着一点鼻音但很温暖地说",
		Events:       []llm.SpeechEvent{{Kind: "sniff", Position: "start"}},
	}
	if _, err := s.Audition(t.Context(), m.ID, "你回来啦", Timbre{Direction: &dir}); err != nil {
		t.Fatalf("带 Direction 合成失败：%v", err)
	}
	if seen["text"] != "你回来啦" {
		t.Errorf("模型关闭 AudioTags 后绝不能注入标签：%v", seen["text"])
	}
	if seen["instructions"] != dir.Instructions {
		t.Errorf("未传递 instructions：%v", seen["instructions"])
	}
	vs, _ := seen["voice_settings"].(map[string]any)
	if vs["guidance_scale"] != 1.6 {
		t.Errorf("应沿用模型 vivid 档位：%v", vs)
	}
}
