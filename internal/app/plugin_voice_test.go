package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/internal/models"
	"github.com/VOD-Studio/mofubot/internal/mood"
	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/protocol"
)

func TestDynamicEmotionalVoiceAndBreezeIntegration(t *testing.T) {
	r := newChatRoom(t)
	r.site.Hello.Voice = true

	// 1. 建立真实 HTTP 模拟 Breeze Blue 与 OpenAI TTS 端点，完整抓包出站请求体。
	var mu sync.Mutex
	var breezeBodies []map[string]any
	var openaiBodies []map[string]any
	ttsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(req.Body).Decode(&body)
		mu.Lock()
		if strings.HasPrefix(req.URL.Path, "/v1/text-to-speech/") {
			breezeBodies = append(breezeBodies, body)
		} else if req.URL.Path == "/v1/audio/speech" {
			openaiBodies = append(openaiBodies, body)
		}
		mu.Unlock()
		_, _ = w.Write(llm.Silence(time.Second).Data)
	}))
	defer ttsServer.Close()

	breezeProv, err := r.app.Assistant.Models.SaveProvider(t.Context(), models.Provider{
		Kind: "breeze", Name: "Breeze Test", BaseURL: ttsServer.URL + "/v1", APIKey: "test-key", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	breezeModel, err := r.app.Assistant.Models.SaveModel(t.Context(), models.Model{
		ProviderID: breezeProv.ID,
		Name:       "Breeze Multi",
		Model:      "breeze-tts-test",
		Extra:      map[string]any{"voice": "voc_mofu"},
		Speech:     llm.SpeechCapabilities{Languages: []string{"zh", "en", "ja"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.app.Assistant.Models.SetRoute(t.Context(), models.TaskSpeech, []string{breezeModel.ID}); err != nil {
		t.Fatal(err)
	}

	// 保存自定义人设以明确声线与心情起伏。
	vc := 0.8
	savedPersona, err := r.app.Assistant.Personas.Save(t.Context(), persona.Persona{
		Name:        "莫芙测试音色",
		Identity:    "温柔活泼的看板娘",
		Voice:       "清亮元气的少女音",
		StateChance: 0.9,
		VoiceChance: &vc,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.app.Assistant.Settings.SetPersona(t.Context(), r.siteID, savedPersona.ID); err != nil {
		t.Fatal(err)
	}

	lifeBin := buildPlugin(t, "./testdata/lifepulse")
	voiceBin := buildPlugin(t, "./testdata/voicedir")
	install := func(id string, bin []byte, mode, extra string, cfg map[string]any) {
		t.Helper()
		manifest := `{"id":"` + id + `","name":"` + id + `","version":"1.0.0","author":"MofuBot","protocol":1,"command":["./plugin"]` + extra + `}`
		files := map[string][]byte{
			"plugin":      bin,
			"plugin.json": []byte(manifest),
		}
		if mode != "" {
			files["mode"] = []byte(mode)
		}
		archive := pack(t, files)
		if code := r.admin("POST", "plugins", archive, nil); code != 200 {
			t.Fatalf("安装 %s 失败：%d", id, code)
		}
		raw, _ := json.Marshal(plugin.Settings{
			Enabled:  true,
			Config:   cfg,
			Audience: assistant.Audience{Access: assistant.AccessAll},
		})
		if code := r.admin("PUT", "plugins/"+id, raw, nil); code != 200 {
			t.Fatalf("启用 %s 失败：%d", id, code)
		}
		r.eventually(id+" 启动", func() bool {
			v, err := r.app.Plugins.Get(id)
			return err == nil && v.State == plugin.StateRunning
		})
	}
	setEnabled := func(id string, on bool) {
		t.Helper()
		raw, _ := json.Marshal(plugin.Settings{
			Enabled:  on,
			Audience: assistant.Audience{Access: assistant.AccessAll},
		})
		if code := r.admin("PUT", "plugins/"+id, raw, nil); code != 200 {
			t.Fatalf("切换 %s 失败：%d", id, code)
		}
		want := plugin.StateStopped
		if on {
			want = plugin.StateRunning
		}
		r.eventually(id+" 状态="+want, func() bool {
			v, err := r.app.Plugins.Get(id)
			return err == nil && v.State == want
		})
	}

	// 安装两个真实子进程插件：lifepulse（感冒 state/1）与 voicedir（hook/voice + voice.direct）。
	install("rhythm-cold", lifeBin, "cold", `,"requires":["state/1","behavior/1"]`, nil)
	install("voice-stage", voiceBin, "", `,"requires":["voice/1"],"permissions":[{"id":"voice.direct","reason":"Direct expressive voice"}]`, map[string]any{"mode": "normal"})

	// 预先种入低落底色心情，制造“感冒 + 低落心情 + 用户关心 -> 本轮即时开心”场景 B。
	r.app.Assistant.Moods.Apply(t.Context(), r.siteID, *savedPersona, "有点低落没精神", -0.5, -0.3, "chat")

	t.Run("场景B感冒与低落心情遇关心即时情绪融合且零标签泄漏", func(t *testing.T) {
		r.model.script(reply{tools: []toolUse{{
			name: "mofu_say",
			args: `{"text":"[咳嗽]谢谢你关心我，你怎么才回来呀","emotion":"被关心有点暖又开心","tone":"warm"}`,
		}}})
		r.say("小李", "莫芙感冒好点没，多喝热水呀", func(m *protocol.ChatMessage) { m.Mentioned = true })
		out := r.next()
		if out.Voice == "" {
			t.Fatalf("应发出语音回复：%+v", out)
		}
		// 零泄漏核心断言：交付给聊天室的语音转写正文绝对不含 [咳嗽] 或 [吸鼻子]。
		if strings.Contains(out.Text, "[咳嗽]") || strings.Contains(out.Text, "[吸鼻子]") {
			t.Fatalf("可见语音文本泄漏了音频控制标签：%q", out.Text)
		}
		if out.Text != "谢谢你关心我，你怎么才回来呀" {
			t.Fatalf("清洗后的可见语音文本不符：%q", out.Text)
		}

		// 抓包断言真实发往 Breeze Blue 的出站 HTTP JSON。
		mu.Lock()
		if len(breezeBodies) != 1 {
			mu.Unlock()
			t.Fatalf("应收到 1 次 Breeze Blue 合成请求，实际 %d", len(breezeBodies))
		}
		reqBody := breezeBodies[0]
		mu.Unlock()
		if reqBody["text"] != "[吸鼻子]谢谢你关心我，你怎么才回来呀" {
			t.Errorf("发往 Breeze 的文本应剥离不可信[咳嗽]并注入官方[吸鼻子]：%v", reqBody["text"])
		}
		if reqBody["language_code"] != "zh" {
			t.Errorf("应携带同语言 language_code=zh：%v", reqBody["language_code"])
		}
		instr, _ := reqBody["instructions"].(string)
		for _, want := range []string{"清亮元气的少女音", "被关心有点暖又开心", "鼻音", "自然重读「才」"} {
			if !strings.Contains(instr, want) {
				t.Errorf("Breeze instructions 缺少 %q：%q", want, instr)
			}
		}
		vs, _ := reqBody["voice_settings"].(map[string]any)
		if vs["use_speaker_boost"] != true || vs["guidance_scale"] != 1.0 || vs["speed"] != 0.94 {
			t.Errorf("Breeze voice_settings 应开启 speaker_boost 并带 speed=0.94：%v", vs)
		}
	})

	t.Run("关闭高级语音插件仍保留原生心情与生活状态联动再关闭生活插件移除感冒表现", func(t *testing.T) {
		setEnabled("voice-stage", false)
		r.model.script(reply{tools: []toolUse{{
			name: "mofu_say",
			args: `{"text":"我已经好多了，谢谢你","emotion":"有点开心","tone":"bright"}`,
		}}})
		r.say("小李", "现在好点了吗", func(m *protocol.ChatMessage) { m.Mentioned = true })
		_ = r.next()

		mu.Lock()
		afterStageOff := breezeBodies[len(breezeBodies)-1]
		mu.Unlock()
		instr, _ := afterStageOff["instructions"].(string)
		if strings.Contains(instr, "自然重读「才」") {
			t.Errorf("关闭高级语音插件后不应再出现其专属演绎：%q", instr)
		}
		if !strings.Contains(instr, "轻微鼻音") || !strings.Contains(instr, "有点开心") {
			t.Errorf("关闭高级语音插件后仍应保留原生心情与 rhythm 感冒提示：%q", instr)
		}

		// 再停用 rhythm-cold：感冒鼻音立刻消失，保留宿主原生心情联动。
		setEnabled("rhythm-cold", false)
		r.model.script(reply{tools: []toolUse{{
			name: "mofu_say",
			args: `{"text":"今天阳光真好呀","emotion":"轻松愉快","tone":"bright"}`,
		}}})
		r.say("小李", "出去散步吧", func(m *protocol.ChatMessage) { m.Mentioned = true })
		_ = r.next()

		mu.Lock()
		afterLifeOff := breezeBodies[len(breezeBodies)-1]
		mu.Unlock()
		instr2, _ := afterLifeOff["instructions"].(string)
		if strings.Contains(instr2, "鼻音") {
			t.Errorf("关闭生活插件后感冒鼻音应立即消失：%q", instr2)
		}
		if !strings.Contains(instr2, "轻松愉快") {
			t.Errorf("无任何插件时仍应保留宿主原生动态心情语音联动：%q", instr2)
		}
	})

	t.Run("超时与无权限隔离不阻塞发声且OpenAI不收到音频标签", func(t *testing.T) {
		// 1) 超时插件（3s > 300ms）：仍迅速成功回退原生发声。
		install("voice-hang", voiceBin, "hang", `,"requires":["voice/1"],"permissions":[{"id":"voice.direct","reason":"hang"}]`, nil)
		// 2) 未声明 voice.direct 权限的插件：绝不被调用。
		install("voice-noperm", voiceBin, "normal", `,"requires":["voice/1"],"permissions":[]`, nil)

		start := time.Now()
		r.model.script(reply{tools: []toolUse{{
			name: "mofu_say",
			args: `{"text":"你怎么才回来呀","emotion":"开心","tone":"bright"}`,
		}}})
		r.say("小李", "我回来啦", func(m *protocol.ChatMessage) { m.Mentioned = true })
		out := r.next()
		if out.Voice == "" {
			t.Fatal("超时插件不应阻止语音发出")
		}
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Errorf("300ms 超时隔离未生效，耗时 %v", elapsed)
		}
		mu.Lock()
		got := breezeBodies[len(breezeBodies)-1]
		mu.Unlock()
		if instr, _ := got["instructions"].(string); strings.Contains(instr, "自然重读「才」") {
			t.Errorf("未授权 voice.direct 的插件绝不应生效：%q", instr)
		}

		// 切换到 OpenAI TTS：验证绝对不会把音频标签塞进 input，且 instructions 正常下发。
		oaProv, err := r.app.Assistant.Models.SaveProvider(t.Context(), models.Provider{
			Kind: "openai", Name: "OpenAI TTS", BaseURL: ttsServer.URL + "/v1", APIKey: "k", Enabled: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		oaModel, err := r.app.Assistant.Models.SaveModel(t.Context(), models.Model{
			ProviderID: oaProv.ID, Name: "OA Speech", Model: "gpt-4o-mini-tts", Extra: map[string]any{"voice": "alloy"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := r.app.Assistant.Models.SetRoute(t.Context(), models.TaskSpeech, []string{oaModel.ID}); err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		openaiBodies = nil
		mu.Unlock()
		r.model.script(reply{tools: []toolUse{{
			name: "mofu_say",
			args: `{"text":"欢迎回来呀","emotion":"开心","tone":"bright","cue":"chuckle"}`,
		}}})
		r.say("小李", "用语音打个招呼", func(m *protocol.ChatMessage) { m.Mentioned = true })
		_ = r.next()
		mu.Lock()
		if len(openaiBodies) == 0 {
			mu.Unlock()
			t.Fatal("应收到 OpenAI TTS 请求")
		}
		oaBody := openaiBodies[len(openaiBodies)-1]
		mu.Unlock()
		if oaBody["input"] != "欢迎回来呀" {
			t.Errorf("OpenAI TTS 绝不应收到任何音频标签：%v", oaBody["input"])
		}
		if instr, _ := oaBody["instructions"].(string); !strings.Contains(instr, "开心") {
			t.Errorf("OpenAI TTS 应收到动态心情 instructions：%v", oaBody["instructions"])
		}
	})
	_ = mood.Key
}
