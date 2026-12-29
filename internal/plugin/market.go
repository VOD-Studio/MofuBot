package plugin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/outbound"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

const (
	sourcesKey = "plugin_sources"
	maxSources = 20
	maxIndex   = 4 << 20
	// maxVersions 是每个插件最多列出的版本数量。
	maxVersions = 200
	// Bundled 是随 MofuBot 一起发布的插件的来源。
	Bundled = "bundled"
	// Uploaded 是管理员在后台上传的插件的来源。
	Uploaded = "upload"
	// OfficialCatalog 是官方插件目录的固定地址，与自带官方插件互认同一来源以便无损迁移。
	OfficialCatalog = "https://vod-studio.github.io/MofuBot-Plugins/index.json"
	// OfficialAuthor 是官方自带与官方目录插件的统一作者标识。
	OfficialAuthor = "MofuBot"
)

// Offer 是一个可以安装的插件。
type Offer struct {
	// Source 是目录地址，或 Bundled。
	Source      string                         `json:"source"`
	ID          string                         `json:"id"`
	Name        string                         `json:"name"`
	Description string                         `json:"description"`
	Icon        string                         `json:"icon,omitempty"`
	Locales     map[string]plugin.ManifestText `json:"locales,omitempty"`
	Author      string                         `json:"author"`
	Homepage    string                         `json:"homepage"`
	Network     []string                       `json:"network,omitzero"`
	Pages       []plugin.PageInfo              `json:"pages,omitempty"`
	UI          []plugin.UIInfo                `json:"ui,omitempty"`
	Previews    []plugin.Preview               `json:"previews,omitempty"`
	Permissions []plugin.Permission            `json:"permissions,omitzero"`
	Channels    []string                       `json:"channels,omitempty"`
	// Capabilities 是装上以后会有的工具和命令，目录没有写时为空。
	Capabilities plugin.Capabilities `json:"capabilities"`
	// Release 是不挑版本时装的那一版，也是只写了一个版本的目录的写法。
	Release
	// Versions 是全部版本，从新到旧。
	Versions []Release `json:"versions"`
	// Installed 是已经安装的版本，没有安装时为空。
	Installed string `json:"installed"`
	// InstalledFrom 是已安装的那份的来源，与 Source 不同时安装会停用插件并清空配置。
	InstalledFrom string `json:"installed_from"`
	// Update 是已安装的那份可以更新到的版本，没有时为空。
	Update string `json:"update"`
}

// Release 是插件的一个版本。
type Release struct {
	Version string `json:"version"`
	// Download 是安装包地址，可以相对目录地址书写。
	Download string `json:"download,omitempty"`
	// SHA256 是安装包的校验和，由目录给出，不符时不安装。
	SHA256 string `json:"sha256,omitempty"`
	// Size 是安装包有多少字节，不知道时为 0。
	Size int64 `json:"size,omitempty"`
	// MinMofuBot 是能运行它的最低 MofuBot 版本。
	MinMofuBot string `json:"min_mofubot,omitempty"`
	// Notes 是这一版改了什么，用英文，其他语言写在 NotesLocales 里。
	Notes        string            `json:"notes,omitempty"`
	NotesLocales map[string]string `json:"notes_locales,omitempty"`
	// Date 是发布日期，例如 2026-12-27。
	Date string `json:"date,omitempty"`
	// Beta 表示测试版，由版本号里的连字符判断。
	Beta bool `json:"beta,omitempty"`
	// Blocked 表示现在的 MofuBot 太旧，装不了。
	Blocked bool `json:"blocked,omitempty"`
}

// index 是读到的一个目录。
type index struct {
	at   time.Time
	list []Offer
}

// SourceState 是一个插件目录的读取情况。
type SourceState struct {
	URL   string `json:"url"`
	Error string `json:"error"`
}

// Market 是全部可以安装的插件。
type Market struct {
	Sources []SourceState `json:"sources"`
	Plugins []Offer       `json:"plugins"`
}

var marketClient = &http.Client{Timeout: 5 * time.Minute, Transport: outbound.Transport(nil), CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("跳转次数过多")
	}
	return checkSource(r.URL)
}}

// checkSource 要求加密连接。目录里的校验和只有在目录本身没有被篡改时才有意义。
func checkSource(u *url.URL) error {
	if ip := net.ParseIP(u.Hostname()); u.Scheme == "https" && u.Host != "" || u.Scheme == "http" && ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("%w: 插件目录和安装包需要使用 https:// 地址", ErrInvalid)
}

// SaveSources 更换插件目录的地址。
func (m *Manager) SaveSources(ctx context.Context, list []string) error {
	out := []string{}
	for _, raw := range list {
		raw = strings.TrimSpace(raw)
		if raw == "" || slices.Contains(out, raw) {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil {
			return fmt.Errorf("%w: 地址 %s 不正确", ErrInvalid, raw)
		}
		if err := checkSource(u); err != nil {
			return err
		}
		out = append(out, raw)
	}
	if len(out) > maxSources {
		return fmt.Errorf("%w: 最多 %d 个插件目录", ErrInvalid, maxSources)
	}
	m.mu.Lock()
	clear(m.indexes)
	m.mu.Unlock()
	return m.db.SetSetting(ctx, sourcesKey, out)
}

// Market 列出自带的和各个目录里的插件。某个目录读不到时不影响其他目录。
func (m *Manager) Market(ctx context.Context) (*Market, error) {
	var sources []string
	if err := m.db.Setting(ctx, sourcesKey, &sources); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out := &Market{Sources: make([]SourceState, len(sources)), Plugins: m.bundled()}
	found := make([][]Offer, len(sources))
	var wg sync.WaitGroup
	for i, source := range sources {
		wg.Go(func() {
			out.Sources[i].URL = source
			list, err := m.index(ctx, source)
			if err != nil {
				slog.Warn("读取插件目录失败", "source", source, "error", err)
				out.Sources[i].Error = err.Error()
			}
			found[i] = list
		})
	}
	wg.Wait()
	out.Plugins = append(out.Plugins, slices.Concat(found...)...)
	for i := range out.Plugins {
		o := &out.Plugins[i]
		// 目录是几次读取共用的，不能改到里面。
		o.Versions = slices.Clone(o.Versions)
		for j := range o.Versions {
			o.Versions[j].Blocked = newer(o.Versions[j].MinMofuBot, m.Version)
		}
		if o.Source != Bundled {
			o.Previews = m.previews(mediaMarket, o.Previews)
		}
		o.Release = o.latest(false)
		if v, err := m.Get(o.ID); err == nil {
			o.Installed, o.InstalledFrom = v.Manifest.Version, v.Source
			same := v.Source == o.Source || v.Source == "" ||
				(v.Source == Bundled && v.Manifest.Author == OfficialAuthor && o.Author == OfficialAuthor && m.isOfficialCatalog(o.Source))
			if r := o.latest(v.Settings.Beta); !r.Blocked && newer(r.Version, o.Installed) && same {
				o.Update = r.Version
			}
		}
	}
	return out, nil
}

func (m *Manager) isOfficialCatalog(source string) bool {
	return source == OfficialCatalog || slices.Contains(m.TrustedCatalogs, source)
}

// latest 返回能装的最新一版，beta 表示测试版也算。只有测试版或都装不了时，退而取最新的。
func (o *Offer) latest(beta bool) Release {
	for _, fits := range []func(Release) bool{
		func(r Release) bool { return !r.Blocked && (beta || !r.Beta) },
		func(r Release) bool { return !r.Blocked },
	} {
		if i := slices.IndexFunc(o.Versions, fits); i >= 0 {
			return o.Versions[i]
		}
	}
	return o.Versions[0]
}

// index 读取一个目录，刚读过的直接用。
func (m *Manager) index(ctx context.Context, source string) ([]Offer, error) {
	m.mu.Lock()
	known := m.indexes[source]
	m.mu.Unlock()
	if known.list != nil && time.Since(known.at) < m.MarketAge {
		return known.list, nil
	}
	list, err := readIndex(ctx, source)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.indexes[source] = index{time.Now(), list}
	m.mu.Unlock()
	return list, nil
}

// AutoUpdate 更新打开了自动更新的插件。一个插件更新不了时，继续用原来的版本。
func (m *Manager) AutoUpdate(ctx context.Context) error {
	if !slices.ContainsFunc(m.List(), func(v View) bool { return v.Settings.AutoUpdate }) {
		return nil
	}
	list, err := m.Market(ctx)
	if err != nil {
		return err
	}
	for _, o := range list.Plugins {
		v, err := m.Get(o.ID)
		if err != nil || !v.Settings.AutoUpdate || o.Update == "" || o.Source == Bundled {
			continue
		}
		if _, err := m.installOffer(ctx, o, o.Update, wanted{auto: true}); err != nil {
			slog.Warn("自动更新插件失败，继续使用原来的版本", "plugin", o.ID, "version", o.Update, "error", err)
			continue
		}
		slog.Info("已自动更新插件", "plugin", o.ID, "from", o.Installed, "to", o.Update)
	}
	return nil
}

// InstallOffer 安装 Market 列出的一个插件，已经装了的换成这一版。version 为空时装能装的最新一版。
func (m *Manager) InstallOffer(ctx context.Context, source, id, version string, c Consent) (View, error) {
	o, err := m.offer(ctx, source, id)
	if err != nil {
		return View{}, err
	}
	want := wanted{restore: c.Restore, granted: c.Granted}
	if source == Bundled {
		return m.installBundled(ctx, id, want)
	}
	return m.installOffer(ctx, o, version, want)
}

func (m *Manager) installOffer(ctx context.Context, o Offer, version string, want wanted) (View, error) {
	r, err := o.release(version)
	if err != nil {
		return View{}, err
	}
	archive, err := m.fetchRelease(ctx, r)
	if err != nil {
		return View{}, err
	}
	want.source, want.id, want.version = o.Source, o.ID, r.Version
	return m.install(ctx, want, func(dir string) error { return unpack(archive, dir) })
}

func (m *Manager) installBundled(ctx context.Context, id string, want wanted) (View, error) {
	want.source, want.id = Bundled, id
	return m.install(ctx, want, func(dir string) error { return os.CopyFS(dir, os.DirFS(filepath.Join(m.Bundle, id))) })
}

// UpgradeBundled 把装过的自带插件升级到随这个版本发布的那份，设置和数据保留。
func (m *Manager) UpgradeBundled(ctx context.Context) {
	for _, o := range m.bundled() {
		i, err := m.get(o.ID)
		// 从别处装的同名插件不能换掉。
		if err != nil || !m.sameOrigin(i, i.source, Bundled, o.Author) || !newer(o.Version, i.manifest.Version) {
			continue
		}
		if _, err := m.installBundled(ctx, o.ID, wanted{}); err != nil {
			slog.Warn("升级自带的插件失败，继续使用原来的版本", "plugin", o.ID, "error", err)
			continue
		}
		slog.Info("已升级自带的插件", "plugin", o.ID, "from", i.manifest.Version, "to", o.Version)
	}
}

// bundled 列出自带的插件，每个是 Bundle 下以标识命名的文件夹。
func (m *Manager) bundled() []Offer {
	out := []Offer{}
	if m.Bundle == "" {
		return out
	}
	entries, err := os.ReadDir(m.Bundle)
	if err != nil {
		slog.Warn("读取自带的插件失败", "error", err)
		return out
	}
	for _, e := range entries {
		v, err := readManifest(filepath.Join(m.Bundle, e.Name()))
		if err != nil || v.ID != e.Name() {
			slog.Warn("自带的插件无法读取", "plugin", e.Name(), "error", err)
			continue
		}
		out = append(out, Offer{Source: Bundled, ID: v.ID, Name: v.Name, Description: v.Description, Icon: v.Icon, Locales: v.Locales, Author: v.Author, Homepage: v.Homepage,
			Network: v.Network, Pages: v.Pages, UI: v.UI, Previews: m.previews(mediaBundled+v.ID, v.Previews), Permissions: v.Permissions, Channels: v.Channels, Capabilities: declared(filepath.Join(m.Bundle, v.ID)), Versions: []Release{{Version: v.Version}}, Release: Release{Version: v.Version}})
	}
	return out
}

func cleanChannels(list []string) []string {
	if len(list) == 0 {
		return nil
	}
	var out []string
	for _, raw := range list {
		ch := strings.ToLower(strings.TrimSpace(raw))
		if (ch == "*" || idPattern.MatchString(ch)) && !slices.Contains(out, ch) {
			out = append(out, ch)
		}
	}
	return out
}

func readIndex(ctx context.Context, source string) ([]Offer, error) {
	raw, err := download(ctx, source, maxIndex)
	if err != nil {
		return nil, err
	}
	var in struct {
		Plugins []Offer `json:"plugins"`
	}
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&in); err != nil {
		return nil, errors.New("内容不是插件目录")
	}
	base, err := url.Parse(source)
	if err != nil {
		return nil, err
	}
	out := []Offer{}
	seen := map[string]bool{}
	for _, o := range in.Plugins {
		o.Versions = releases(base, append(o.Versions, o.Release))
		if !idPattern.MatchString(o.ID) || o.Name == "" || len(o.Versions) == 0 || seen[o.ID] {
			slog.Warn("插件目录里有一项不完整", "source", source, "plugin", o.ID)
			continue
		}
		if home, err := url.Parse(o.Homepage); err != nil || home.Scheme != "https" {
			o.Homepage = ""
		}
		o.Channels = cleanChannels(o.Channels)
		o.Previews = absolute(base, o.Previews)
		seen[o.ID], o.Source, o.Installed, o.InstalledFrom, o.Update = true, source, "", "", ""
		out = append(out, o)
	}
	return out, nil
}

// absolute 把预览图的网址补全，不是 https 的不要。
func absolute(base *url.URL, list []plugin.Preview) []plugin.Preview {
	var out []plugin.Preview
	for _, p := range list[:min(len(list), maxPreviews)] {
		if target, err := base.Parse(p.Src); err == nil && checkSource(target) == nil {
			p.Src = "remote:" + target.String()
			out = append(out, p)
		}
	}
	return out
}

// previews 把预览图换成浏览器能取的写法。
func (m *Manager) previews(owner string, list []plugin.Preview) []plugin.Preview {
	out := slices.Clone(list)
	for i := range out {
		out[i].Src = string(m.media.sign(owner, ui.Source(out[i].Src)))
	}
	return out
}

// releases 去掉不完整和重复的版本，从新到旧排好。
func releases(base *url.URL, list []Release) []Release {
	var out []Release
	seen := map[string]bool{}
	for _, r := range list {
		target, err := base.Parse(r.Download)
		if err != nil || checkSource(target) != nil || len(r.SHA256) != sha256.Size*2 || r.Version == "" || seen[r.Version] {
			continue
		}
		seen[r.Version] = true
		r.Download, r.Beta = target.String(), strings.Contains(r.Version, "-")
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b Release) int {
		switch {
		case newer(a.Version, b.Version):
			return -1
		case newer(b.Version, a.Version):
			return 1
		}
		return 0
	})
	return out[:min(len(out), maxVersions)]
}

func download(ctx context.Context, address string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := outbound.Do(marketClient, req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("HTTP " + resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err == nil && int64(len(raw)) > limit {
		err = errors.New("文件太大")
	}
	return raw, err
}
