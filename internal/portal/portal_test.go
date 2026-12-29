package portal

import (
	"testing"

	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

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
