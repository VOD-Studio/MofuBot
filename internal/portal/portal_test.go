package portal

import (
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/platform"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

func TestTelegramPortalLaunch(t *testing.T) {
	const room = "platform:tg1:-100"
	path := Path("moderation", "room", room, sdk.Route{Path: "/"})
	v := platform.Visitor{SiteID: "site", Account: "tg1", Owner: "user:alice", PlatformOwner: "telegram:5"}
	for _, tc := range []struct {
		name, address, room string
		mini                bool
	}{
		{"公开 HTTPS", "https://mofu.example/prefix", room, true},
		{"HTTP", "http://mofu.example", room, false},
		{"内网 IP", "https://192.168.1.1", room, false},
		{"本机的缩写", "https://127.1", room, false},
		{"内网域名", "https://admin.local", room, false},
		{"个人应用", "https://mofu.example", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &Service{Address: tc.address}
			put(&s.links, "app-demo", target{siteID: v.SiteID, account: v.Account, room: tc.room, path: path}, time.Minute, 1)
			got := s.Resume(v, "app-demo")
			if got.URL == "" || (got.MiniApp != "") != tc.mini {
				t.Fatalf("应该能用普通入口，且只为公开 HTTPS 的群应用给出 Mini App：%+v", got)
			}
		})
	}

	s := &Service{Address: "https://mofu.example"}
	put(&s.links, "app-old", target{siteID: v.SiteID, account: v.Account, room: room, path: path}, -time.Second, 1)
	if got := s.Resume(v, "app-old"); got.URL != "" || got.MiniApp != "" {
		t.Fatalf("过期的群链接不得签发票据：%+v", got)
	}
	put(&s.links, "app-demo", target{siteID: "other-site", account: v.Account, room: room, path: path}, time.Minute, 1)
	if got := s.Resume(v, "app-demo"); got.URL != "" || got.MiniApp != "" {
		t.Fatalf("跨站不得签发票据：%+v", got)
	}
	if token, ok := s.Exchange(s.code(Person{SiteID: v.SiteID, Owner: v.Owner}, -time.Second)); ok || token != "" {
		t.Fatal("过期的票据不能兑换新会话")
	}
}

func TestParsePath(t *testing.T) {
	cases := []struct {
		raw        string
		plugin, ui string
		room       string
		ok         bool
	}{
		{raw: "/keeper/home", plugin: "keeper", ui: "home", ok: true},
		{raw: "#/keeper/home/week?day=6", plugin: "keeper", ui: "home", ok: true},
		{raw: "/pad/board~room-1/draw?color=pink", plugin: "pad", ui: "board", room: "room-1", ok: true},
		{raw: Path("pad", "board", "platform:pf_1:-100", sdk.Route{Path: "/"}), plugin: "pad", ui: "board", room: "platform:pf_1:-100", ok: true},
		{raw: "/pad/board~", ok: false},
		{raw: "/pad/", ok: false},
		{raw: "", ok: false},
	}
	for _, tc := range cases {
		p, u, r, ok := ParsePath(tc.raw)
		if ok != tc.ok || p != tc.plugin || u != tc.ui || r != tc.room {
			t.Errorf("ParsePath(%q) = (%q, %q, %q, %v), want (%q, %q, %q, %v)", tc.raw, p, u, r, ok, tc.plugin, tc.ui, tc.room, tc.ok)
		}
	}
}
