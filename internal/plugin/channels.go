package plugin

import (
	"context"
	"database/sql"
	"strings"
	"sync"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/store"
)

var (
	platformKindsMu sync.RWMutex
	platformKinds   = map[string]string{}
)

func cachePlatformKind(id, kind string) {
	if id == "" || kind == "" {
		return
	}
	platformKindsMu.Lock()
	platformKinds[id] = kind
	platformKindsMu.Unlock()
}

func defaultPlatformKind(id string) string {
	if id == "" {
		return ""
	}
	platformKindsMu.RLock()
	defer platformKindsMu.RUnlock()
	return platformKinds[id]
}

// readPlatforms 从数据库中预加载已知平台账号的类型（如 telegram、qq 等）。
func (m *Manager) readPlatforms(ctx context.Context) error {
	if m.db == nil {
		return nil
	}
	type pair struct{ id, kind string }
	list, err := store.Query(ctx, m.db.Read, func(r *sql.Rows) (v pair, err error) {
		return v, r.Scan(&v.id, &v.kind)
	}, `SELECT id, kind FROM platforms`)
	if err != nil {
		// 数据库可能尚未完成对应迁移或处于早期测试中，不阻断 Manager 启动
		return nil
	}
	m.platformsMu.Lock()
	defer m.platformsMu.Unlock()
	if m.platforms == nil {
		m.platforms = map[string]string{}
	}
	for _, v := range list {
		m.platforms[v.id] = v.kind
		cachePlatformKind(v.id, v.kind)
	}
	return nil
}

// SetPlatformKind 记录或更新平台账号的种类。
func (m *Manager) SetPlatformKind(id, kind string) {
	if id == "" {
		return
	}
	m.platformsMu.Lock()
	if m.platforms == nil {
		m.platforms = map[string]string{}
	}
	m.platforms[id] = kind
	m.platformsMu.Unlock()
	cachePlatformKind(id, kind)
}

// platformKind 查询平台账号的类型，先读内存，未命中时查数据库并缓存。
func (m *Manager) platformKind(account string) string {
	if account == "" {
		return ""
	}
	m.platformsMu.RLock()
	k, ok := m.platforms[account]
	m.platformsMu.RUnlock()
	if ok {
		return k
	}
	if k := defaultPlatformKind(account); k != "" {
		m.SetPlatformKind(account, k)
		return k
	}
	if m.db != nil {
		var kind string
		if err := m.db.Read.QueryRow(`SELECT kind FROM platforms WHERE id = ?`, account).Scan(&kind); err == nil && kind != "" {
			m.SetPlatformKind(account, kind)
			return kind
		}
	}
	return ""
}

// channelAndPlatform 返回 Scope 所在的渠道名称与平台类型。
// 网站渠道返回 ("site", "")，平台渠道返回 ("telegram", "telegram") 等。
func (m *Manager) channelAndPlatform(s assistant.Scope) (channel, platform string) {
	if rest, ok := strings.CutPrefix(s.RoomID, assistant.ExternalPrefix); ok {
		account, _, _ := strings.Cut(rest, ":")
		kind := m.platformKind(account)
		if kind == "" {
			kind = "platform"
		}
		return kind, kind
	}
	return "site", ""
}

// supportsChannel 检查插件声明的渠道是否支持当前渠道。
// channels 为空或包含 "*" 表示全渠道通用支持。
func supportsChannel(channels []string, channel string) bool {
	if len(channels) == 0 || channel == "" {
		return true
	}
	for _, ch := range channels {
		ch = strings.TrimSpace(strings.ToLower(ch))
		if ch == "*" || ch == channel {
			return true
		}
		// 兼容别名：web 等同于 site
		if (ch == "web" && channel == "site") || (ch == "site" && channel == "web") {
			return true
		}
	}
	return false
}
