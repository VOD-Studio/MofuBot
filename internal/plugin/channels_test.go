package plugin

import (
	"testing"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func TestSupportsChannel(t *testing.T) {
	tests := []struct {
		name     string
		channels []string
		channel  string
		want     bool
	}{
		{"empty supports all", nil, "site", true},
		{"empty supports platform", nil, "telegram", true},
		{"wildcard supports all", []string{"*"}, "qq", true},
		{"match site", []string{"site"}, "site", true},
		{"web alias for site", []string{"web"}, "site", true},
		{"site alias for web", []string{"site"}, "web", true},
		{"match telegram", []string{"telegram"}, "telegram", true},
		{"telegram rejects site", []string{"telegram"}, "site", false},
		{"site rejects telegram", []string{"site"}, "telegram", false},
		{"multiple channels match one", []string{"site", "telegram"}, "telegram", true},
		{"multiple channels reject other", []string{"site", "telegram"}, "qq", false},
		{"case insensitive", []string{"Telegram"}, "telegram", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := supportsChannel(tt.channels, tt.channel); got != tt.want {
				t.Errorf("supportsChannel(%v, %q) = %v, want %v", tt.channels, tt.channel, got, tt.want)
			}
		})
	}
}

func TestChannelAndPlatform(t *testing.T) {
	mgr := &Manager{
		platforms: map[string]string{
			"tg_bot_1": "telegram",
			"qq_bot_1": "qq",
		},
		off: map[string]map[string]bool{},
	}

	siteScope := assistant.Scope{SiteID: "s1", RoomID: "general"}
	ch, pf := mgr.channelAndPlatform(siteScope)
	if ch != "site" || pf != "" {
		t.Errorf("expected site channel, got ch=%q, pf=%q", ch, pf)
	}

	tgScope := assistant.Scope{SiteID: "s1", RoomID: assistant.ExternalPrefix + "tg_bot_1:chat_99"}
	ch, pf = mgr.channelAndPlatform(tgScope)
	if ch != "telegram" || pf != "telegram" {
		t.Errorf("expected telegram channel, got ch=%q, pf=%q", ch, pf)
	}

	unknownScope := assistant.Scope{SiteID: "s1", RoomID: assistant.ExternalPrefix + "unknown_acc:room"}
	ch, pf = mgr.channelAndPlatform(unknownScope)
	if ch != "platform" || pf != "platform" {
		t.Errorf("expected fallback platform, got ch=%q, pf=%q", ch, pf)
	}
}

func TestPluginChannelUsable(t *testing.T) {
	mgr := &Manager{
		platforms: map[string]string{
			"tg_bot_1": "telegram",
		},
		off: map[string]map[string]bool{},
	}

	tgOnlyPlugin := &instance{
		manifest: &plugin.Manifest{
			ID:       "tg_mod",
			Channels: []string{"telegram"},
		},
		settings: Settings{
			Enabled: true,
			Audience: assistant.Audience{
				Access: assistant.AccessAll,
			},
		},
	}

	siteOnlyPlugin := &instance{
		manifest: &plugin.Manifest{
			ID:       "site_game",
			Channels: []string{"site"},
		},
		settings: Settings{
			Enabled: true,
			Audience: assistant.Audience{
				Access: assistant.AccessAll,
			},
		},
	}

	universalPlugin := &instance{
		manifest: &plugin.Manifest{
			ID: "universal_calc",
		},
		settings: Settings{
			Enabled: true,
			Audience: assistant.Audience{
				Access: assistant.AccessAll,
			},
		},
	}

	siteScope := assistant.Scope{SiteID: "s1", RoomID: "general"}
	tgScope := assistant.Scope{SiteID: "s1", RoomID: assistant.ExternalPrefix + "tg_bot_1:chat_99"}

	if mgr.usable(tgOnlyPlugin, siteScope) {
		t.Errorf("tgOnlyPlugin should NOT be usable on siteScope")
	}
	if !mgr.usable(tgOnlyPlugin, tgScope) {
		t.Errorf("tgOnlyPlugin should be usable on tgScope")
	}

	if !mgr.usable(siteOnlyPlugin, siteScope) {
		t.Errorf("siteOnlyPlugin should be usable on siteScope")
	}
	if mgr.usable(siteOnlyPlugin, tgScope) {
		t.Errorf("siteOnlyPlugin should NOT be usable on tgScope")
	}

	if !mgr.usable(universalPlugin, siteScope) {
		t.Errorf("universalPlugin should be usable on siteScope")
	}
	if !mgr.usable(universalPlugin, tgScope) {
		t.Errorf("universalPlugin should be usable on tgScope")
	}
}

func TestScopeOfChannels(t *testing.T) {
	cachePlatformKind("tg_acc_1", "telegram")

	siteScope := assistant.Scope{
		SiteID:         "site_123",
		ConversationID: "conv_1",
		Owner:          "user:42",
		RoomID:         "room_general",
	}
	outSite := ScopeOf(siteScope)
	if outSite.Channel != "site" || outSite.Platform != "" {
		t.Errorf("ScopeOf(siteScope) Channel=%q, Platform=%q; want site, ''", outSite.Channel, outSite.Platform)
	}

	tgScope := assistant.Scope{
		SiteID:         "site_123",
		ConversationID: "conv_2",
		Owner:          "room:platform:tg_acc_1:group_8",
		RoomID:         assistant.ExternalPrefix + "tg_acc_1:group_8",
	}
	outTg := ScopeOf(tgScope)
	if outTg.Channel != "telegram" || outTg.Platform != "telegram" {
		t.Errorf("ScopeOf(tgScope) Channel=%q, Platform=%q; want telegram, telegram", outTg.Channel, outTg.Platform)
	}
}
