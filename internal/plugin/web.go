package plugin

import (
	"context"
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

// pageLife 是独立前端的地址多久失效。框一直开着时，它后来才读的文件也要能取到。
const pageLife = 12 * time.Hour

// webGrant 写在独立前端的地址里，说明能读哪个插件的文件、放在谁的页面里。
type webGrant struct {
	Plugin string `json:"p"`
	// Base 见 Screen.Base。
	Base    string `json:"b"`
	Expires int64  `json:"e"`
}

// plainBase 是能写进响应头的地址，不会混进别的指令。
var plainBase = regexp.MustCompile(`^https?://[A-Za-z0-9.:\[\]_-]+(/[A-Za-z0-9._~%-]+)*/$`)

// page 给出独立前端的网页的地址。
func (m *media) page(id, base, entry string) (string, error) {
	if !plainBase.MatchString(base) {
		return "", refusal("不知道是哪个页面在打开应用")
	}
	raw, err := json.Marshal(webGrant{id, base, time.Now().Add(pageLife).Unix()})
	if err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	return base + "plugin-web/" + token + "." + m.mac("web", token) + "/" + entry, nil
}

// Web 打开独立前端的一个文件。插件停用后读不到。
func (m *Manager) Web(token, name string) (*os.File, error) {
	id, _, err := m.WebBase(token)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(filepath.Join(m.dir, id, "web"))
	if err != nil {
		return nil, store.ErrNotFound
	}
	defer func() { _ = root.Close() }()
	name = filepath.FromSlash(path.Clean(name))
	if !fs.ValidPath(filepath.ToSlash(name)) {
		return nil, store.ErrNotFound
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, store.ErrNotFound
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, store.ErrNotFound
	}
	return f, nil
}

// WebBase 检查地址里的凭据，返回插件和它的 Screen.Base。
func (m *Manager) WebBase(token string) (id, base string, err error) {
	body, mac, _ := strings.Cut(token, ".")
	raw, err := base64.RawURLEncoding.DecodeString(body)
	var g webGrant
	if err != nil || !hmac.Equal([]byte(mac), []byte(m.media.mac("web", body))) || json.Unmarshal(raw, &g) != nil || time.Now().Unix() > g.Expires {
		return "", "", store.ErrNotFound
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if i := m.items[g.Plugin]; i == nil || i.process == nil {
		return "", "", store.ErrNotFound
	}
	return g.Plugin, g.Base, nil
}

// addressed 把内容里写成 remote:https:// 或 asset: 的整段文字换成能直接用的图片地址，不改动原来的内容。
func (m *media) addressed(owner, base string, v any) any {
	switch v := v.(type) {
	case string:
		if strings.HasPrefix(v, "remote:https://") || strings.HasPrefix(v, "asset:") {
			return base + "v1/plugin-media/" + strings.TrimPrefix(string(m.sign(owner, ui.Source(v))), mediaScheme)
		}
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = m.addressed(owner, base, v[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k := range v {
			out[k] = m.addressed(owner, base, v[k])
		}
		return out
	}
	return v
}

// link 给出能打开应用的网址，交给正在处理的这次调用里的人。
func (m *Manager) link(ctx context.Context, i *instance, in plugin.HostLinkParams) (any, error) {
	m.mu.Lock()
	who, ok := m.calls[in.Call]
	m.mu.Unlock()
	if !ok || !strings.HasPrefix(in.Call, i.manifest.ID+"/") {
		return nil, refuse("只能在处理命令、工具和钩子时取应用的网址")
	}
	address, err := m.address(ctx, i, in.UI, in.Route, who.scope, false)
	if err != nil {
		if _, ok := errors.AsType[*rpc.Error](err); !ok {
			err = refuse("%s", err)
		}
		return nil, err
	}
	return plugin.HostLinkResult{URL: address}, nil
}

// errNoLink 表示写得没错，只是现在没有网址可以给。
var errNoLink = errors.New("现在没有能打开应用的地址")

// address 给出打开应用的网址，later 表示对方可能过很久才打开。应用不存在或位置写错时返回 rpc.Error。
func (m *Manager) address(ctx context.Context, i *instance, name string, to plugin.Route, who plugin.Scope, later bool) (string, error) {
	at := slices.IndexFunc(i.manifest.UI, func(u plugin.UIInfo) bool {
		return u.ID == name && u.At == plugin.AtApp && u.Audience != plugin.ForAdmin
	})
	if at < 0 {
		return "", refuse("没有给用户、网站或聊天室看的应用 %s", name)
	}
	check := Screen{Route: to}
	if err := check.valid(); err != nil {
		return "", refuse("%s", err)
	}
	m.mu.Lock()
	closed := m.closed(i.manifest.ID, i.manifest.UI[at])
	m.mu.Unlock()
	switch {
	case closed:
		return "", errors.New("管理员没有开放这个应用")
	case m.Link == nil:
		return "", errNoLink
	}
	return m.Link(ctx, i.manifest.ID, i.manifest.UI[at], check.Route, who, later)
}
