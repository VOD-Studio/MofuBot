package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/examples/plant-shop/shop"
	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/protocol"
	mofubot "github.com/VOD-Studio/mofubot/sdk/go"
)

// decide 以某个人的身份访问授权页面的接口。
func (h *harness) decide(user, method string, body any, headers ...string) (int, mofubot.GrantState) {
	h.t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(method, "https://plants.example/mofubot/permissions", strings.NewReader(string(raw)))
	req.AddCookie(&http.Cookie{Name: shop.UserCookie, Value: user})
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.client.PermissionsHandler().ServeHTTP(w, req)
	var out mofubot.GrantState
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (h *harness) grants() (out struct {
	All       bool        `json:"all"`
	Functions []string    `json:"functions"`
	Request   *site.Asked `json:"request"`
}) {
	h.t.Helper()
	if code := h.admin("GET", "sites/"+h.siteID+"/grants", nil, &out); code != http.StatusOK {
		h.t.Fatalf("读取授权：%d", code)
	}
	return out
}

func TestOwnerDecidesWhatTheBotMayDo(t *testing.T) {
	h := newHarness(t)
	ask := func(body string) int { return h.admin("POST", "sites/"+h.siteID+"/grants", []byte(body), nil) }
	for _, body := range []string{`{}`, `{"functions":["place_order"]}`, `{"functions":["nothing"]}`, `{"all":true,"functions":["post_notice"]}`} {
		if code := ask(body); code != http.StatusBadRequest {
			t.Errorf("%s 应被拒绝：%d", body, code)
		}
	}
	if code := ask(`{"functions":["post_notice"],"reason":"想帮忙发公告"}`); code != http.StatusOK {
		t.Fatalf("应能提出申请：%d", code)
	}
	var state mofubot.GrantState
	h.eventually("网站收到申请", func() bool {
		_, state = h.decide(shop.Owner, "GET", nil)
		return state.Request != nil
	})
	if state.Request.Reason != "想帮忙发公告" || !h.grants().Request.Waiting() {
		t.Fatalf("两边都应看到申请：%+v", state.Request)
	}
	yes := protocol.Grants{Functions: []string{"post_notice", "place_order"}, Answered: state.Request.ID}
	if code, _ := h.decide("alice", "PUT", yes); code != http.StatusForbidden {
		t.Errorf("别人不能授权：%d", code)
	}
	if code, _ := h.decide(shop.Owner, "PUT", yes, "Sec-Fetch-Site", "cross-site"); code != http.StatusForbidden {
		t.Errorf("别的网站不能借店长的登录状态授权：%d", code)
	}
	if got := h.grants(); len(got.Functions) != 0 {
		t.Fatalf("没有答复之前不能有权限：%+v", got)
	}
	code, state := h.decide(shop.Owner, "PUT", yes)
	if code != http.StatusOK || state.Request != nil || len(state.Functions) != 1 {
		t.Fatalf("只授权需要授权的功能：%d %+v", code, state)
	}
	if got := h.grants(); got.Request.Waiting() || len(got.Functions) != 1 || got.Functions[0] != "post_notice" {
		t.Fatalf("应知道站长的答复：%+v", got)
	}

	notice := reply{tools: []toolUse{{"post_notice", `{"text":"今天上新"}`}}}
	h.model.script(notice, reply{text: "发不了"})
	h.user("alice").say("", "发条公告", nil)
	if len(h.shop.Notices()) != 0 || !strings.Contains(h.model.lastMessages(), "只有店长") {
		t.Fatal("没有权限的人不能借它办事")
	}
	h.model.script(notice, reply{text: "不行"})
	h.guest("a").say("", "发条公告", nil)
	if len(h.shop.Notices()) != 0 {
		t.Fatal("访客不能借它办事")
	}
	boss := h.user(shop.Owner)
	h.model.script(notice, reply{text: "发好了"})
	boss.say("", "发条公告", nil)
	if len(h.shop.Notices()) != 1 {
		t.Fatal("店长应能让它发公告")
	}

	// 收回后，即使 MofuBot 还不知道，网站也不执行。
	h.decide(shop.Owner, "PUT", protocol.Grants{})
	if len(h.grants().Functions) != 0 {
		t.Fatal("收回后应立刻知道")
	}
	if err := h.app.Sites.SetGrants(t.Context(), h.siteID, protocol.Grants{All: true}); err != nil {
		t.Fatal(err)
	}
	h.model.script(notice, reply{text: "没有权限"})
	boss.say("", "再发一条", nil)
	if len(h.shop.Notices()) != 1 || !strings.Contains(h.model.lastMessages(), "站长没有授权") {
		t.Fatal("网站应按自己保存的授权核对")
	}
}

func TestGrantedActionsStillAskInTheWindow(t *testing.T) {
	h := newHarness(t)
	h.decide(shop.Owner, "PUT", protocol.Grants{All: true})
	h.model.script(reply{tools: []toolUse{{"ban_customer", `{"customer":"mallory"}`}}}, reply{text: "停用了"})
	h.user(shop.Owner).say("", "停用 mallory", func(e assistant.Event) bool {
		if e.Type == assistant.EventConfirm {
			if h.shop.Banned("mallory") {
				t.Error("确认前不能停用")
			}
			if err := h.shop.Decide(t.Context(), shop.Owner, e.Confirmation.ID, true); err != nil {
				t.Error(err)
			}
		}
		return true
	})
	if !h.shop.Banned("mallory") {
		t.Fatal("同意后应停用")
	}
}

func TestGrantedActionsInChat(t *testing.T) {
	asked := make(chan protocol.Call, 10)
	r := newChatRoom(t, func(s *shop.Shop) {
		s.OnAsk = func(_ context.Context, call protocol.Call, f protocol.Function) error {
			asked <- call
			return &mofubot.ConfirmationRequired{Confirmation: protocol.Confirmation{ID: "c1", Title: f.Title, ExpiresAt: time.Now().Add(time.Hour)}}
		}
		// 消息编号由测试决定，店长的都以 boss 开头。
		s.Sender = func(a protocol.ChatAsker) string {
			if strings.HasPrefix(a.MessageID, "boss") {
				return shop.Owner
			}
			return "alice"
		}
	})
	n := 0
	boss := func(m *protocol.ChatMessage) { n++; m.Mentioned, m.ID = true, "boss"+strings.Repeat("!", n) }
	notice := reply{tools: []toolUse{{"post_notice", `{"text":"今天上新"}`}}}
	say := func(name string, change func(*protocol.ChatMessage), replies ...reply) {
		t.Helper()
		r.model.script(replies...)
		r.say(name, "@Mofu 帮个忙", change)
		r.next()
	}

	say("店长", boss, notice, reply{text: "还没有权限"})
	if len(r.shop.Notices()) != 0 || strings.Contains(r.model.lastMessages(), `"name":"post_notice","parameters"`) {
		t.Fatal("没有授权时不能使用")
	}
	r.decide(shop.Owner, "PUT", protocol.Grants{All: true})
	say("小明", mention, notice, reply{text: "只有店长能让我发"})
	if len(r.shop.Notices()) != 0 {
		t.Fatal("没有权限的人不能借它办事")
	}
	say("店长", boss, notice, reply{text: "发好了"})
	r.next() // 公告的地址单独一条
	if len(r.shop.Notices()) != 1 || len(asked) != 0 {
		t.Fatal("影响有限的功能应直接执行")
	}
	say("店长", boss, reply{tools: []toolUse{{"ban_customer", `{"customer":"mallory"}`}}}, reply{text: "点一下卡片"})
	select {
	case call := <-asked:
		if !call.Own || call.Asker == nil || !strings.HasPrefix(call.Asker.MessageID, "boss") {
			t.Errorf("应说明是谁要求的：%+v", call)
		}
	default:
		t.Fatal("危险的功能应先请本人确认")
	}

	config, err := r.app.Assistant.Settings.Get(t.Context(), r.siteID)
	if err != nil {
		t.Fatal(err)
	}
	config.GrantAdminOnly = true
	if err := r.app.Assistant.Settings.Save(t.Context(), r.siteID, config); err != nil {
		t.Fatal(err)
	}
	say("店长", boss, notice, reply{text: "只听管理员的"})
	if len(r.shop.Notices()) != 1 {
		t.Fatal("只听管理员的时，其他人不能使用")
	}

	// 没有人叫它时不能自己动手。
	config.GrantAdminOnly = false
	if err := r.app.Assistant.Settings.Save(t.Context(), r.siteID, config); err != nil {
		t.Fatal(err)
	}
	r.listen()
	r.model.reply("没有人点名叫你", `{"action":"reply","message":1}`)
	r.model.script(notice, reply{text: "嗯"})
	r.say("店长", "今天上新了", func(m *protocol.ChatMessage) { m.ID = "boss-aside" })
	r.next()
	if len(r.shop.Notices()) != 1 {
		t.Fatal("没有人叫它时不能使用")
	}
}

func TestBotAsksForPermissionOnlyForAdmins(t *testing.T) {
	r := newChatRoom(t)
	admin := func(m *protocol.ChatMessage) { m.Mentioned, m.Sender.Admin = true, true }
	ask := reply{tools: []toolUse{{"mofu_request_permission", `{"functions":["ban_customer"],"reason":"有人捣乱"}`}}}
	r.model.script(ask, reply{text: "申请不了"})
	r.say("小明", "你去申请权限", mention)
	r.next()
	if r.grants().Request != nil {
		t.Fatal("普通成员不能让它打扰站长")
	}
	r.model.script(ask, reply{text: "申请啦"})
	r.say("站长", "你去申请权限", admin)
	r.next()
	first := r.grants().Request
	if !first.Waiting() || len(first.Functions) != 1 || first.Reason != "有人捣乱" {
		t.Fatalf("应提出申请：%+v", first)
	}
	r.model.script(ask, reply{text: "在等答复"})
	r.say("站长", "再申请一次", admin)
	r.next()
	if again := r.grants().Request; again.ID != first.ID || !strings.Contains(r.model.lastMessages(), "站长还没有答复") {
		t.Fatal("等答复时不应重复申请")
	}
	r.eventually("网站收到申请", func() bool { _, s := r.decide(shop.Owner, "GET", nil); return s.Request != nil })
	r.decide(shop.Owner, "PUT", protocol.Grants{Answered: first.ID})
	r.model.script(ask, reply{text: "站长没有同意"})
	r.say("站长", "再申请一次", admin)
	r.next()
	if again := r.grants().Request; again.ID != first.ID || again.Waiting() || !strings.Contains(r.model.lastMessages(), "没有同意") {
		t.Fatal("刚被拒绝时不应马上再申请")
	}
}
