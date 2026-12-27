package app

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/examples/plant-shop/shop"
	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/config"
	"github.com/VOD-Studio/mofubot/internal/models"
	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/protocol"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

// 验证 Phase C 全链路（真子进程 + 真实 SQLite + 真实重启恢复）：
//  1. bangumi 形态：插件级 interval 定时任务绝不越权读取 PerUser 或定向 send，
//     按主题 anime:frieren 一次拉取扇出给两个订阅聊天室 r1/r2。
//  2. birthday-keeper 形态：聊天室绑定 once 定时任务在宿主完全关闭重启后准确恢复（含 misfire=run_once），
//     以 in_character 口吻发出祝福，重复幂等键绝不二次发送。
//  3. 完整抑制路径：用户退订（opted_out）、安静时段（quiet_hours）、屏蔽词（blocked）、每日配额（quota）与卸载清理。
//  4. events/1：异步派发 message.received / character.woken / reply.sent，且插件间互相回发事件被因果链拦截不死循环。
//  5. services/1：授权跨插件调用成功，A -> B -> A 环路被拒绝，停用目标插件后优雅返回 ErrServiceUnavailable。
func TestPluginAutomationEndToEnd(t *testing.T) {
	binary := buildPlugin(t, "./testdata/automaton")
	dataDir := t.TempDir()
	secretKey := []byte("0123456789abcdef0123456789abcdef")

	// 脚本模型：为 @ 提及与 in_character 主动祝福返回明确回答（支持 OpenAI 流式与非流式响应）。
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Stream   bool `json:"stream"`
			Messages []struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		all := ""
		for _, m := range body.Messages {
			if s, ok := m.Content.(string); ok {
				all += s + "\n"
			}
		}
		reply := "嗯嗯，刚被你叫醒啦～"
		if strings.Contains(all, "祝小明生日快乐") {
			reply = "小明生日快乐呀！今天要吃大蛋糕哦～"
		}
		if body.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			chunk, _ := json.Marshal(map[string]any{
				"choices": []map[string]any{{"delta": map[string]string{"role": "assistant", "content": reply}, "finish_reason": "stop"}},
			})
			_, _ = w.Write([]byte("data: " + string(chunk) + "\n\ndata: [DONE]\n\n"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": reply}, "finish_reason": "stop"}},
		})
	}))
	t.Cleanup(llmSrv.Close)

	var mu sync.Mutex
	var sent []protocol.ChatOutgoing
	var nowMu sync.Mutex
	curNow := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	getNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return curNow
	}
	setNow := func(ts time.Time) {
		nowMu.Lock()
		curNow = ts
		nowMu.Unlock()
	}

	var siteID, siteKey string
	_, privKey, _ := ed25519.GenerateKey(nil)

	openApp := func() (*App, *httptest.Server, func()) {
		t.Helper()
		cfg := &config.Config{
			DataDir:    dataDir,
			SecretKey:  secretKey,
			AdminToken: "admin-tok",
		}
		a, err := New(t.Context(), cfg)
		if err != nil {
			t.Fatalf("New app 失败：%v", err)
		}
		a.Chat.Scale = 0.001
		a.Chat.Roll = func() float64 { return 0 }
		a.Plugins.SetNow(getNow)
		a.Plugins.MinScheduleInterval = 5 * time.Second
		srv := httptest.NewServer(a.Handler)
		if siteID == "" {
			created, key, err := a.Sites.Create(t.Context(), "shop")
			if err != nil {
				t.Fatalf("创建站点失败：%v", err)
			}
			siteID, siteKey = created.ID, key
			sc := settings.Default()
			sc.Chat.Typing = false
			if err := a.Assistant.Settings.Save(t.Context(), siteID, sc); err != nil {
				t.Fatalf("保存站点设置失败：%v", err)
			}
		}
		s := shop.New("https://shop.example")
		s.OnChat = func(_ context.Context, out protocol.ChatOutgoing) error {
			if !out.Typing && out.Text != "" {
				mu.Lock()
				sent = append(sent, out)
				mu.Unlock()
			}
			return nil
		}
		client, err := s.Connect(srv.URL, siteKey, privKey)
		if err != nil {
			t.Fatalf("连接示例站点失败：%v", err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { client.Run(ctx); close(done) }()
		waitUntil(t, "站点上线", func() bool { return a.Broker.Online(siteID) })
		stop := func() {
			cancel()
			<-done
			srv.Close()
		}
		return a, srv, stop
	}

	adminCall := func(srv *httptest.Server, method, path string, body []byte) int {
		t.Helper()
		req, _ := http.NewRequestWithContext(t.Context(), method, srv.URL+"/v1/admin/"+path, strings.NewReader(string(body)))
		req.Header.Set("Authorization", "Bearer admin-tok")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s 失败：%v", method, path, err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}

	clearSent := func() {
		mu.Lock()
		sent = nil
		mu.Unlock()
	}
	popSent := func() []protocol.ChatOutgoing {
		mu.Lock()
		defer mu.Unlock()
		out := append([]protocol.ChatOutgoing{}, sent...)
		sent = nil
		return out
	}

	a1, srv1, stop1 := openApp()
	// 配置脚本模型。
	prov, err := a1.Assistant.Models.SaveProvider(t.Context(), models.Provider{
		Kind: "openai", Name: "mock", BaseURL: llmSrv.URL, APIKey: "sk-test", Enabled: true,
	})
	if err != nil {
		t.Fatalf("添加来源失败：%v", err)
	}
	added, err := a1.Assistant.Models.SaveModel(t.Context(), models.Model{
		ProviderID: prov.ID, Name: "mock", Model: "m",
	})
	if err != nil {
		t.Fatalf("添加模型失败：%v", err)
	}
	if err := a1.Assistant.Models.SetRoute(t.Context(), models.TaskChat, []string{added.ID}); err != nil {
		t.Fatalf("设置 chat 路由失败：%v", err)
	}
	if err := a1.Assistant.Models.SetRoute(t.Context(), models.TaskLight, []string{added.ID}); err != nil {
		t.Fatalf("设置 light 路由失败：%v", err)
	}

	installPlugin := func(a *App, srv *httptest.Server, id, role string, perms []sdk.Permission, requires []string) {
		t.Helper()
		manifest, _ := json.Marshal(sdk.Manifest{
			ID: id, Name: id, Version: "1.0.0", Author: "MofuBot", Protocol: 1,
			Command:     []string{"./plugin"},
			Requires:    requires,
			Permissions: perms,
		})
		archive := pack(t, map[string][]byte{
			"plugin":      binary,
			"role":        []byte(role),
			"plugin.json": manifest,
		})
		req, _ := http.NewRequestWithContext(t.Context(), "POST", srv.URL+"/v1/admin/plugins", strings.NewReader(string(archive)))
		req.Header.Set("Authorization", "Bearer admin-tok")
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("安装 %s 失败：%v %v", id, err, resp)
		}
		_ = resp.Body.Close()
		raw, _ := json.Marshal(plugin.Settings{
			Enabled:  true,
			Audience: assistant.Audience{Access: assistant.AccessAll},
		})
		if code := adminCall(srv, "PUT", "plugins/"+id, raw); code != 200 {
			t.Fatalf("启用 %s 失败：%d", id, code)
		}
		waitUntil(t, id+" 运行", func() bool {
			v, err := a.Plugins.Get(id)
			return err == nil && v.State == plugin.StateRunning
		})
	}

	installPlugin(a1, srv1, "hub", "hub", []sdk.Permission{
		{ID: sdk.PermissionStorage},
		{ID: sdk.PermissionEventsLifecycle},
		{ID: sdk.PermissionEventsChat},
		{ID: sdk.PermissionSchedule},
		{ID: sdk.PermissionNotify},
		{ID: sdk.PermissionServiceCall + ":peer"},
	}, []string{sdk.FeatureEvents, sdk.FeatureSchedule, sdk.FeatureNotify, sdk.FeatureServices, sdk.FeatureState})

	installPlugin(a1, srv1, "peer", "peer", []sdk.Permission{
		{ID: sdk.PermissionEventsLifecycle},
		{ID: sdk.PermissionServiceCall},
	}, []string{sdk.FeatureEvents, sdk.FeatureServices})

	sendRoomMsg := func(a *App, roomID, msgID, sender, text string, mentioned bool) {
		t.Helper()
		s, _ := a.Sites.Get(t.Context(), siteID)
		err := a.Chat.Receive(t.Context(), s, protocol.ChatIncoming{
			Room: protocol.ChatRoom{ID: roomID, Name: roomID},
			Message: protocol.ChatMessage{
				ID: msgID, Text: text, Mentioned: mentioned, SentAt: getNow(),
				Sender: protocol.ChatSender{ID: sender, Name: sender},
			},
		})
		if err != nil {
			t.Fatalf("Receive(%s, %s) 失败：%v", roomID, text, err)
		}
	}

	// 1. 主题订阅扇出（r1 & r2 订阅 anime:frieren）+ 插件级定时任务隔离校验。
	sendRoomMsg(a1, "r1", "m1", "u1", "/sub anime:frieren", true)
	sendRoomMsg(a1, "r2", "m2", "u2", "/sub anime:frieren", true)
	sendRoomMsg(a1, "r1", "m3", "u1", "/poll 5 ep-12", true)
	waitUntil(t, "命令回复到达", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(sent) >= 3
	})
	clearSent()

	setNow(getNow().Add(6 * time.Second))
	if err := a1.Plugins.TickSchedules(t.Context()); err != nil {
		t.Fatalf("TickSchedules 失败：%v", err)
	}
	waitUntil(t, "主题扇出到达 r1 和 r2", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(sent) >= 2
	})
	var iso struct {
		UserDenied bool `json:"user_denied"`
		SendDenied bool `json:"send_denied"`
	}
	rawIso, err := os.ReadFile(filepath.Join(dataDir, "plugin-data", "hub", "isolation.json"))
	if err != nil {
		t.Fatalf("未生成 isolation.json：%v", err)
	}
	_ = json.Unmarshal(rawIso, &iso)
	if !iso.UserDenied || !iso.SendDenied {
		t.Fatalf("插件级定时任务未正确隔离个人数据或定向通知：%+v", iso)
	}
	fanout := popSent()
	if len(fanout) != 2 {
		t.Fatalf("主题扇出应向 r1 和 r2 各发 1 条，实际：%d %+v", len(fanout), fanout)
	}
	roomsHit := []string{fanout[0].RoomID, fanout[1].RoomID}
	slices.Sort(roomsHit)
	if !slices.Equal(roomsHit, []string{"r1", "r2"}) {
		t.Fatalf("扇出目标错误：%+v", roomsHit)
	}

	// 2. 跨插件服务调用 + A->B->A 环路拦截 + 停用目标插件优雅降级。
	clearSent()
	sendRoomMsg(a1, "r1", "m4", "u1", "/svc peer echo hello", true)
	sendRoomMsg(a1, "r1", "m5", "u1", "/svc peer bounce loop", true)
	waitUntil(t, "服务调用结果", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(sent) >= 2
	})
	svcOuts := popSent()
	if !strings.Contains(svcOuts[0].Text, `"from":"peer"`) || !strings.Contains(svcOuts[0].Text, `"arg":"hello"`) {
		t.Fatalf("跨插件服务调用未返回预期结果：%s", svcOuts[0].Text)
	}
	if !strings.Contains(svcOuts[1].Text, "循环") {
		t.Fatalf("服务环路未被拦截：%s", svcOuts[1].Text)
	}

	// 3. 异步事件（character.woken / message.received / reply.sent）与插件间因果链防循环。
	sendRoomMsg(a1, "r1", "m6", "u1", "/sleep on", true)
	waitUntil(t, "开启睡眠", func() bool { mu.Lock(); defer mu.Unlock(); return len(sent) >= 1 })
	clearSent()
	// 提及唤醒正在睡觉的角色 -> 触发 character.woken + reply.sent。
	sendRoomMsg(a1, "r1", "m7", "u1", "莫芙醒醒啦", true)
	waitUntil(t, "唤醒回复", func() bool { mu.Lock(); defer mu.Unlock(); return len(sent) >= 1 })
	a1.Plugins.FlushEvents(t.Context())

	// 触发 hub -> peer -> hub 互发事件，验证因果链阻止无限回声。
	clearSent()
	sendRoomMsg(a1, "r1", "m8", "u1", "/emit ping", true)
	waitUntil(t, "emit 完成", func() bool { mu.Lock(); defer mu.Unlock(); return len(sent) >= 1 })
	a1.Plugins.FlushEvents(t.Context())
	a1.Plugins.FlushEvents(t.Context())

	rawEv, err := os.ReadFile(filepath.Join(dataDir, "plugin-data", "hub", "hub_events.json"))
	if err != nil {
		t.Fatalf("未记录 hub 事件：%v", err)
	}
	var hubEvents []string
	_ = json.Unmarshal(rawEv, &hubEvents)
	for _, want := range []string{sdk.EventMessageReceived, sdk.EventCharacterWoken, sdk.EventReplySent} {
		if !slices.Contains(hubEvents, want) {
			t.Fatalf("hub 缺少事件 %s，实际收到：%+v", want, hubEvents)
		}
	}
	if slices.Contains(hubEvents, "plugin.peer.pong") {
		t.Fatalf("因果链应阻断 peer 回发的循环事件，但 hub 仍收到：%+v", hubEvents)
	}
	rawPeerEv, err := os.ReadFile(filepath.Join(dataDir, "plugin-data", "peer", "peer_events.json"))
	if err != nil {
		t.Fatalf("peer 未收到 hub 发出的跨插件事件：%v", err)
	}
	var peerEvents []string
	_ = json.Unmarshal(rawPeerEv, &peerEvents)
	if len(peerEvents) != 1 || peerEvents[0] != "plugin.hub.ping" {
		t.Fatalf("peer 应且仅应收到 1 次 plugin.hub.ping（不能循环），实际：%+v", peerEvents)
	}

	// 停用 peer，验证 service/call 优雅降级为 ErrServiceUnavailable（不崩溃）。
	rawOff, _ := json.Marshal(plugin.Settings{Enabled: false, Audience: assistant.Audience{Access: assistant.AccessAll}})
	if code := adminCall(srv1, "PUT", "plugins/peer", rawOff); code != 200 {
		t.Fatalf("停用 peer 失败：%d", code)
	}
	waitUntil(t, "peer 停用", func() bool { v, _ := a1.Plugins.Get("peer"); return v.State == plugin.StateStopped })
	clearSent()
	sendRoomMsg(a1, "r1", "m9", "u1", "/svc peer echo after-stop", true)
	waitUntil(t, "停用降级返回", func() bool { mu.Lock(); defer mu.Unlock(); return len(sent) >= 1 })
	if got := popSent()[0].Text; got != "UNAVAILABLE" {
		t.Fatalf("停用目标插件后应返回 UNAVAILABLE，实际：%s", got)
	}

	// 4. 注册生日一次性任务（r1，misfire=run_once，in_character），然后彻底关闭并重启整个宿主！
	bdayAt := getNow().Add(2 * time.Minute).UTC().Format(time.RFC3339)
	sendRoomMsg(a1, "r1", "m10", "u1", "/bday "+bdayAt+" bday-alice-2026 in_character", true)
	waitUntil(t, "注册生日任务", func() bool { mu.Lock(); defer mu.Unlock(); return len(sent) >= 1 })
	clearSent()

	stop1()
	if err := a1.Close(t.Context()); err != nil {
		t.Fatalf("关闭第一个 App 失败：%v", err)
	}

	// 模拟离线错过 5 分钟后重新启动整个宿主进程，验证任务恢复 + 补发 + 幂等去重！
	setNow(getNow().Add(7 * time.Minute))
	a2, srv2, stop2 := openApp()
	defer func() {
		stop2()
		_ = a2.Close(t.Context())
	}()
	waitUntil(t, "重启后 hub 自动恢复运行", func() bool {
		v, err := a2.Plugins.Get("hub")
		return err == nil && v.State == plugin.StateRunning
	})

	if err := a2.Plugins.TickSchedules(t.Context()); err != nil {
		t.Fatalf("重启后 TickSchedules 失败：%v", err)
	}
	waitUntil(t, "重启后生日祝福到达 r1", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(sent) >= 1
	})
	bdayMsgs := popSent()
	if len(bdayMsgs) != 1 || bdayMsgs[0].RoomID != "r1" || !strings.Contains(bdayMsgs[0].Text, "大蛋糕") {
		t.Fatalf("重启后应以角色口吻向 r1 发 1 条生日祝福，实际：%+v", bdayMsgs)
	}
	rawBday, _ := os.ReadFile(filepath.Join(dataDir, "plugin-data", "hub", "bday_result.json"))
	if !strings.Contains(string(rawBday), `"missed":true`) {
		t.Fatalf("离线错过任务应标记 missed=true：%s", string(rawBday))
	}

	// 用相同幂等键再次发送：持久化账本必须拦截重复发送。
	sendRoomMsg(a2, "r1", "m11", "u1", "/send bday-alice-2026 birthday direct 重复祝福不应发出", true)
	waitUntil(t, "幂等返回", func() bool { mu.Lock(); defer mu.Unlock(); return len(sent) >= 1 })
	dupRes := popSent()
	if len(dupRes) != 1 || !strings.Contains(dupRes[0].Text, `"skipped_duplicate":1`) {
		t.Fatalf("重复幂等键应跳过发送：%+v", dupRes)
	}

	// 5. 全套抑制路径验证：退订、屏蔽词、每日配额、安静时段。
	// 5a. r2 退订后，再发主题 anime:frieren 只给 r1 发，r2 记为 opted_out。
	sendRoomMsg(a2, "r2", "m12", "u2", "/optout anime", true)
	waitUntil(t, "r2 退订", func() bool { mu.Lock(); defer mu.Unlock(); return len(sent) >= 1 })
	clearSent()
	sendRoomMsg(a2, "r1", "m13", "u1", "/pub anime:frieren ep-13 第13集更新", true)
	waitUntil(t, "退订后扇出", func() bool { mu.Lock(); defer mu.Unlock(); return len(sent) >= 2 })
	outs := popSent()
	// 1 条来自 pub 投递给 r1，1 条是 /pub 命令返回 JSON。
	hasR2 := false
	hasOptOut := false
	for _, m := range outs {
		if m.RoomID == "r2" {
			hasR2 = true
		}
		if strings.Contains(m.Text, `"reason":"opted_out"`) && strings.Contains(m.Text, `"sent":1`) {
			hasOptOut = true
		}
	}
	if hasR2 || !hasOptOut {
		t.Fatalf("退订抑制未生效：%+v", outs)
	}

	// 5b. 屏蔽词与每日配额。
	cfg, _ := a2.Assistant.Settings.Get(t.Context(), siteID)
	cfg.Chat.BlockedWords = []string{"违禁词"}
	_ = a2.Assistant.Settings.Save(t.Context(), siteID, cfg)
	clearSent()
	sendRoomMsg(a2, "r1", "m14", "u1", "/send k-blocked news direct 这条含违禁词", true)
	waitUntil(t, "屏蔽词结果", func() bool { mu.Lock(); defer mu.Unlock(); return len(sent) >= 1 })
	if txt := popSent()[0].Text; !strings.Contains(txt, `"reason":"blocked"`) {
		t.Fatalf("屏蔽词未拦截：%s", txt)
	}

	// 每日配额：r1 已发过多次，将上限设为 1 立即触发 quota。
	a2.Plugins.NotifyPerTargetLimit = 1
	sendRoomMsg(a2, "r1", "m15", "u1", "/send k-quota news direct 超出配额", true)
	waitUntil(t, "配额结果", func() bool { mu.Lock(); defer mu.Unlock(); return len(sent) >= 1 })
	if txt := popSent()[0].Text; !strings.Contains(txt, `"reason":"quota"`) {
		t.Fatalf("配额未拦截：%s", txt)
	}
	a2.Plugins.NotifyPerTargetLimit = 50

	// 5c. 安静时段：配置全天 Factor=0，主动通知返回 quiet_hours 且不发送。
	cfg.Chat.Periods = []settings.Period{{From: "00:00", To: "23:59", Factor: 0}}
	_ = a2.Assistant.Settings.Save(t.Context(), siteID, cfg)
	sendRoomMsg(a2, "r1", "m16", "u1", "/send k-quiet news direct 安静时段别打扰", true)
	waitUntil(t, "安静时段结果", func() bool { mu.Lock(); defer mu.Unlock(); return len(sent) >= 1 })
	if txt := popSent()[0].Text; !strings.Contains(txt, `"reason":"quiet_hours"`) {
		t.Fatalf("安静时段未拦截：%s", txt)
	}

	// 6. 卸载清理：卸载 hub 后定时任务和订阅必须清除。
	if code := adminCall(srv2, "DELETE", "plugins/hub", nil); code != http.StatusNoContent && code != http.StatusOK {
		t.Fatalf("卸载 hub 失败：%d", code)
	}
	var schedLeft, subLeft int
	_ = a2.db.Read.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM plugin_schedules WHERE plugin_id = 'hub'`).Scan(&schedLeft)
	_ = a2.db.Read.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM plugin_notify_subscriptions WHERE plugin_id = 'hub'`).Scan(&subLeft)
	if schedLeft != 0 || subLeft != 0 {
		t.Fatalf("卸载后应清理全部定时任务与订阅，剩余 schedules=%d subs=%d", schedLeft, subLeft)
	}
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("等待超时：%s", what)
}
