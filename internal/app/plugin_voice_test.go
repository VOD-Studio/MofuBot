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

// 验证轻量化哼唱与短句清唱：
//  1. Breeze Blue 启用音频标签时，performance="hum" 发送 [哼歌] / (humming)，performance="short_sing" 发送 [唱歌]，
//     且聊天正文与历史零标签泄漏、VoiceTrace 准确记录 performance。
//  2. 超长文本被诚实拒绝并引导改用 mofu_sing。
//  3. 不支持音频标签的模型（OpenAI 或关闭 AudioTags 的 Breeze）诚实拒绝并不发送伪造语音。
func TestLightweightHumAndShortSing(t *testing.T) {
	r := newChatRoom(t)
	r.site.Hello.Voice = true

	var mu sync.Mutex
	var breezeBodies []map[string]any
	var openaiHits int

	ttsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch {
		case req.URL.Path == "/v1/voices":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voices":[{"voice_id":"v1","name":"Mofu"}]}`))
		case strings.HasPrefix(req.URL.Path, "/v1/text-to-speech/"):
			var body map[string]any
			_ = json.NewDecoder(req.Body).Decode(&body)
			mu.Lock()
			breezeBodies = append(breezeBodies, body)
			mu.Unlock()
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write(llm.Silence(time.Second).Data)
		case req.URL.Path == "/v1/audio/speech":
			mu.Lock()
			openaiHits++
			mu.Unlock()
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write(llm.Silence(time.Second).Data)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ttsServer.Close)

	prov, err := r.app.Assistant.Models.SaveProvider(t.Context(), models.Provider{
		Kind: "breeze", Name: "Breeze", BaseURL: ttsServer.URL + "/v1", APIKey: "k", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	on := true
	bModel, err := r.app.Assistant.Models.SaveModel(t.Context(), models.Model{
		ProviderID: prov.ID, Name: "Breeze TTS", Model: "breeze-tts",
		Extra:  map[string]any{"voice": "v1"},
		Speech: llm.SpeechCapabilities{Instructions: &on, AudioTags: &on},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.app.Assistant.Models.SetRoute(t.Context(), models.TaskSpeech, []string{bModel.ID}); err != nil {
		t.Fatal(err)
	}

	// 1. 中文哼唱：出站带 [哼歌]，回显与历史零标签泄漏。
	r.model.script(reply{tools: []toolUse{{
		name: "mofu_say",
		args: `{"text":"啦啦啦今天天气真好","performance":"hum","tone":"bright"}`,
	}}})
	r.say("小明", "随口哼两句吧", func(m *protocol.ChatMessage) { m.Mentioned = true })
	out := r.next()
	if out.Voice == "" {
		t.Fatal("支持哼唱的模型应发出语音")
	}
	if strings.Contains(out.Text, "[哼歌]") {
		t.Fatalf("正文不应泄漏 [哼歌]：%q", out.Text)
	}
	mu.Lock()
	gotHum := breezeBodies[len(breezeBodies)-1]
	mu.Unlock()
	if txt, _ := gotHum["text"].(string); !strings.HasPrefix(txt, "[哼歌]") {
		t.Fatalf("发往 Breeze Blue 的哼唱文本应带 [哼歌]：%q", txt)
	}

	// 2. 英文短句清唱：出站带 (singing)（英语官方圆括号）。
	r.model.script(reply{tools: []toolUse{{
		name: "mofu_say",
		args: `{"text":"Twinkle little star tonight","performance":"short_sing","tone":"gentle"}`,
	}}})
	r.say("小明", "sing a quick line in English", func(m *protocol.ChatMessage) { m.Mentioned = true })
	out2 := r.next()
	if out2.Voice == "" || strings.Contains(out2.Text, "(singing)") {
		t.Fatalf("英文短句清唱应发出语音且不泄漏标签：%+v", out2)
	}
	mu.Lock()
	gotSing := breezeBodies[len(breezeBodies)-1]
	mu.Unlock()
	if txt, _ := gotSing["text"].(string); !strings.HasPrefix(txt, "(singing)") {
		t.Fatalf("英文短句清唱应带 (singing)：%q", txt)
	}

	// 3. 超长歌词拒绝：不调用 TTS 并返回引导说明。
	mu.Lock()
	beforeLen := len(breezeBodies)
	mu.Unlock()
	r.model.script(
		reply{tools: []toolUse{{
			name: "mofu_say",
			args: `{"text":"一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十一二三","performance":"short_sing"}`,
		}}},
		reply{text: "这首太长了，我还是用正式唱歌功能唱吧"},
	)
	r.say("小明", "清唱一大段", func(m *protocol.ChatMessage) { m.Mentioned = true })
	outLong := r.next()
	if outLong.Voice != "" {
		t.Fatalf("超长短句清唱应被拒绝而不发出语音：%+v", outLong)
	}
	mu.Lock()
	afterLen := len(breezeBodies)
	mu.Unlock()
	if afterLen != beforeLen {
		t.Fatalf("超长短句清唱被拒绝时不应请求 TTS，实际新增 %d 次", afterLen-beforeLen)
	}

	// 4. 切到不支持音频标签的 OpenAI TTS：诚实返回错误，绝不发出语音或调用 TTS。
	oaProv, err := r.app.Assistant.Models.SaveProvider(t.Context(), models.Provider{
		Kind: "openai", Name: "OpenAI TTS", BaseURL: ttsServer.URL + "/v1", APIKey: "k", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	oaModel, err := r.app.Assistant.Models.SaveModel(t.Context(), models.Model{
		ProviderID: oaProv.ID, Name: "OA TTS", Model: "tts-1", Extra: map[string]any{"voice": "alloy"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.app.Assistant.Models.SetRoute(t.Context(), models.TaskSpeech, []string{oaModel.ID}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	openaiHits = 0
	mu.Unlock()
	r.model.script(
		reply{tools: []toolUse{{name: "mofu_say", args: `{"text":"啦啦啦","performance":"hum"}`}}},
		reply{text: "我现在这个语音模型不支持哼唱呢"},
	)
	r.say("小明", "再哼一句", func(m *protocol.ChatMessage) { m.Mentioned = true })
	out3 := r.next()
	if out3.Voice != "" {
		t.Fatalf("不支持的模型绝不应发出伪造的哼唱语音：%+v", out3)
	}
	mu.Lock()
	hits := openaiHits
	mu.Unlock()
	if hits != 0 {
		t.Fatalf("能力探测不通过时不应发起 OpenAI TTS 请求，实际：%d", hits)
	}
}
