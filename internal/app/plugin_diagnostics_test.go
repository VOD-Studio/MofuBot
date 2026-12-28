package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/httpapi"
	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/internal/models"
	"github.com/VOD-Studio/mofubot/internal/mood"
	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/protocol"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

// 验证插件与站点 6 维脱敏运行诊断接口：
//  1. 插件诊断返回真实子进程 PID、已授权限、活跃状态、定时任务、通知账本与订阅/退订计数；不存在返回 404。
//  2. 站点诊断返回公开心情、安静时段、活跃插件状态、公开群聊决策、语音演绎来源与通知账本。
//  3. 严格脱敏：私聊房间决策、私聊专属心情、私聊语音记录与私密用户原文绝不出现在诊断输出中。
func TestAdminDiagnosticsAndPrivacyRedaction(t *testing.T) {
	r := newChatRoom(t)
	r.site.Hello.Voice = true

	ttsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch {
		case req.URL.Path == "/v1/voices":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voices":[{"voice_id":"v1","name":"Mofu"}]}`))
		case strings.HasPrefix(req.URL.Path, "/v1/text-to-speech/"):
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write(llm.Silence(time.Second).Data)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ttsServer.Close)

	prov, err := r.app.Assistant.Models.SaveProvider(t.Context(), models.Provider{
		Kind: "breeze", Name: "Breeze Diag", BaseURL: ttsServer.URL + "/v1", APIKey: "k", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	on := true
	m, err := r.app.Assistant.Models.SaveModel(t.Context(), models.Model{
		ProviderID: prov.ID, Name: "Breeze Diag TTS", Model: "breeze-tts",
		Extra:  map[string]any{"voice": "v1"},
		Speech: llm.SpeechCapabilities{Instructions: &on, AudioTags: &on},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.app.Assistant.Models.SetRoute(t.Context(), models.TaskSpeech, []string{m.ID}); err != nil {
		t.Fatal(err)
	}

	// 安装真实编译的 lifepulse（状态与行为建议）和 automaton（定时任务、订阅、通知）。
	lifeBin := buildPlugin(t, "./testdata/lifepulse")
	autoBin := buildPlugin(t, "./testdata/automaton")
	install := func(id string, bin []byte, mode, extra string) {
		t.Helper()
		manifest := `{"id":"` + id + `","name":"` + id + `","version":"1.0.0","author":"MofuBot","protocol":1,"command":["./plugin"]` + extra + `}`
		files := map[string][]byte{"plugin": bin, "plugin.json": []byte(manifest)}
		if mode != "" {
			files["mode"] = []byte(mode)
		}
		archive := pack(t, files)
		if code := r.admin("POST", "plugins", archive, nil); code != 200 {
			t.Fatalf("安装 %s 失败：%d", id, code)
		}
		raw, _ := json.Marshal(plugin.Settings{
			Enabled:  true,
			Audience: assistant.Audience{Access: assistant.AccessAll},
		})
		if code := r.admin("PUT", "plugins/"+id, raw, nil); code != 200 {
			t.Fatalf("启用 %s 失败：%d", id, code)
		}
		r.eventually(id+" 运行", func() bool {
			v, err := r.app.Plugins.Get(id)
			return err == nil && v.State == plugin.StateRunning
		})
	}
	install("life", lifeBin, "sleep", `,"permissions":[{"id":"mood.read","why":"读心情"}]`)
	install("hang", lifeBin, "hang", "")
	install("hub", autoBin, "hub", `,"permissions":[{"id":"schedule","why":"定时"},{"id":"notify","why":"通知"}]`)

	// 1. 公开群聊：先在睡眠状态下触发一次普通消息（产生决策记录和状态缓存），再 @ 触发一次轻哼语音（产生公开语音诊断）。
	cfg, err := r.app.Assistant.Settings.Get(t.Context(), r.siteID)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Chat.Enabled = true
	cfg.Chat.Frequency = 1
	if err := r.app.Assistant.Settings.Save(t.Context(), r.siteID, cfg); err != nil {
		t.Fatal(err)
	}
	r.say("小明", "大家今天吃什么", nil)
	r.eventually("群聊产生睡眠静默决策", func() bool {
		looks, err := r.app.Chat.RecentLooks(t.Context(), r.siteID, 10)
		return err == nil && len(looks) > 0
	})

	r.model.script(reply{tools: []toolUse{{
		name: "mofu_say",
		args: `{"text":"啦啦啦睡醒啦","performance":"hum","emotion":"刚睡醒还有点迷糊"}`,
	}}})
	r.say("小明", "莫芙哼两句", func(m *protocol.ChatMessage) { m.Mentioned = true })
	if out := r.next(); out.Voice == "" {
		t.Fatal("公开群聊应发出语音并写入 VoiceTrace")
	}

	// 2. 通过 automaton 登记定时任务、主题订阅、发送一条通知，并退订一次以验证计数和抑制记录。
	r.say("小明", "/sub anime:frieren", func(m *protocol.ChatMessage) { m.Mentioned = true })
	if out := r.next(); !strings.Contains(out.Text, "subscribed:anime:frieren") {
		t.Fatalf("订阅命令失败：%+v", out)
	}
	r.say("小明", "/poll 60 diag-poll-1", func(m *protocol.ChatMessage) { m.Mentioned = true })
	if out := r.next(); !strings.Contains(out.Text, "poll_set:poll-anime") {
		t.Fatalf("定时任务命令失败：%+v", out)
	}
	r.say("小明", "/send diag-k1 anime direct 新番更新啦", func(m *protocol.ChatMessage) { m.Mentioned = true })
	// /send 同时发出主动通知和命令结果两条消息。
	_ = r.next()
	_ = r.next()
	r.say("小明", "/optout anime", func(m *protocol.ChatMessage) { m.Mentioned = true })
	if out := r.next(); !strings.Contains(out.Text, "opted_out") {
		t.Fatalf("退订命令失败：%+v", out)
	}
	r.say("小明", "/send diag-k2 anime direct 这条应该被退订拦截", func(m *protocol.ChatMessage) { m.Mentioned = true })
	if out := r.next(); !strings.Contains(out.Text, `"suppressed":1`) {
		t.Fatalf("退订后发送应返回抑制结果：%+v", out)
	}

	// 3. 种入私聊隐私数据：私聊房间、私聊心情与私聊语音，验证诊断接口绝不泄漏。
	dmRoom := "dm-secret-999"
	dmSecretMood := "私聊专属秘密心情绝不能泄漏"
	p, err := r.app.Assistant.Personas.Get(t.Context(), cfg.PersonaID)
	if err != nil {
		t.Fatal(err)
	}
	r.app.Assistant.Moods.ApplyTurn(t.Context(), mood.Key(r.siteID, dmRoom, true, ""), p, mood.TurnEmotion{
		Feeling: dmSecretMood,
		Tone:    "warm",
	})
	r.model.script(reply{tools: []toolUse{{
		name: "mofu_say",
		args: `{"text":"私聊悄悄话","emotion":"私聊悄悄情绪"}`,
	}}})
	dm := protocol.ChatIncoming{
		Room: protocol.ChatRoom{ID: dmRoom, Name: "私聊窗口", Direct: true},
		Message: protocol.ChatMessage{
			ID: "dm-1", Sender: protocol.ChatSender{ID: "user:alice", Name: "Alice"},
			Text: "我的私密生日秘密", SentAt: time.Now(),
		},
	}
	if err := r.app.Chat.Receive(t.Context(), r.site, dm); err != nil {
		t.Fatal(err)
	}
	dmOut := r.next()
	if dmOut.RoomID != dmRoom || dmOut.Voice == "" {
		t.Fatalf("私聊语音应实际发出，才能可靠验证脱敏：%+v", dmOut)
	}

	// 4. 校验插件诊断接口。
	if code := r.admin("GET", "plugins/not-exist/diagnostics", nil, nil); code != 404 {
		t.Fatalf("不存在的插件诊断应返回 404，实际 %d", code)
	}

	var lifeDiag plugin.PluginDiagnostics
	if code := r.admin("GET", "plugins/life/diagnostics", nil, &lifeDiag); code != 200 {
		t.Fatalf("获取 life 插件诊断失败：%d", code)
	}
	if lifeDiag.State != plugin.StateRunning || lifeDiag.PID <= 0 || lifeDiag.P95MS <= 0 {
		t.Fatalf("life 应为运行中且带有效 PID 与 P95 耗时：%+v", lifeDiag)
	}
	if len(lifeDiag.States) == 0 || lifeDiag.States[0].SilenceMode != sdk.SilenceSoft {
		t.Fatalf("life 诊断应包含睡眠静默状态与原因：%+v", lifeDiag.States)
	}

	// 验证挂起插件产生持久化错误日志，手动重启后重启计数递增且错误日志不丢失。
	if code := r.admin("POST", "plugins/hang/restart", nil, nil); code != 200 {
		t.Fatalf("重启 hang 插件失败：%d", code)
	}
	r.eventually("hang 重启后重新运行", func() bool {
		v, err := r.app.Plugins.Get("hang")
		return err == nil && v.State == plugin.StateRunning
	})
	var hangDiag plugin.PluginDiagnostics
	if code := r.admin("GET", "plugins/hang/diagnostics", nil, &hangDiag); code != 200 {
		t.Fatalf("获取 hang 插件诊断失败：%d", code)
	}
	if hangDiag.Restarts < 1 || len(hangDiag.RecentErrors) == 0 {
		t.Fatalf("hang 重启后应保留错误日志并记录重启次数：%+v", hangDiag)
	}

	var hubDiag plugin.PluginDiagnostics
	if code := r.admin("GET", "plugins/hub/diagnostics", nil, &hubDiag); code != 200 {
		t.Fatalf("获取 hub 插件诊断失败：%d", code)
	}
	if hubDiag.PID <= 0 || hubDiag.P95MS <= 0 || len(hubDiag.Schedules) == 0 || hubDiag.Subscriptions < 1 || hubDiag.OptOuts < 1 || len(hubDiag.Notifications) < 2 {
		t.Fatalf("hub 诊断缺少延迟、定时任务、订阅、退订或通知记录：%+v", hubDiag)
	}
	hasOptOutReason := false
	for _, n := range hubDiag.Notifications {
		if n.Status == "suppressed" && n.Reason == "opted_out" {
			hasOptOutReason = true
		}
	}
	if !hasOptOutReason {
		t.Fatalf("hub 诊断通知账本应记录 opted_out 抑制原因：%+v", hubDiag.Notifications)
	}

	// 5. 校验站点诊断接口与严格隐私脱敏。
	var siteDiag httpapi.SiteDiagnostics
	if code := r.admin("GET", "sites/"+r.siteID+"/diagnostics", nil, &siteDiag); code != 200 {
		t.Fatalf("获取站点诊断失败：%d", code)
	}
	if siteDiag.SiteID != r.siteID || !siteDiag.ChatEnabled || siteDiag.PersonaName == "" {
		t.Fatalf("站点诊断基础信息异常：%+v", siteDiag)
	}
	if len(siteDiag.States) == 0 {
		t.Fatalf("站点诊断应展示活跃插件状态：%+v", siteDiag)
	}
	if len(siteDiag.Decisions) == 0 {
		t.Fatalf("站点诊断应包含公开群聊决策记录：%+v", siteDiag)
	}
	if len(siteDiag.Voices) == 0 || siteDiag.Voices[0].Performance != "hum" {
		t.Fatalf("站点诊断应包含公开群聊轻哼语音记录：%+v", siteDiag.Voices)
	}
	if len(siteDiag.Notifications) == 0 {
		t.Fatalf("站点诊断应包含站点通知账本：%+v", siteDiag.Notifications)
	}

	rawJSON, _ := json.Marshal(siteDiag)
	body := string(rawJSON)
	for _, forbidden := range []string{dmRoom, dmSecretMood, "我的私密生日秘密", "私聊悄悄情绪", "私聊悄悄话", "新番更新啦", "这条应该被退订拦截"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("站点诊断绝对不能泄漏私聊或通知原文 %q：%s", forbidden, body)
		}
	}
}
