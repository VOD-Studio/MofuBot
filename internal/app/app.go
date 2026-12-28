// Package app 装配全部服务，主程序与测试共用。
package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"time"

	"github.com/VOD-Studio/mofubot"
	"github.com/VOD-Studio/mofubot/internal/adminlook"
	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/broker"
	"github.com/VOD-Studio/mofubot/internal/chat"
	"github.com/VOD-Studio/mofubot/internal/config"
	"github.com/VOD-Studio/mofubot/internal/connect"
	"github.com/VOD-Studio/mofubot/internal/cover"
	"github.com/VOD-Studio/mofubot/internal/draw"
	"github.com/VOD-Studio/mofubot/internal/files"
	"github.com/VOD-Studio/mofubot/internal/httpapi"
	"github.com/VOD-Studio/mofubot/internal/journal"
	"github.com/VOD-Studio/mofubot/internal/knowledge"
	"github.com/VOD-Studio/mofubot/internal/memory"
	"github.com/VOD-Studio/mofubot/internal/models"
	"github.com/VOD-Studio/mofubot/internal/mood"
	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/internal/platform"
	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/internal/portal"
	"github.com/VOD-Studio/mofubot/internal/reminder"
	"github.com/VOD-Studio/mofubot/internal/secret"
	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/songbook"
	"github.com/VOD-Studio/mofubot/internal/spend"
	"github.com/VOD-Studio/mofubot/internal/sticker"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/internal/updates"
	"github.com/VOD-Studio/mofubot/internal/voice"
	"github.com/VOD-Studio/mofubot/web"
)

// App 是装配完成的服务。
type App struct {
	Reminders   *reminder.Service
	Handler     http.Handler
	Sites       *site.Service
	Broker      *broker.Broker
	Assistant   *assistant.Assistant
	Plugins     *plugin.Manager
	Portal      *portal.Service
	Memory      *memory.Service
	Chat        *chat.Service
	Connections *connect.Service
	Journal     *journal.Service
	Platforms   *platform.Service
	Updates     *updates.Service
	Releases    *updates.Checker
	Covers      *cover.Service
	Voice       *voice.Service

	stickers *sticker.Service
	coverURL string
	db       *store.DB
}

// New 打开数据库、准备预设站点并装配服务。
func New(ctx context.Context, cfg *config.Config) (*App, error) {
	box, err := secret.NewBox(cfg.SecretKey)
	if err != nil {
		return nil, err
	}
	db, err := store.Open(ctx, filepath.Join(cfg.DataDir, "mofubot.db"))
	if err != nil {
		return nil, err
	}
	modelService := models.NewService(db, box)
	modelService.PriceTable = cfg.PriceTable
	modelService.OpenPrices(filepath.Join(cfg.DataDir, "prices.json"))
	index := knowledge.New(db, modelService)
	sites := site.NewService(db, index)
	for name, key := range cfg.Sites {
		if _, err := sites.EnsureKey(ctx, name, key); err != nil {
			return nil, errors.Join(fmt.Errorf("准备站点 %s: %w", name, err), db.Close())
		}
	}
	calls := broker.New(db, func() string {
		b := make([]byte, 12)
		_, _ = rand.Read(b)
		return hex.EncodeToString(b)
	})
	connections := connect.New(db, box)
	plugins, err := plugin.NewManager(db, box, cfg.DataDir, modelService, index)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("读取插件: %w", err), db.Close())
	}
	documents := &files.Service{DB: db, DataDir: cfg.DataDir}
	connections.Version, connections.Source, connections.Workspace = cfg.Version, modelService, documents.WorkspaceDir()
	if err := connections.Open(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("读取外部连接: %w", err), db.Close())
	}
	siteSettings := settings.NewService(db)
	memories, stickers := memory.New(db, modelService, siteSettings), sticker.New(db, modelService)
	stickers.DefaultKit = cfg.StickerKit
	reminders := &reminder.Service{DB: db, Settings: siteSettings}
	quota, songs := &models.Quota{Models: modelService}, &songbook.Service{DB: db}
	changes := &updates.Service{Sites: sites, Own: updates.Parse(mofubot.Changelog)}
	releases := &updates.Checker{Current: cfg.Version, DataDir: cfg.DataDir, ReleasesURL: cfg.ReleasesURL, UpdaterURL: cfg.UpdaterURL, UpdaterToken: cfg.UpdaterToken}
	releases.Open()
	singer := &voice.Service{Models: modelService, Settings: siteSettings, Quota: quota, Songs: songs}
	painter := &draw.Service{Models: modelService, Settings: siteSettings, Quota: quota}
	bot := &assistant.Assistant{
		Moods: &mood.Service{DB: db, Models: modelService},
		DB:    db, Sites: sites, Broker: calls, Models: modelService, Knowledge: index,
		Personas: persona.NewService(db), Settings: siteSettings,
		Extensions: []assistant.Extension{memories, stickers, reminders, connections, documents, painter,
			singer, &spend.Service{Models: modelService, Settings: siteSettings, Sites: sites}, changes, plugins},
	}
	plugins.Moods, plugins.Personas = bot.Moods, bot.Personas
	bot.Moods.OnChange = func(siteID, personaID string, m mood.Mood) {
		p := persona.Persona{ID: personaID}
		plugins.EmitEvent(assistant.HostEvent{
			Name:  "mood.changed",
			Scope: assistant.Scope{SiteID: siteID, Persona: p},
			Data: map[string]any{
				"text": m.Text, "valence": m.Valence, "arousal": m.Arousal,
				"intensity": m.Intensity, "source": m.Source,
			},
		})
	}
	singer.Moods, singer.Director = bot.Moods, plugins
	reminders.Assistant, bot.Met = bot, connections.Met
	connections.See = bot.Describe
	rooms := &chat.Service{DB: db, Assistant: bot, Broker: calls, Stickers: stickers, Memory: memories}
	bot.Extensions = append(bot.Extensions, rooms)
	calls.Decided, changes.Chat = rooms.Decided, rooms
	platforms := &platform.Service{DB: db, Box: box, Sites: sites, Chat: rooms, Settings: bot.Settings, Broker: calls, Version: cfg.Version}
	platforms.OnState = func(siteID, accountID, kind, name string, online bool) {
		ev := "channel.disconnected"
		if online {
			ev = "channel.connected"
		}
		plugins.EmitEvent(assistant.HostEvent{
			Name:  ev,
			Scope: assistant.Scope{SiteID: siteID},
			Data:  map[string]any{"account_id": accountID, "kind": kind, "name": name},
		})
	}
	rooms.Outlet, painter.Outlet = platforms, platforms
	rooms.Watcher, plugins.Rooms, plugins.History = plugins, platforms, rooms.History
	platforms.Tap, platforms.Moved = plugins.Pressed, plugins.Moved
	apps := &portal.Service{Sites: sites, Broker: calls, Platforms: platforms, Plugins: plugins, Address: cfg.PublicURL}
	plugins.Link, platforms.Resume = apps.Link, apps.Resume
	plugins.Delivery = &pluginDelivery{sites: sites, settings: siteSettings, rooms: rooms, bot: bot}
	bot.Extensions = append(bot.Extensions, apps)
	covers := &cover.Service{DB: db, Models: modelService, Songs: songs, Personas: bot.Personas, Sites: sites, Chat: rooms, Broker: calls, Timbre: voice.Of}
	singer.Covers = covers
	diary := &journal.Service{DB: db, Assistant: bot, Broker: calls, Chat: rooms}
	// 插件一启动就可能要用到上面的任何一项，全部接好才能打开。
	plugins.Version, plugins.Bundle, plugins.Memory, plugins.Render = cfg.Version, cfg.PluginBundle, cfg.PluginMemory, connections.Render
	if err := plugins.Open(ctx); err != nil {
		connections.Close()
		return nil, errors.Join(fmt.Errorf("读取插件: %w", err), db.Close())
	}
	plugins.UpgradeBundled(ctx)
	return &App{
		Sites: sites, Broker: calls, Assistant: bot, Plugins: plugins, Portal: apps, Memory: memories, Chat: rooms, Connections: connections, Reminders: reminders, Journal: diary, Platforms: platforms, Updates: changes, Releases: releases, Covers: covers, Voice: singer, stickers: stickers, coverURL: cfg.CoverURL, db: db,
		Handler: httpapi.New(httpapi.Deps{Sites: sites, Broker: calls, AdminToken: cfg.AdminToken, Assistant: bot, Plugins: plugins, Memory: memories, Stickers: stickers, Songs: songs, Covers: covers, Voice: singer, Chat: rooms, Connections: connections, Reminders: reminders, Journal: diary, Platforms: platforms, Portal: apps, Files: documents, Look: adminlook.New(db), Releases: releases, Logs: cfg.Logs, DataDir: cfg.DataDir, Version: cfg.Version, Build: cfg.Build, Started: time.Now(), Assets: web.Files(), TrustProxy: cfg.TrustProxy}),
	}, nil
}

// Run 执行后台任务直到 ctx 取消。
func (a *App) Run(ctx context.Context) {
	go a.stickers.Run(ctx)
	go a.Platforms.Run(ctx)
	go a.Assistant.Models.Run(ctx)
	if a.coverURL != "" {
		go a.Assistant.Models.Preset(ctx, "cover", a.coverURL)
	}
	go a.Assistant.Knowledge.Run(ctx)
	go a.every(ctx, 10*time.Minute, "整理记忆", a.Memory.Sweep)
	go a.every(ctx, 20*time.Second, "送达提醒", a.Reminders.Deliver)
	go a.every(ctx, 10*time.Second, "插件定时任务", a.Plugins.TickSchedules)
	go a.every(ctx, 5*time.Second, "做翻唱", a.Covers.Tick)
	go a.every(ctx, 20*time.Second, "发出翻唱", a.Covers.Deliver)
	go a.every(ctx, 5*time.Minute, "写日记", a.Journal.Tick)
	go a.every(ctx, 30*time.Second, "发出更新日志", a.Updates.Tick)
	go a.every(ctx, 6*time.Hour, "检查新版本", a.Releases.Tick)
	go a.every(ctx, 6*time.Hour, "更新插件", a.Plugins.AutoUpdate)
	go a.every(ctx, 6*time.Hour, "清理聊天记录", a.Chat.Cleanup)
	go a.every(ctx, 6*time.Hour, "清理过期心情", a.Assistant.Moods.Cleanup)
	a.every(ctx, 6*time.Hour, "清理过期对话", a.Assistant.Cleanup)
}

type pluginDelivery struct {
	sites    *site.Service
	settings *settings.Service
	rooms    *chat.Service
	bot      *assistant.Assistant
}

func (d *pluginDelivery) DeliverRoom(ctx context.Context, siteID, roomID, mode, text string, now time.Time) (string, error) {
	current, err := d.sites.Get(ctx, siteID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return "site_not_found", nil
		}
		return "", err
	}
	return d.rooms.DeliverProactive(ctx, current, roomID, mode, text, now)
}

func (d *pluginDelivery) DeliverUser(ctx context.Context, siteID, owner, mode, text string, now time.Time) (string, error) {
	current, err := d.sites.Get(ctx, siteID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return "site_not_found", nil
		}
		return "", err
	}
	cfg, err := d.settings.Get(ctx, siteID)
	if err != nil {
		return "", err
	}
	if cfg.Chat.FrequencyAt(1.0, now.In(cfg.Location())) <= 0 {
		return "quiet_hours", nil
	}
	if settings.Blocked(text, cfg.Chat.BlockedWords) {
		return "blocked", nil
	}
	finalText := text
	if mode == "in_character" && d.bot.Models.Ready(ctx, models.TaskChat) {
		p, err := d.bot.Personas.Get(ctx, cfg.PersonaID)
		if err == nil {
			moodKey := mood.WidgetKey(siteID, owner, "")
			spoken, err := d.bot.Speak(ctx, assistant.Speech{
				Site: current, Persona: &p, Mood: moodKey, Direct: true, Scene: "proactive",
				Rules:     "你正在给对方发一条主动通知或问候。请用你平时的口吻自然传达要点，不要编造事实，不超过两句话。",
				Situation: "主动通知要点：" + text,
				Text:      text,
			})
			if err == nil && spoken.Text != "" && !settings.Blocked(spoken.Text, cfg.Chat.BlockedWords) {
				finalText = spoken.Text
			}
		}
	}
	convs, err := d.bot.Conversations(ctx, siteID, owner)
	convID := ""
	if err == nil && len(convs) > 0 {
		convID = convs[0].ID
	}
	_, err = d.bot.Notify(ctx, siteID, owner, convID, finalText)
	return "", err
}

func (d *pluginDelivery) SiteTimezone(ctx context.Context, siteID string) string {
	cfg, err := d.settings.Get(ctx, siteID)
	if err != nil || cfg.Timezone == "" {
		return "UTC"
	}
	return cfg.Timezone
}

// every 立即执行一次任务，之后按间隔重复，直到 ctx 取消。
func (a *App) every(ctx context.Context, interval time.Duration, name string, task func(context.Context) error) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		if err := task(ctx); err != nil && ctx.Err() == nil {
			slog.Error(name+"失败", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Close 等待进行中的对话结束并关闭数据库。
func (a *App) Close(ctx context.Context) error {
	a.Chat.Wait(ctx)
	a.Assistant.Wait(ctx)
	a.Plugins.Close()
	a.Connections.Close()
	return a.db.Close()
}
