package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

// keepFetched 是看过的安装包留多久，看完接着装时不用再下载一次。
const keepFetched = 10 * time.Minute

type fetched struct {
	at      time.Time
	archive []byte
}

// Package 说明一个安装包装上以后会怎样，安装前给管理员看。
type Package struct {
	Manifest     plugin.Manifest     `json:"manifest"`
	Capabilities plugin.Capabilities `json:"capabilities"`
	// Size 是安装包的大小，自带的插件是解开以后的大小。
	Size int64 `json:"size"`
	// Installed 是现在装着的那份，没有时为空。
	Installed *plugin.Manifest `json:"installed,omitempty"`
	// Foreign 表示装着的来自别处，换掉会清空配置。
	Foreign bool `json:"foreign,omitempty"`
	// Needs 不为空时表示现在的 MofuBot 太旧，要这个版本以上。
	Needs string `json:"needs,omitempty"`
	// Migrate 是装上时要整理多少条记录，0 表示不用整理。
	Migrate int `json:"migrate,omitempty"`
	// Unreadable 表示它读不了现在保存的数据。Backup 是可以换回的那份留底的时间（毫秒），为 0 时没有，装不了。
	// Lost 是留底之后多出来的记录，换回会丢掉。
	Unreadable bool  `json:"unreadable,omitempty"`
	Backup     int64 `json:"backup,omitempty"`
	Lost       int   `json:"lost,omitempty"`
}

// Inspect 看一个上传的安装包，不安装。
func (m *Manager) Inspect(ctx context.Context, archive []byte) (Package, error) {
	return m.inspect(ctx, wanted{source: Uploaded}, int64(len(archive)), func(dir string) error { return unpack(archive, dir) })
}

// InspectOffer 看 Market 列出的一个版本，version 的意思见 InstallOffer。
func (m *Manager) InspectOffer(ctx context.Context, source, id, version string) (Package, error) {
	o, err := m.offer(ctx, source, id)
	if err != nil {
		return Package{}, err
	}
	want := wanted{source: source, id: id}
	if source == Bundled {
		dir := filepath.Join(m.Bundle, id)
		return m.inspect(ctx, want, sizeOf(dir), func(to string) error { return os.CopyFS(to, os.DirFS(dir)) })
	}
	r, err := o.release(version)
	if err != nil {
		return Package{}, err
	}
	archive, err := m.fetchRelease(ctx, r)
	if err != nil {
		return Package{}, err
	}
	want.version = r.Version
	return m.inspect(ctx, want, int64(len(archive)), func(dir string) error { return unpack(archive, dir) })
}

func (m *Manager) inspect(ctx context.Context, want wanted, size int64, fill func(dir string) error) (Package, error) {
	dir, err := os.MkdirTemp("", "mofubot-plugin-")
	if err != nil {
		return Package{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := fill(dir); err != nil {
		return Package{}, err
	}
	manifest, err := readManifest(dir)
	if err != nil {
		// 要新能力的插件在旧版里读不过去，先说清楚要哪个版本。
		if needs := minimum(dir); newer(needs, m.Version) {
			return Package{Needs: needs, Size: size}, nil
		}
		return Package{}, err
	}
	if err := want.matches(manifest); err != nil {
		return Package{}, err
	}
	out := Package{Manifest: *manifest, Capabilities: declared(dir), Size: size}
	if newer(manifest.MinMofuBot, m.Version) {
		out.Needs = manifest.MinMofuBot
	}
	if old, _ := m.get(manifest.ID); old != nil {
		out.Installed, out.Foreign = old.manifest, !m.sameOrigin(old, old.source, want.source, manifest.Author)
	}
	if !m.Data.Exists(manifest.ID) {
		return out, nil
	}
	stored, err := m.Data.Version(ctx, manifest.ID)
	if err != nil || stored == manifest.DataVersion {
		return out, err
	}
	facts, err := m.Data.Facts(ctx, manifest.ID)
	if err != nil {
		return out, err
	}
	if stored < manifest.DataVersion {
		out.Migrate = facts.Records
		return out, nil
	}
	out.Unreadable = true
	out.Backup, out.Lost, err = m.Data.Behind(ctx, manifest.ID, manifest.DataVersion)
	return out, err
}

// minimum 只读清单里写的最低版本，其他地方不对也能读。
func minimum(dir string) string {
	var m struct {
		MinMofuBot string `json:"min_mofubot"`
	}
	_ = readJSON(filepath.Join(dir, manifestFile), &m)
	return m.MinMofuBot
}

func sizeOf(dir string) (n int64) {
	_ = filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && e.Type().IsRegular() {
			if info, err := e.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

// matches 检查安装包里的是不是要装的那个。
func (w wanted) matches(manifest *plugin.Manifest) error {
	if w.id != "" && manifest.ID != w.id {
		return fmt.Errorf("%w: 安装包里是另一个插件 %s", ErrInvalid, manifest.ID)
	}
	if w.version != "" && manifest.Version != w.version {
		return fmt.Errorf("%w: 安装包里是另一个版本 %s", ErrInvalid, manifest.Version)
	}
	return nil
}

// offer 找到目录里的一个插件。
func (m *Manager) offer(ctx context.Context, source, id string) (Offer, error) {
	list, err := m.Market(ctx)
	if err != nil {
		return Offer{}, err
	}
	i := slices.IndexFunc(list.Plugins, func(o Offer) bool { return o.Source == source && o.ID == id })
	if i < 0 {
		return Offer{}, fmt.Errorf("%w: 这个插件已经不在目录里了", ErrInvalid)
	}
	return list.Plugins[i], nil
}

// release 找到要装的版本，version 为空时是能装的最新一版。
func (o *Offer) release(version string) (Release, error) {
	if version == "" {
		version = o.Version
	}
	i := slices.IndexFunc(o.Versions, func(r Release) bool { return r.Version == version })
	if i < 0 {
		return Release{}, fmt.Errorf("%w: 目录里没有版本 %s", ErrInvalid, version)
	}
	if r := o.Versions[i]; r.Blocked {
		return Release{}, fmt.Errorf("%w: 这个版本需要 MofuBot %s 或更新的版本", ErrInvalid, r.MinMofuBot)
	}
	return o.Versions[i], nil
}

// fetchRelease 下载安装包并核对校验和，刚下载过的直接用。
func (m *Manager) fetchRelease(ctx context.Context, r Release) ([]byte, error) {
	sum := strings.ToLower(r.SHA256)
	m.mu.Lock()
	for key, v := range m.fetched {
		if time.Since(v.at) > keepFetched {
			delete(m.fetched, key)
		}
	}
	known := m.fetched[sum].archive
	m.mu.Unlock()
	if known != nil {
		return known, nil
	}
	archive, err := download(ctx, r.Download, MaxArchive)
	if err != nil {
		return nil, fmt.Errorf("%w: 下载失败：%w", ErrInvalid, err)
	}
	if got := sha256.Sum256(archive); hex.EncodeToString(got[:]) != sum {
		return nil, fmt.Errorf("%w: 安装包与目录里的校验和不符，没有安装", ErrInvalid)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	// 只留最近的一个，安装包可能很大。
	clear(m.fetched)
	m.fetched[sum] = fetched{time.Now(), archive}
	return archive, nil
}

// Setback 是新版没有启动成功、已经换回的记录，管理员看过以后收起。
type Setback struct {
	Version string `json:"version"`
	Reason  string `json:"reason"`
	At      int64  `json:"at"`
}

// Dismiss 收起换回的记录。
func (m *Manager) Dismiss(_ context.Context, id string) error {
	i, err := m.get(id)
	if err != nil {
		return err
	}
	m.mu.Lock()
	i.setback = nil
	m.mu.Unlock()
	return nil
}

// cause 去掉 ErrInvalid 这类开头，只留真正的原因。
func cause(err error) string {
	return strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": ")
}
