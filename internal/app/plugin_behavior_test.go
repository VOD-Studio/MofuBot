package app

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/mood"
	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/protocol"
)

// 验证 Phase A 全链路：
//  1. 零命令、零页面、纯惰性 Pull+Cache 插件（rhythm 形态）在睡眠时短路压制普通群聊且缓存复用（不重复 RPC），
//     同时 @ 提及、私聊、管理员 /quiet 命令完全不受阻断，停用后立即恢复。
//  2. 多插件频率倍率累乘（0.5 × 0.8 = 0.4）与慢插件 300ms 超时隔离（不拖垮回复）。
//  3. 自然群聊暗号提权（meme 形态）不劫持普通问句，PerRoom 与 PerPersona 严格隔离且改名不漂移。
//  4. state.read / mood.read / mood.nudge 权限严格校验、跨插件状态只读查询与停用自动失效。
//  5. mofu_say 本轮即时情绪零额外 Moods.Feel 请求直接回写动态心情，且私聊/窗口与公开心情严格隔离。
func TestPluginBehaviorAndMood(t *testing.T) {
	r := newChatRoom(t)
	binary := buildPlugin(t, "./testdata/lifepulse")

	install := func(id, mode, extra string, enabled bool, granted []string) {
		t.Helper()
		manifest := `{"id":"` + id + `","name":"` + id + `","version":"1.0.0","author":"MofuBot","protocol":1,"command":["./plugin"]` + extra + `}`
		archive := pack(t, map[string][]byte{
			"plugin":      binary,
			"mode":        []byte(mode),
			"plugin.json": []byte(manifest),
		})
		if code := r.admin("POST", "plugins", archive, nil); code != 200 {
			t.Fatalf("安装 %s 失败：%d", id, code)
		}
		if enabled {
			raw, _ := json.Marshal(plugin.Settings{
				Enabled:  true,
				Audience: assistant.Audience{Access: assistant.AccessAll},
				Granted:  granted,
			})
			if code := r.admin("PUT", "plugins/"+id, raw, nil); code != 200 {
				t.Fatalf("启用 %s 失败：%d", id, code)
			}
			r.eventually(id+" 启动", func() bool {
				v, err := r.app.Plugins.Get(id)
				return err == nil && v.State == plugin.StateRunning
			})
		}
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

	// 允许测试里控制旁听 consider 回答。
	r.model.mu.Lock()
	r.model.background = map[string]string{
		"没有人点名叫你": `{"action":"reply","message":1,"mood":"还挺开心","valence":1,"arousal":1,"why":"接话"}`,
	}
	r.model.mu.Unlock()

	t.Run("零命令睡眠插件短路旁听并缓存_但提及私聊和管理员命令不受阻断_停用即恢复", func(t *testing.T) {
		install("rhythm", "sleep", `,"requires":["state/1","behavior/1"]`, true, nil)

		// 连续两条普通群聊：应被睡眠软沉默直接短路跳过，不触发 consider() 模型调用。
		r.say("小明", "今天天气真好啊", nil)
		r.quiet()
		r.say("小红", "大家晚上吃什么", nil)
		r.quiet()

		r.model.mu.Lock()
		considered := r.model.seen["没有人点名叫你"]
		r.model.mu.Unlock()
		if considered != "" {
			t.Fatalf("睡眠期间普通群聊不应调用 consider()：%s", considered)
		}

		// 验证 Pull+Cache：两次决策应复用 ValidUntil 缓存，仅拉取一次 state/snapshot 且带稳定 PersonaID。
		data, err := os.ReadFile(filepath.Join(r.dataDir, "plugins", "rhythm", "state_calls"))
		if err != nil {
			t.Fatalf("未读取到 state_calls：%v", err)
		}
		parts := strings.Split(strings.TrimSpace(string(data)), "|")
		if len(parts) != 2 || parts[0] != "1" || parts[1] == "" {
			t.Fatalf("应命中缓存只拉取 1 次且带稳定 PersonaID，实际：%q", string(data))
		}

		// 管理员诊断 Observation.Looks 应记录睡眠原因与插件来源。
		obs, err := r.app.Chat.Observe(t.Context(), r.siteID, r.room.ID)
		if err != nil || len(obs.Looks) == 0 || obs.Looks[len(obs.Looks)-1].Source != "rhythm" || !strings.Contains(obs.Looks[len(obs.Looks)-1].Why, "正在睡觉") {
			t.Fatalf("诊断应记录睡眠原因：%+v %v", obs, err)
		}

		// L2 权威：明确 @ 提及时必须正常回应，并带入刚被叫醒的语境。
		r.model.script(reply{text: "唔……刚醒，怎么啦？"})
		r.say("小明", "@Mofu 醒醒帮我看一下", mention)
		if out := r.next(); out.Text != "唔……刚醒，怎么啦？" {
			t.Fatalf("睡眠期间 @ 提及必须回应：%+v", out)
		}
		if !strings.Contains(r.model.lastMessages(), "刚被对方叫醒") {
			t.Fatalf("@ 提及唤醒应带入叫醒语境：%s", r.model.lastMessages())
		}

		// L1 权威：管理员 /quiet 与 /wake 永不受插件睡眠影响。
		r.say("管理员", "@Mofu /quiet 5", func(m *protocol.ChatMessage) { m.Mentioned, m.Sender.Admin = true, true })
		if out := r.next(); !strings.Contains(out.Text, "安静") {
			t.Fatalf("管理员 /quiet 命令不应受插件影响：%+v", out)
		}
		r.say("管理员", "@Mofu /wake", func(m *protocol.ChatMessage) { m.Mentioned, m.Sender.Admin = true, true })
		if out := r.next(); !strings.Contains(out.Text, "回来") {
			t.Fatalf("管理员 /wake 命令不应受插件影响：%+v", out)
		}

		// 开启 SleepDND 后：群里普通 @ 在睡眠期间免打扰，但管理员 @ 和私聊依然唤醒。
		cfg, err := r.app.Assistant.Settings.Get(t.Context(), r.siteID)
		if err != nil {
			t.Fatal(err)
		}
		cfg.Chat.SleepDND = true
		if err := r.app.Assistant.Settings.Save(t.Context(), r.siteID, cfg); err != nil {
			t.Fatal(err)
		}
		r.say("小明", "@Mofu 睡着了没", mention)
		r.quiet()
		obs, err = r.app.Chat.Observe(t.Context(), r.siteID, r.room.ID)
		if err != nil || len(obs.Looks) == 0 || !strings.Contains(obs.Looks[len(obs.Looks)-1].Why, "睡眠免打扰") {
			t.Fatalf("SleepDND 应记录睡眠免打扰原因：%+v %v", obs, err)
		}
		r.model.script(reply{text: "管理员叫我立刻醒！"})
		r.say("管理员", "@Mofu 紧急同步一下", func(m *protocol.ChatMessage) { m.Mentioned, m.Sender.Admin = true, true })
		if out := r.next(); out.Text != "管理员叫我立刻醒！" {
			t.Fatalf("SleepDND 下管理员 @ 仍必须回应：%+v", out)
		}
		r.model.script(reply{text: "私聊随时都在呀"})
		dm := protocol.ChatIncoming{
			Room: protocol.ChatRoom{ID: "dm-sleep-dnd", Name: "私聊", Direct: true},
			Message: protocol.ChatMessage{
				ID: "dm-dnd-1", Sender: protocol.ChatSender{ID: "u-normal", Name: "小明"},
				Text: "在吗", SentAt: time.Now(),
			},
		}
		if err := r.app.Chat.Receive(t.Context(), r.site, dm); err != nil {
			t.Fatal(err)
		}
		if out := r.next(); out.RoomID != "dm-sleep-dnd" || out.Text != "私聊随时都在呀" {
			t.Fatalf("SleepDND 下私聊仍必须回应：%+v", out)
		}
		cfg.Chat.SleepDND = false
		if err := r.app.Assistant.Settings.Save(t.Context(), r.siteID, cfg); err != nil {
			t.Fatal(err)
		}

		// 停用插件后状态立刻清空，普通群聊恢复参与。
		setEnabled("rhythm", false)
		r.model.script(reply{text: "我回来啦"})
		r.say("小明", "有人在聊天吗", nil)
		if out := r.next(); out.Text != "我回来啦" {
			t.Fatalf("停用睡眠插件后应立即恢复旁听参与：%+v", out)
		}
	})

	t.Run("多插件倍率累乘与慢插件超时隔离", func(t *testing.T) {
		install("cold-life", "cold", `,"requires":["state/1","behavior/1"]`, true, nil)
		install("busy-life", "factor80", `,"requires":["behavior/1"]`, true, nil)
		install("slow-life", "hang", `,"requires":["behavior/1"]`, true, nil)

		p, err := r.app.Assistant.Personas.Get(t.Context(), persona.Default().ID)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		dec := r.app.Assistant.Advise(t.Context(), assistant.BehaviorRequest{
			Scope: assistant.Scope{SiteID: r.siteID, Owner: "room:" + r.room.ID, Persona: p, Room: true, RoomID: r.room.ID, Scene: "overheard"},
		})
		if elapsed := time.Since(start); elapsed > 1200*time.Millisecond {
			t.Fatalf("慢插件应在 300ms 被超时隔离，实际耗时 %s", elapsed)
		}
		// 0.5 × 0.8 = 0.4
		if math.Abs(dec.FrequencyFactor-0.4) > 0.001 {
			t.Fatalf("多插件倍率应累乘为 0.4，实际：%.4f (reasons=%+v)", dec.FrequencyFactor, dec.Reasons)
		}
		if math.Abs(dec.VoiceBias-0.5) > 0.001 || len(dec.VoiceCues) == 0 || !strings.Contains(dec.VoiceCues[0].Style, "鼻音") {
			t.Fatalf("感冒状态应输出 VoiceBias=0.5 与鼻音提示：%+v", dec)
		}
		setEnabled("busy-life", false)
		setEnabled("slow-life", false)
	})

	t.Run("跨插件只读状态查询_权限隔离_PerPersona改名不漂移_自然群暗号提权与隔离", func(t *testing.T) {
		// 创建并启用自定义人设，便于真实测试人设改名后稳定 PersonaID 与 StateChance。
		custom, err := r.app.Assistant.Personas.Save(t.Context(), persona.Persona{
			Name: "小莫", Identity: "爱聊天的助手", StateChance: 0.8, States: []string{"犯困"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := r.app.Assistant.Settings.SetPersona(t.Context(), r.siteID, custom.ID); err != nil {
			t.Fatal(err)
		}

		perms := `,"requires":["storage/1","state/1","behavior/1"],"permissions":[{"id":"storage"},{"id":"state.read","optional":true},{"id":"mood.read","optional":true},{"id":"mood.nudge","optional":true}]`
		install("cuebot", "cue", perms, true, nil)

		// 未授予可选权限时应被宿主严格拒绝。
		r.say("小明", "/inspect features", nil)
		if got := r.next().Text; got != "state=true behavior=true" {
			t.Fatalf("宿主应通告 state/1 与 behavior/1：%q", got)
		}
		r.say("小明", "/inspect states", nil)
		if got := r.next().Text; !strings.Contains(got, "state.read") {
			t.Fatalf("无 state.read 权限应拒绝：%q", got)
		}
		r.say("小明", "/inspect mood", nil)
		if got := r.next().Text; !strings.Contains(got, "mood.read") {
			t.Fatalf("无 mood.read 权限应拒绝：%q", got)
		}
		r.say("小明", "/inspect nudge", nil)
		if got := r.next().Text; !strings.Contains(got, "mood.nudge") {
			t.Fatalf("无 mood.nudge 权限应拒绝：%q", got)
		}

		// 授予可选权限后应正常读取 cold-life 状态与宿主心情，并支持有界 nudge。
		raw, _ := json.Marshal(plugin.Settings{
			Enabled:  true,
			Audience: assistant.Audience{Access: assistant.AccessAll},
			Granted:  []string{"state.read", "mood.read", "mood.nudge"},
		})
		if code := r.admin("PUT", "plugins/cuebot", raw, nil); code != 200 {
			t.Fatal(code)
		}
		r.eventually("cuebot 重启", func() bool {
			v, _ := r.app.Plugins.Get("cuebot")
			return v.State == plugin.StateRunning
		})
		r.say("小明", "/inspect states", nil)
		if got := r.next().Text; !strings.Contains(got, "cold-life:感冒还没好") {
			t.Fatalf("授权后应读到 cold-life 的角色状态：%q", got)
		}
		// 停用 cold-life 后，跨插件查询应立即看不到过时感冒状态。
		setEnabled("cold-life", false)
		r.say("小明", "/inspect states", nil)
		if got := r.next().Text; got != "none" {
			t.Fatalf("停用 cold-life 后状态应立即清除：%q", got)
		}

		// PerPersona 存储使用稳定 PersonaID，人设改名后仍读到同一份数据。
		r.say("小明", "/pnote 整理照片", nil)
		saved := r.next().Text
		if saved != "saved:"+custom.ID {
			t.Fatalf("保存 PerPersona 失败：%q", saved)
		}
		custom.Name = "莫芙改名测试"
		if _, err := r.app.Assistant.Personas.Save(t.Context(), *custom); err != nil {
			t.Fatal(err)
		}
		r.say("小明", "/pnote", nil)
		if got := r.next().Text; got != "true|整理照片|"+custom.ID {
			t.Fatalf("人设改名后 PerPersona 数据应保持连续不漂移：%q", got)
		}

		// PerRoom 暗号隔离与 overheard 自然关注提权（绝不劫持普通问题）。
		r.say("小明", "/addcue 今晚开团=先点奶茶", nil)
		if got := r.next().Text; got != "ok" {
			t.Fatalf("保存群暗号失败：%q", got)
		}
		decHit := r.app.Assistant.Advise(t.Context(), assistant.BehaviorRequest{
			Scope: assistant.Scope{SiteID: r.siteID, Owner: "room:r1", Persona: *custom, Room: true, RoomID: "r1", Scene: "overheard", Text: "今晚开团"},
		})
		if decHit.FrequencyFactor < 1.9 || len(decHit.ContextNotes) == 0 {
			t.Fatalf("r1 命中本群暗号应提权：%+v", decHit)
		}
		decOrdinary := r.app.Assistant.Advise(t.Context(), assistant.BehaviorRequest{
			Scope: assistant.Scope{SiteID: r.siteID, Owner: "room:r1", Persona: *custom, Room: true, RoomID: "r1", Scene: "overheard", Text: "你看过今晚开团的视频吗"},
		})
		if decOrdinary.FrequencyFactor != 1 {
			t.Fatalf("普通问句不应被暗号提权或劫持：%+v", decOrdinary)
		}
		decOtherRoom := r.app.Assistant.Advise(t.Context(), assistant.BehaviorRequest{
			Scope: assistant.Scope{SiteID: r.siteID, Owner: "room:r2", Persona: *custom, Room: true, RoomID: "r2", Scene: "overheard", Text: "今晚开团"},
		})
		if decOtherRoom.FrequencyFactor != 1 {
			t.Fatalf("r1 的暗号不应串到 r2：%+v", decOtherRoom)
		}

		// 有界 mood.nudge 生效并能通过 mood.read 读回。
		r.say("小明", "/inspect nudge", nil)
		if got := r.next().Text; got != "nudged" {
			t.Fatalf("mood.nudge 失败：%q", got)
		}
		r.say("小明", "/inspect mood", nil)
		if got := r.next().Text; !strings.Contains(got, "|") {
			t.Fatalf("mood.read 失败：%q", got)
		}
		setEnabled("cuebot", false)
	})

	t.Run("mofu_say本轮即时情绪零额外请求回写且私聊公开严格隔离", func(t *testing.T) {
		r.site.Hello.Voice = true
		v := &vendor{fakeModel: r.model, models: []string{"acme-tts"}}
		if _, err := r.app.Assistant.Models.Detect(t.Context(), r.addVendor(v)); err != nil {
			t.Fatal(err)
		}
		cfg, err := r.app.Assistant.Settings.Get(t.Context(), r.siteID)
		if err != nil {
			t.Fatal(err)
		}
		p, err := r.app.Assistant.Personas.Get(t.Context(), cfg.PersonaID)
		if err != nil {
			t.Fatal(err)
		}
		// 先设公开群聊低落心情。
		r.app.Assistant.Moods.Apply(t.Context(), mood.Key(r.siteID, r.room.ID, false, ""), p, "之前有点低落", -0.6, -0.3, "chat")
		r.model.mu.Lock()
		delete(r.model.seen, "此刻的心情")
		r.model.mu.Unlock()

		// 私聊收到夸奖，主模型调用 mofu_say 并附带本轮即时情绪。
		r.room = protocol.ChatRoom{ID: "dm-alice", Name: "私聊", Direct: true}
		r.model.script(reply{tools: []toolUse{{"mofu_say", `{"text":"嘿嘿谢谢夸奖呀","emotion":"被夸得有点害羞又开心","tone":"bright"}`}}})
		r.say("爱丽丝", "你今天表现太棒啦！", nil)
		out := r.next()
		if out.Voice == "" || out.Text != "嘿嘿谢谢夸奖呀" {
			t.Fatalf("应发出语音：%+v", out)
		}
		// 私聊心情立即更新为本轮即时情绪，且公开群聊心情不受私聊污染，且未额外触发 Moods.Feel！
		dmMood := r.app.Assistant.Moods.Current(t.Context(), mood.Key(r.siteID, "dm-alice", true, ""), p)
		pubMood := r.app.Assistant.Moods.Current(t.Context(), mood.Key(r.siteID, "r1", false, ""), p)
		if dmMood.Text != "被夸得有点害羞又开心" || dmMood.Valence <= 0 {
			t.Fatalf("私聊应立即融合本轮即时情绪：%+v", dmMood)
		}
		if pubMood.Text != "之前有点低落" {
			t.Fatalf("私聊即时情绪绝不应污染公开站点心情：%+v", pubMood)
		}
		r.model.mu.Lock()
		feelCalled := r.model.seen["此刻的心情"]
		r.model.mu.Unlock()
		if feelCalled != "" {
			t.Fatalf("mofu_say 已产出本轮即时情绪时不应再额外触发 Moods.Feel：%s", feelCalled)
		}
	})
}
