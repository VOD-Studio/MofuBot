package app

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/settings"
)

func TestThemeReachesTheWidgetWithoutItsSource(t *testing.T) {
	h := newHarness(t)
	config, err := h.app.Assistant.Settings.Get(t.Context(), h.siteID)
	if err != nil {
		t.Fatal(err)
	}
	theme := &config.Widget.Theme
	theme.Pattern, theme.Dark.Surface = "grid", "#202020"
	theme.CSS, theme.Style = "/* 内部备注 */", `[part~="bubble"]{color:red}`
	if err := h.app.Assistant.Settings.Save(t.Context(), h.siteID, config); err != nil {
		t.Fatal(err)
	}

	var body bytes.Buffer
	_, _ = body.ReadFrom(h.guest("a").request("GET", "/config", nil).Body)
	if strings.Contains(body.String(), "内部备注") {
		t.Fatal("原文不该发给访客")
	}
	var got struct{ Widget settings.Widget }
	if err := json.Unmarshal(body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Widget.Theme.Pattern != "grid" || got.Widget.Theme.Dark.Surface != "#202020" || got.Widget.Theme.Style != theme.Style {
		t.Fatalf("窗口收到的主题不对：%+v", got.Widget.Theme)
	}

	// 不带主题的请求只改它说到的，不清空主题
	config.Widget.Theme = settings.Theme{}
	config.Widget.Color = "#8fcdff"
	if err := h.app.Assistant.Settings.Save(t.Context(), h.siteID, config); err != nil {
		t.Fatal(err)
	}
	kept, err := h.app.Assistant.Settings.Get(t.Context(), h.siteID)
	if err != nil || kept.Widget.Theme.Pattern != "grid" || kept.Widget.Theme.CSS == "" || kept.Widget.Color != "#8fcdff" {
		t.Fatalf("主题没有留住：%+v %v", kept.Widget, err)
	}
}
