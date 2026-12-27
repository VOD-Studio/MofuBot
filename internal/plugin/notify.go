package plugin

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	defaultNotifyPerTarget   = 10
	defaultNotifyTargetTotal = 20
	defaultNotifyPluginTotal = 200
	maxNotifyTextRunes       = 2000
	maxNotifySubscribers     = 500
)

// Delivery 把插件发起的主动通知交由宿主实际投递，并执行聊天室/安静时段/屏蔽词护栏。
type Delivery interface {
	// DeliverRoom 向聊天室投递主动消息；若因安静时段、禁用、暂停、离线或屏蔽词被抑制，返回非空 reason 且 err == nil。
	DeliverRoom(ctx context.Context, siteID, roomID, mode, text string, now time.Time) (reason string, err error)
	// DeliverUser 向窗口用户写入未读主动消息；支持 direct 与 in_character。
	DeliverUser(ctx context.Context, siteID, owner, mode, text string, now time.Time) (reason string, err error)
	// SiteTimezone 返回站点配置的 IANA 时区，找不到时返回 UTC。
	SiteTimezone(ctx context.Context, siteID string) string
}

type notifyTarget struct {
	key       string
	scopeKind string // room | user
	siteID    string
	roomID    string
	owner     string
	personaID string
}

func targetFromScope(s plugin.Scope) (notifyTarget, bool) {
	if s.SiteID == "" {
		return notifyTarget{}, false
	}
	if s.Room && s.RoomID != "" {
		return notifyTarget{
			key:       "room:" + s.SiteID + ":" + s.RoomID,
			scopeKind: plugin.PerRoom,
			siteID:    s.SiteID,
			roomID:    s.RoomID,
			owner:     "room:" + s.RoomID,
			personaID: s.PersonaID,
		}, true
	}
	if s.Owner != "" && !strings.HasPrefix(s.Owner, "room:") {
		return notifyTarget{
			key:       "user:" + s.SiteID + ":" + s.Owner,
			scopeKind: plugin.PerUser,
			siteID:    s.SiteID,
			owner:     s.Owner,
			personaID: s.PersonaID,
		}, true
	}
	return notifyTarget{}, false
}

func (m *Manager) notifyQuotas() (perTarget, targetTotal, pluginTotal int) {
	perTarget = cmp.Or(m.NotifyPerTargetLimit, defaultNotifyPerTarget)
	targetTotal = cmp.Or(m.NotifyTargetTotalLimit, defaultNotifyTargetTotal)
	pluginTotal = cmp.Or(m.NotifyPluginLimit, defaultNotifyPluginTotal)
	return perTarget, targetTotal, pluginTotal
}

func (m *Manager) resolveCallTarget(pluginID, call string) (notifyTarget, error) {
	if call == "" {
		return notifyTarget{}, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "这次调用已经结束，或没有带上 call，不知道是谁的数据"}
	}
	m.mu.Lock()
	ac, ok := m.calls[call]
	m.mu.Unlock()
	if !ok || !strings.HasPrefix(call, pluginID+"/") {
		return notifyTarget{}, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "这次调用已经结束，或没有带上 call，不知道是谁的数据"}
	}
	t, ok := targetFromScope(ac.scope)
	if !ok {
		return notifyTarget{}, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "当前调用没有绑定聊天室或用户，不能定向发送主动通知"}
	}
	return t, nil
}

func validateNotifyBody(idempotencyKey, mode, text string) (string, error) {
	bad := func(msg string) error { return &rpc.Error{Code: rpc.CodeInvalidParams, Message: msg} }
	if strings.TrimSpace(idempotencyKey) == "" || len(idempotencyKey) > 128 {
		return "", bad("idempotency_key 不能为空且不能超过 128 字节")
	}
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > maxNotifyTextRunes {
		return "", bad("主动通知内容不能为空且不能超过 2000 字")
	}
	mode = cmp.Or(strings.TrimSpace(mode), plugin.NotifyDirect)
	if mode != plugin.NotifyDirect && mode != plugin.NotifyInCharacter {
		return "", bad("mode 只能是 direct 或 in_character")
	}
	return mode, nil
}

func (m *Manager) handleNotifySend(ctx context.Context, i *instance, raw json.RawMessage) (any, error) {
	var in plugin.NotifySendParams
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
	}
	mode, err := validateNotifyBody(in.IdempotencyKey, in.Mode, in.Text)
	if err != nil {
		return nil, err
	}
	target, err := m.resolveCallTarget(i.manifest.ID, in.Call)
	if err != nil {
		return nil, err
	}
	var out plugin.NotifyResult
	m.deliverOne(ctx, i, target, strings.TrimSpace(in.IdempotencyKey), strings.TrimSpace(in.Category), mode, strings.TrimSpace(in.Text), &out)
	return out, nil
}

func (m *Manager) handleNotifySubscribe(ctx context.Context, i *instance, raw json.RawMessage) (any, error) {
	var in plugin.NotifySubscribeParams
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
	}
	topic := strings.TrimSpace(in.Topic)
	if topic == "" || len(topic) > 128 {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "订阅主题不能为空且不能超过 128 字节"}
	}
	target, err := m.resolveCallTarget(i.manifest.ID, in.Call)
	if err != nil {
		return nil, err
	}
	_, err = m.db.Write.ExecContext(ctx, `INSERT INTO plugin_notify_subscriptions
		(plugin_id, topic, target_key, category, site_id, room_id, owner, persona_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (plugin_id, topic, target_key) DO UPDATE SET
			category = excluded.category, persona_id = excluded.persona_id`,
		i.manifest.ID, topic, target.key, strings.TrimSpace(in.Category),
		target.siteID, target.roomID, target.owner, target.personaID, m.now().Unix())
	return struct{}{}, err
}

func (m *Manager) handleNotifyUnsubscribe(ctx context.Context, i *instance, raw json.RawMessage) (any, error) {
	var in plugin.NotifyUnsubscribeParams
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
	}
	target, err := m.resolveCallTarget(i.manifest.ID, in.Call)
	if err != nil {
		return nil, err
	}
	topic := strings.TrimSpace(in.Topic)
	if topic == "" {
		_, err = m.db.Write.ExecContext(ctx, `DELETE FROM plugin_notify_subscriptions WHERE plugin_id = ? AND target_key = ?`, i.manifest.ID, target.key)
	} else {
		_, err = m.db.Write.ExecContext(ctx, `DELETE FROM plugin_notify_subscriptions WHERE plugin_id = ? AND topic = ? AND target_key = ?`, i.manifest.ID, topic, target.key)
	}
	return struct{}{}, err
}

func (m *Manager) handleNotifyOptOut(ctx context.Context, i *instance, raw json.RawMessage) (any, error) {
	var in plugin.NotifyOptOutParams
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
	}
	target, err := m.resolveCallTarget(i.manifest.ID, in.Call)
	if err != nil {
		return nil, err
	}
	category := strings.TrimSpace(in.Category)
	if in.OptOut {
		_, err = m.db.Write.ExecContext(ctx, `INSERT INTO plugin_notify_optouts (plugin_id, target_key, category, created_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (plugin_id, target_key, category) DO NOTHING`, i.manifest.ID, target.key, category, m.now().Unix())
	} else {
		_, err = m.db.Write.ExecContext(ctx, `DELETE FROM plugin_notify_optouts WHERE plugin_id = ? AND target_key = ? AND category = ?`, i.manifest.ID, target.key, category)
	}
	return struct{}{}, err
}

func (m *Manager) handleNotifyPublish(ctx context.Context, i *instance, raw json.RawMessage) (any, error) {
	var in plugin.NotifyPublishParams
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
	}
	topic := strings.TrimSpace(in.Topic)
	if topic == "" || len(topic) > 128 {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "主题不能为空且不能超过 128 字节"}
	}
	mode, err := validateNotifyBody(in.IdempotencyKey, in.Mode, in.Text)
	if err != nil {
		return nil, err
	}
	subs, err := store.Query(ctx, m.db.Read, func(r *sql.Rows) (v struct {
		target   notifyTarget
		category string
	}, err error) {
		err = r.Scan(&v.target.key, &v.category, &v.target.siteID, &v.target.roomID, &v.target.owner, &v.target.personaID)
		if v.target.roomID != "" {
			v.target.scopeKind = plugin.PerRoom
		} else {
			v.target.scopeKind = plugin.PerUser
		}
		return v, err
	}, `SELECT target_key, category, site_id, room_id, owner, persona_id FROM plugin_notify_subscriptions WHERE plugin_id = ? AND topic = ? ORDER BY created_at LIMIT ?`, i.manifest.ID, topic, maxNotifySubscribers)
	if err != nil {
		return nil, err
	}
	var out plugin.NotifyResult
	for _, sub := range subs {
		cat := cmp.Or(strings.TrimSpace(in.Category), sub.category)
		m.deliverOne(ctx, i, sub.target, strings.TrimSpace(in.IdempotencyKey), cat, mode, strings.TrimSpace(in.Text), &out)
	}
	return out, nil
}

func (m *Manager) deliverOne(ctx context.Context, i *instance, t notifyTarget, key, category, mode, text string, out *plugin.NotifyResult) {
	now := m.now()
	pluginID := i.manifest.ID
	recordSuppressed := func(reason string, duplicate bool) {
		if duplicate {
			out.SkippedDuplicate++
		} else {
			out.Suppressed++
		}
		out.Outcomes = append(out.Outcomes, plugin.NotifyOutcome{Scope: t.scopeKind, Status: "suppressed", Reason: reason})
		_, _ = m.db.Write.ExecContext(ctx, `INSERT INTO plugin_notify_ledger (plugin_id, idempotency_key, target_key, site_id, room_id, category, status, reason, created_at) VALUES (?, ?, ?, ?, ?, ?, 'suppressed', ?, ?)`,
			pluginID, key, t.key, t.siteID, t.roomID, category, reason, now.Unix())
	}

	// 1. 校验插件启用状态、受众范围与房间开关。
	m.mu.Lock()
	check := assistant.Scope{SiteID: t.siteID, Owner: t.owner, Room: t.roomID != "", RoomID: t.roomID}
	usable := i.settings.Enabled && m.usable(i, check)
	m.mu.Unlock()
	if !usable {
		recordSuppressed("disabled", false)
		return
	}

	// 2. 校验用户/聊天室退订状态。
	var optedOut int
	if err := m.db.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM plugin_notify_optouts WHERE plugin_id = ? AND target_key = ? AND (category = '' OR category = ?)`, pluginID, t.key, category).Scan(&optedOut); err == nil && optedOut > 0 {
		recordSuppressed("opted_out", false)
		return
	}

	// 3. 校验每日限额（按站点时区当日零点起算）。
	tz := "UTC"
	if m.Delivery != nil && t.siteID != "" {
		tz = cmp.Or(m.Delivery.SiteTimezone(ctx, t.siteID), "UTC")
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	localNow := now.In(loc)
	dayStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc).Unix()
	perTarget, targetTotal, pluginTotal := m.notifyQuotas()
	var nPluginTarget, nTargetTotal, nPluginTotal int
	_ = m.db.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM plugin_notify_ledger WHERE plugin_id = ? AND target_key = ? AND status = 'sent' AND created_at >= ?`, pluginID, t.key, dayStart).Scan(&nPluginTarget)
	_ = m.db.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM plugin_notify_ledger WHERE target_key = ? AND status = 'sent' AND created_at >= ?`, t.key, dayStart).Scan(&nTargetTotal)
	_ = m.db.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM plugin_notify_ledger WHERE plugin_id = ? AND status = 'sent' AND created_at >= ?`, pluginID, dayStart).Scan(&nPluginTotal)
	if nPluginTarget >= perTarget || nTargetTotal >= targetTotal || nPluginTotal >= pluginTotal {
		recordSuppressed("quota", false)
		return
	}

	// 4. 先占幂等锁再投递：崩溃重启绝不重复发送。
	res, err := m.db.Write.ExecContext(ctx, `INSERT INTO plugin_notify_ledger (plugin_id, idempotency_key, target_key, site_id, room_id, category, status, reason, created_at) VALUES (?, ?, ?, ?, ?, ?, 'sent', '', ?)`,
		pluginID, key, t.key, t.siteID, t.roomID, category, now.Unix())
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			recordSuppressed("duplicate", true)
			return
		}
		slog.Warn("写入主动通知账本失败", "plugin", pluginID, "error", err)
		out.Suppressed++
		out.Outcomes = append(out.Outcomes, plugin.NotifyOutcome{Scope: t.scopeKind, Status: "failed", Reason: "ledger_error"})
		return
	}
	ledgerID, _ := res.LastInsertId()

	if m.Delivery == nil {
		_, _ = m.db.Write.ExecContext(ctx, `UPDATE plugin_notify_ledger SET status = 'suppressed', reason = 'unavailable' WHERE id = ?`, ledgerID)
		out.Suppressed++
		out.Outcomes = append(out.Outcomes, plugin.NotifyOutcome{Scope: t.scopeKind, Status: "suppressed", Reason: "unavailable"})
		return
	}

	var reason string
	if t.scopeKind == plugin.PerRoom {
		reason, err = m.Delivery.DeliverRoom(ctx, t.siteID, t.roomID, mode, text, now)
	} else {
		reason, err = m.Delivery.DeliverUser(ctx, t.siteID, t.owner, mode, text, now)
	}
	if err != nil {
		msg := clipString(err.Error(), 120)
		_, _ = m.db.Write.ExecContext(ctx, `UPDATE plugin_notify_ledger SET status = 'failed', reason = ? WHERE id = ?`, msg, ledgerID)
		out.Suppressed++
		out.Outcomes = append(out.Outcomes, plugin.NotifyOutcome{Scope: t.scopeKind, Status: "failed", Reason: msg})
		return
	}
	if reason != "" {
		_, _ = m.db.Write.ExecContext(ctx, `UPDATE plugin_notify_ledger SET status = 'suppressed', reason = ? WHERE id = ?`, reason, ledgerID)
		out.Suppressed++
		out.Outcomes = append(out.Outcomes, plugin.NotifyOutcome{Scope: t.scopeKind, Status: "suppressed", Reason: reason})
		return
	}
	out.Sent++
	out.Outcomes = append(out.Outcomes, plugin.NotifyOutcome{Scope: t.scopeKind, Status: "sent"})
}

// notifyManageTool 提供自然语言管理插件主动通知退订的工具，仅在安装有 notify 插件时暴露给模型。
func (m *Manager) notifyManageTool(s assistant.Scope) []assistant.Tool {
	target, ok := targetFromScope(ScopeOf(s))
	if !ok {
		return nil
	}
	m.mu.Lock()
	hasNotify := false
	for _, i := range m.items {
		if i.process != nil && m.usable(i, s) && slices.Contains(granted(i.manifest, i.settings.Granted), plugin.PermissionNotify) {
			hasNotify = true
			break
		}
	}
	m.mu.Unlock()
	if !hasNotify {
		return nil
	}
	return []assistant.Tool{{
		Name:        "mofu_plugin_notifications",
		Title:       "管理插件主动提醒",
		Description: "查看、退订或恢复当前聊天室/用户的插件主动通知。action 为 list（查看订阅与退订）、mute（退订某插件或某分类）、unmute（恢复接收）。",
		Parameters:  json.RawMessage(`{"type":"object","properties":{"action":{"type":"string","enum":["list","mute","unmute"]},"plugin_id":{"type":"string","description":"插件 ID"},"category":{"type":"string","description":"可选分类，留空表示该插件全部主动提醒"}},"required":["action"]}`),
		Write:       true,
		Extra:       true,
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Action   string `json:"action"`
				PluginID string `json:"plugin_id"`
				Category string `json:"category"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", &assistant.ToolError{Status: "error", Message: "参数不正确"}
			}
			switch in.Action {
			case "list":
				subs, err := store.Query(ctx, m.db.Read, func(r *sql.Rows) (v map[string]string, err error) {
					var pid, topic, cat string
					err = r.Scan(&pid, &topic, &cat)
					return map[string]string{"plugin_id": pid, "topic": topic, "category": cat}, err
				}, `SELECT plugin_id, topic, category FROM plugin_notify_subscriptions WHERE target_key = ? ORDER BY plugin_id, topic`, target.key)
				if err != nil {
					return "", err
				}
				muted, err := store.Query(ctx, m.db.Read, func(r *sql.Rows) (v map[string]string, err error) {
					var pid, cat string
					err = r.Scan(&pid, &cat)
					return map[string]string{"plugin_id": pid, "category": cat}, err
				}, `SELECT plugin_id, category FROM plugin_notify_optouts WHERE target_key = ? ORDER BY plugin_id, category`, target.key)
				if err != nil {
					return "", err
				}
				raw, _ := json.Marshal(map[string]any{"subscriptions": subs, "muted": muted})
				return string(raw), nil
			case "mute":
				if strings.TrimSpace(in.PluginID) == "" {
					return "", &assistant.ToolError{Status: "error", Message: "请说明要退订哪个插件的通知"}
				}
				_, err := m.db.Write.ExecContext(ctx, `INSERT INTO plugin_notify_optouts (plugin_id, target_key, category, created_at) VALUES (?, ?, ?, ?) ON CONFLICT (plugin_id, target_key, category) DO NOTHING`,
					strings.TrimSpace(in.PluginID), target.key, strings.TrimSpace(in.Category), m.now().Unix())
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("已退订插件 %s 的主动通知", strings.TrimSpace(in.PluginID)), nil
			case "unmute":
				if strings.TrimSpace(in.PluginID) == "" {
					return "", &assistant.ToolError{Status: "error", Message: "请说明要恢复哪个插件的通知"}
				}
				_, err := m.db.Write.ExecContext(ctx, `DELETE FROM plugin_notify_optouts WHERE plugin_id = ? AND target_key = ? AND category = ?`,
					strings.TrimSpace(in.PluginID), target.key, strings.TrimSpace(in.Category))
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("已恢复插件 %s 的主动通知", strings.TrimSpace(in.PluginID)), nil
			default:
				return "", &assistant.ToolError{Status: "error", Message: "不支持的操作"}
			}
		},
	}}
}
