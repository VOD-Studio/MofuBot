package llm

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestBreeze(t *testing.T) {
	var asked []string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"model_id":"acme-tts","name":"Acme TTS"},{"model_id":"acme-design","name":"设计音色"}]`))
	})
	mux.HandleFunc("GET /v1/voices", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		asked = append(asked, q.Get("voice_type")+" "+q.Get("language_code"))
		_, _ = w.Write([]byte(`{"voices":[{"voice_id":"voc_` + q.Get("voice_type") + `","name":"音色","description":" 清亮 "}],"has_more":false}`))
	})
	mux.HandleFunc("POST /v1/text-to-speech/{voice}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("voice") != "voc_a" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"ok":false,"code":"RESOURCE_NOT_FOUND","detail":"no","error":"Voice not found","meta":null}`))
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		want := map[string]any{"model_id": "acme-tts", "text": "你好", "instructions": "小声一点", "voice_settings": map[string]any{"speed": 1.2}}
		if !reflect.DeepEqual(body, want) || r.URL.Query().Get("output_format") != "mp3" {
			t.Errorf("合成请求不符：%s %s", r.URL, raw)
		}
		_, _ = w.Write([]byte("ID3 mp3"))
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("xi-api-key") != "key" {
			t.Errorf("%s 没有带密钥", r.URL.Path)
		}
		mux.ServeHTTP(w, r)
	}))
	defer server.Close()
	client, err := NewProvider("breeze", ProviderConfig{BaseURL: server.URL + "/v1", APIKey: "key"})
	if err != nil {
		t.Fatal(err)
	}
	p := client.(*breeze)

	models, err := p.List(t.Context())
	if err != nil || !reflect.DeepEqual(models, []ModelInfo{{ID: "acme-tts", Name: "Acme TTS", Use: UseSpeech}, {ID: "acme-design", Name: "设计音色", Use: UseOther}}) {
		t.Fatalf("模型不符：%+v %v", models, err)
	}
	voices, err := p.ListVoices(t.Context(), "acme-tts", map[string]any{"language_code": "ja"})
	if err != nil || len(voices) != 2 || voices[0].ID != "voc_personal" || voices[1].Note != "清亮" || !slices.Equal(asked, []string{"personal ", "default ja"}) {
		t.Fatalf("应先列自己的音色，再列同一语言的公共音色：%+v %v %v", voices, asked, err)
	}
	extra := map[string]any{"voice": "voc_a", "voice_settings": map[string]any{"speed": 1.2}}
	sound, usage, err := p.Speak(t.Context(), "acme-tts", "你好", "小声一点", extra)
	if usage.Chars != 4 || billedChars("Hi，はい") != 7 {
		t.Errorf("计费字符数不符：%+v", usage)
	}
	if err != nil || sound.MIME != "audio/mpeg" || extra["voice"] != "voc_a" {
		t.Fatalf("语音不符：%+v %v", sound, err)
	}
	_, _, err = p.Speak(t.Context(), "acme-tts", "你好", "", map[string]any{"voice": "gone"})
	if e, ok := errors.AsType[*APIError](err); !ok || e.Status != http.StatusNotFound || e.Message != "Voice not found" {
		t.Errorf("应说明音色不存在：%v", err)
	}
	if _, _, err := p.Speak(t.Context(), "acme-tts", "你好", "", nil); err == nil {
		t.Error("没有音色时应直接说明")
	}
	if _, err := p.Generate(t.Context(), Request{}, nil); err == nil {
		t.Error("不能用来对话")
	}
}

// 语气交给认识它的服务，不认识的服务去掉后照常说话。
func TestMannerIsOptional(t *testing.T) {
	strict, bodies := false, []map[string]any{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		if raw, _ := json.Marshal(body); strict && bytes.Contains(raw, []byte("小声一点")) {
			http.Error(w, `{"message":"不认识的参数"}`, http.StatusBadRequest)
			return
		}
		if r.URL.Path == "/audio/speech" || r.URL.Path == "/text-to-speech/a" {
			_, _ = w.Write(Silence(time.Second).Data)
			return
		}
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"audio/L16;rate=24000","data":"AAAAAA=="}}]}}]}`))
	}))
	defer server.Close()
	cfg := ProviderConfig{BaseURL: server.URL}
	for name, p := range map[string]Speaker{"openai": &openAI{cfg}, "gemini": &gemini{cfg}, "breeze": &breeze{cfg}} {
		for _, strict = range []bool{false, true} {
			bodies = nil
			if _, _, err := p.Speak(t.Context(), "m", "你好", "小声一点", map[string]any{"voice": "a"}); err != nil {
				t.Errorf("%s：%v", name, err)
			}
			first, _ := json.Marshal(bodies[0])
			if !bytes.Contains(first, []byte("小声一点")) || (strict && len(bodies) != 2) || (!strict && len(bodies) != 1) {
				t.Errorf("%s 的请求不符：%v", name, bodies)
			}
		}
	}
}

func TestBreezeListLanguagesAndSpeakDirected(t *testing.T) {
	var captured []map[string]any
	rejectDirected := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/models" {
			_, _ = w.Write([]byte(`[
				{"model_id":"tts-multi","name":"Multi","languages":[{"language_id":"zh-CN"},{"language_id":"en"},{"language_id":"ja"}]},
				{"model_id":"tts-flat","name":"Flat","languages":["en","zh"]}
			]`))
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		captured = append(captured, body)
		if rejectDirected {
			if _, ok := body["voice_settings"]; ok {
				http.Error(w, `{"error":"unsupported voice_settings"}`, http.StatusUnprocessableEntity)
				return
			}
		}
		_, _ = w.Write([]byte("ID3 mp3"))
	}))
	defer server.Close()
	p := &breeze{ProviderConfig{BaseURL: server.URL + "/v1", APIKey: "k"}}

	list, err := p.List(t.Context())
	if err != nil || len(list) != 2 || !slices.Equal(list[0].Languages, []string{"zh", "en", "ja"}) || !slices.Equal(list[1].Languages, []string{"en", "zh"}) {
		t.Fatalf("语言解析不符：%+v %v", list, err)
	}

	// 中文：应发送 [吸鼻子]、同语言 instructions、language_code=zh、use_speaker_boost=true、guidance_scale=1.0 与 speed。
	dirZH := SpeechDirection{
		Language:     "zh",
		Instructions: "清亮少女音，带一点轻微鼻音但因被关心而语气温暖开心",
		Speed:        0.94,
		Events:       []SpeechEvent{{Kind: "sniff", Position: "start"}},
		Caps:         SpeechCapabilities{Languages: []string{"zh", "en", "ja"}},
	}
	if _, _, err := p.SpeakDirected(t.Context(), "tts-multi", "你怎么才回来呀", dirZH, map[string]any{"voice": "v1"}); err != nil {
		t.Fatalf("中文合成失败：%v", err)
	}
	gotZH := captured[len(captured)-1]
	if gotZH["text"] != "[吸鼻子]你怎么才回来呀" {
		t.Errorf("中文标签未按官方格式注入：%v", gotZH["text"])
	}
	if gotZH["language_code"] != "zh" || gotZH["instructions"] != dirZH.Instructions {
		t.Errorf("中文指令或语言不符：%v", gotZH)
	}
	vs, _ := gotZH["voice_settings"].(map[string]any)
	if vs["use_speaker_boost"] != true || vs["guidance_scale"] != 1.0 || vs["speed"] != 0.94 {
		t.Errorf("中文 voice_settings 不符：%v", vs)
	}

	// 英文：官方规则用圆括号 (...)，不混用方括号；vivid 模式提升 guidance_scale。
	dirEN := SpeechDirection{
		Language:     "en",
		Instructions: "Warm and lightly amused, steady pace.",
		Events:       []SpeechEvent{{Kind: "chuckle", Position: "start"}},
		Caps:         SpeechCapabilities{Expressiveness: "vivid", Languages: []string{"zh", "en"}},
	}
	if _, _, err := p.SpeakDirected(t.Context(), "tts-multi", "Glad you are back.", dirEN, map[string]any{"voice": "v1"}); err != nil {
		t.Fatalf("英文合成失败：%v", err)
	}
	gotEN := captured[len(captured)-1]
	if gotEN["text"] != "(chuckles) Glad you are back." || gotEN["language_code"] != "en" {
		t.Errorf("英文官方圆括号标签不符：%v", gotEN)
	}
	vsEN, _ := gotEN["voice_settings"].(map[string]any)
	if vsEN["guidance_scale"] != 1.6 {
		t.Errorf("vivid 模式应提升 guidance_scale：%v", vsEN)
	}

	// 唱歌：每一句前都有标签，指令强度提高，不带说话用的语速和 use_speaker_boost。
	sing := SpeechDirection{Language: "zh", Instructions: "唱出来", Speed: 0.93, Performance: "short_sing"}
	if _, _, err := p.SpeakDirected(t.Context(), "tts-multi", "窗边的风轻轻吹\n\n云朵慢慢排成队", sing, map[string]any{"voice": "v1"}); err != nil {
		t.Fatalf("唱歌失败：%v", err)
	}
	gotSing := captured[len(captured)-1]
	if gotSing["text"] != "[唱歌]窗边的风轻轻吹\n[唱歌]云朵慢慢排成队" {
		t.Errorf("每一句都应标上唱歌：%q", gotSing["text"])
	}
	if vs, _ := gotSing["voice_settings"].(map[string]any); len(vs) != 1 || vs["guidance_scale"] != singingGuidance {
		t.Errorf("唱歌的 voice_settings 不符：%v", vs)
	}

	// 后台显式关闭音频标签时，绝不注入任何标签。
	noTags := false
	dirOff := dirZH
	dirOff.Caps.AudioTags = &noTags
	if _, _, err := p.SpeakDirected(t.Context(), "tts-multi", "你好呀", dirOff, map[string]any{"voice": "v1"}); err != nil {
		t.Fatalf("关闭标签合成失败：%v", err)
	}
	if got := captured[len(captured)-1]["text"]; got != "你好呀" {
		t.Errorf("关闭 AudioTags 时绝不应注入标签：%v", got)
	}

	// 422 降级：仅拒收 voice_settings 时应保留音频标签与 instructions，不误删标签。
	captured = nil
	rejectDirected = true
	if _, usage, err := p.SpeakDirected(t.Context(), "tts-multi", "你好", dirZH, map[string]any{"voice": "v1"}); err != nil || len(captured) != 2 || captured[1]["text"] != "[吸鼻子]你好" || usage.Chars != 12 {
		t.Fatalf("422 优雅降级失败：err=%v usage=%+v captured=%v", err, usage, captured)
	}

	// SupportsPerformance 应对 zh-CN 等带地区码的语言做归一化。
	if !p.SupportsPerformance(SpeechCapabilities{Languages: []string{"zh", "en"}}, "short_sing", "zh-CN") {
		t.Errorf("zh-CN 应支持 Breeze short_sing")
	}
	if !p.SupportsPerformance(SpeechCapabilities{Languages: []string{"zh", "en"}}, "hum", "en-US") {
		t.Errorf("en-US 应支持 Breeze hum")
	}
	if p.SupportsPerformance(SpeechCapabilities{TagDialect: "none", Languages: []string{"zh"}}, "short_sing", "zh") {
		t.Errorf("TagDialect=none 时不应声称支持 short_sing")
	}
}

func TestOpenAIAndGeminiNeverReceiveAudioTags(t *testing.T) {
	var seen map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = nil
		_ = json.NewDecoder(r.Body).Decode(&seen)
		if r.URL.Path == "/audio/speech" {
			_, _ = w.Write(Silence(time.Second).Data)
			return
		}
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"audio/L16;rate=24000","data":"AAAAAA=="}}]}}]}`))
	}))
	defer server.Close()
	cfg := ProviderConfig{BaseURL: server.URL}
	dir := SpeechDirection{
		Language:     "zh",
		Instructions: "温柔轻快地回答",
		Speed:        0.95,
		Events:       []SpeechEvent{{Kind: "chuckle", Position: "start"}},
	}

	if _, _, err := (&openAI{cfg}).SpeakDirected(t.Context(), "tts", "欢迎回来", dir, map[string]any{"voice": "alloy"}); err != nil {
		t.Fatal(err)
	}
	if seen["input"] != "欢迎回来" || seen["instructions"] != "温柔轻快地回答" || seen["speed"] != 0.95 {
		t.Errorf("OpenAI 请求应不含音频标签且携带 instructions/speed：%v", seen)
	}

	if _, _, err := (&gemini{cfg}).SpeakDirected(t.Context(), "tts", "欢迎回来", dir, map[string]any{"voice": "Kore"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(seen)
	if bytes.Contains(raw, []byte("[轻笑]")) || bytes.Contains(raw, []byte("(chuckles)")) || !bytes.Contains(raw, []byte("温柔轻快地回答")) {
		t.Errorf("Gemini 请求应不含音频标签且携带 speech_metadata.style：%s", raw)
	}
}

func TestSanitizeSpeechText(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"[咳嗽]今天天气真好(laughs)呀", "今天天气真好 呀"},
		{"[唱歌]la la la (whispers)", "la la la"},
		{"今天（周五）见，价格(100元)第[1]项", "今天（周五）见，价格(100元)第[1]项"},
		{"[打哈欠] [吸鼻子] 辛苦啦", "辛苦啦"},
	}
	for _, tc := range cases {
		if got := SanitizeSpeechText(tc.in); got != tc.want {
			t.Errorf("SanitizeSpeechText(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
