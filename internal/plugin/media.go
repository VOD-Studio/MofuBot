package plugin

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/outbound"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

const (
	maxPicture = 10 << 20
	// keepPicture 是代取的图片留多久，keepPictures 是一共留多少。
	keepPicture  = 7 * 24 * time.Hour
	keepPictures = 512 << 20
	// maxFetching 是同时代取几张。
	maxFetching = 12
	// 图片在界面里写成 media:插件/签名/来源，签名由 MofuBot 给出，别人不能拿它去取任意网址。
	mediaScheme = "media:"
	// 不属于某个装好的插件的图片：市场里的预览，和还没装的自带插件里的图片。
	mediaMarket  = "market"
	mediaBundled = "bundled:"
)

// Picture 是一张可以交给浏览器的图片。
type Picture struct {
	MIME string
	Data []byte
}

// media 代取插件界面里的图片。
type media struct {
	dir string
	// client 只连接公开的网站，测试时可以换掉。
	client *http.Client
	key    []byte
	slots  chan struct{}

	mu sync.Mutex
	// writes 是上次清理以后存了几张。
	writes int
}

func newMedia(dir string) *media {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return &media{dir: dir, key: key, client: outbound.PublicClient(outbound.Public), slots: make(chan struct{}, maxFetching), writes: 100}
}

func (m *media) mac(owner, source string) string {
	h := hmac.New(sha256.New, m.key)
	_, _ = h.Write([]byte(owner + "\n" + source))
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// sign 把 asset: 和 remote: 换成浏览器能取的写法，其他的不动。
func (m *media) sign(owner string, s ui.Source) ui.Source {
	if !strings.HasPrefix(string(s), "asset:") && !strings.HasPrefix(string(s), "remote:") {
		return s
	}
	return ui.Source(mediaScheme + owner + "/" + m.mac(owner, string(s)) + "/" + base64.RawURLEncoding.EncodeToString([]byte(s)))
}

var pictures = regexp.MustCompile(`!\[[^\]\n]*\]\(\s*((?:asset|remote):[^)\s]+)`)

// signed 把一个界面里的图片都换成签过名的写法，直接改在 v 里。v 是指针。
func (m *media) signed(owner string, v any) { m.walk(owner, reflect.ValueOf(v).Elem()) }

func (m *media) walk(owner string, v reflect.Value) {
	switch v.Type() {
	case reflect.TypeFor[ui.Source]():
		v.SetString(string(m.sign(owner, ui.Source(v.String()))))
		return
	case reflect.TypeFor[ui.Markdown]():
		text := v.FieldByName("Text")
		text.SetString(pictures.ReplaceAllStringFunc(text.String(), func(found string) string {
			i := strings.LastIndex(found, "(") + 1
			return found[:i] + string(m.sign(owner, ui.Source(strings.TrimSpace(found[i:]))))
		}))
		return
	}
	switch v.Kind() {
	case reflect.Interface:
		// 只有节点是接口，表单的值和参数也是 any，它们不看。
		if _, ok := v.Interface().(ui.Node); !ok || v.IsNil() {
			return
		}
		c := reflect.New(v.Elem().Type()).Elem()
		c.Set(v.Elem())
		m.walk(owner, c)
		v.Set(c)
	case reflect.Pointer:
		if !v.IsNil() {
			m.walk(owner, v.Elem())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			m.walk(owner, v.Field(i))
		}
	case reflect.Slice:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return
		}
		for i := range v.Len() {
			m.walk(owner, v.Index(i))
		}
	}
}

// Picture 取一张签过名的图片。签名不对、没有这张或不是图片时返回 store.ErrNotFound。
func (m *Manager) Picture(ctx context.Context, owner, mac, encoded string) (Picture, error) {
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	source := string(raw)
	if err != nil || !hmac.Equal([]byte(mac), []byte(m.media.mac(owner, source))) {
		return Picture{}, store.ErrNotFound
	}
	kind, rest, _ := strings.Cut(source, ":")
	if kind == "remote" {
		return m.media.remote(ctx, rest)
	}
	dir := filepath.Join(m.dir, owner)
	if id, ok := strings.CutPrefix(owner, mediaBundled); ok {
		dir = filepath.Join(m.Bundle, id)
	}
	return asset(dir, rest)
}

// asset 读取安装包的 web 文件夹里的图片，不能读到它以外。
func asset(dir, name string) (Picture, error) {
	root, err := os.OpenRoot(filepath.Join(dir, "web"))
	if err != nil {
		return Picture{}, store.ErrNotFound
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(filepath.FromSlash(path.Clean(name)))
	if err != nil {
		return Picture{}, store.ErrNotFound
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxPicture+1))
	if err != nil || len(data) > maxPicture {
		return Picture{}, store.ErrNotFound
	}
	kind := pictureType(data)
	if kind == "" && strings.EqualFold(path.Ext(name), ".svg") {
		kind = "image/svg+xml"
	}
	if kind == "" {
		return Picture{}, store.ErrNotFound
	}
	return Picture{kind, data}, nil
}

func pictureType(data []byte) string {
	switch kind := http.DetectContentType(data); kind {
	case "image/png", "image/gif", "image/jpeg", "image/webp", "audio/wave", "audio/wav", "audio/mpeg", "audio/ogg", "application/ogg":
		if kind == "application/ogg" {
			return "audio/ogg"
		}
		if kind == "audio/wave" {
			return "audio/wav"
		}
		return kind
	}
	// 标准库认不出 AVIF 和部分常见音频容器，按魔数识别。
	if len(data) > 12 && string(data[4:8]) == "ftyp" {
		brand := string(data[8:12])
		if strings.HasPrefix(brand, "avi") {
			return "image/avif"
		}
		if brand == "M4A " || brand == "M4B " || brand == "isom" || brand == "mp42" {
			return "audio/mp4"
		}
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WAVE" {
		return "audio/wav"
	}
	if len(data) >= 4 && string(data[:4]) == "fLaC" {
		return "audio/flac"
	}
	if len(data) >= 4 && string(data[:4]) == "OggS" {
		return "audio/ogg"
	}
	if len(data) >= 3 && string(data[:3]) == "ID3" {
		return "audio/mpeg"
	}
	if len(data) >= 2 && data[0] == 0xFF && (data[1]&0xE0) == 0xE0 {
		return "audio/mpeg"
	}
	if len(data) >= 4 && bytes.Equal(data[:4], []byte{0x1A, 0x45, 0xDF, 0xA3}) {
		return "audio/webm"
	}
	return ""
}

func (m *media) remote(ctx context.Context, address string) (Picture, error) {
	sum := sha256.Sum256([]byte(address))
	file := filepath.Join(m.dir, hex.EncodeToString(sum[:]))
	read := func(any bool) (Picture, bool) {
		info, err := os.Stat(file)
		if err != nil || !any && time.Since(info.ModTime()) > keepPicture {
			return Picture{}, false
		}
		data, err := os.ReadFile(file) // #nosec G304 -- 文件名是摘要
		return Picture{pictureType(data), data}, err == nil
	}
	if p, ok := read(false); ok {
		return p, nil
	}
	select {
	case m.slots <- struct{}{}:
		defer func() { <-m.slots }()
	case <-ctx.Done():
		return Picture{}, ctx.Err()
	}
	// 排队时可能已经有人取好了。
	if p, ok := read(false); ok {
		return p, nil
	}
	data, err := m.fetch(context.WithoutCancel(ctx), address)
	if err != nil {
		slog.Info("没有取到插件界面里的媒体", "address", address, "error", err)
		if p, ok := read(true); ok {
			return p, nil
		}
		return Picture{}, store.ErrNotFound
	}
	if err := m.save(file, data); err != nil {
		slog.Warn("保存插件界面里的媒体失败", "error", err)
	}
	return Picture{pictureType(data), data}, nil
}

func (m *media) fetch(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "image/avif,image/webp,image/png,image/jpeg,image/gif,audio/mpeg,audio/ogg,audio/wav,audio/mp4,audio/webm,audio/flac")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; MofuBot)")
	resp, err := outbound.Do(m.client, req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("HTTP " + resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPicture+1))
	switch {
	case err != nil:
		return nil, err
	case len(data) > maxPicture:
		return nil, errors.New("媒体太大")
	case pictureType(data) == "":
		return nil, errors.New("不是能播放或显示的媒体")
	}
	return data, nil
}

func (m *media) save(file string, data []byte) error {
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(m.dir, ".new-")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), file)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.writes++; m.writes >= 100 {
		m.writes = 0
		m.prune()
	}
	return nil
}

// prune 删掉过期的，还是太多时从最旧的删起。
func (m *media) prune() {
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		return
	}
	var list []fs.FileInfo
	total := int64(0)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() {
			list, total = append(list, info), total+info.Size()
		}
	}
	slices.SortFunc(list, func(a, b fs.FileInfo) int { return a.ModTime().Compare(b.ModTime()) })
	for _, info := range list {
		if total <= keepPictures && time.Since(info.ModTime()) < keepPicture {
			return
		}
		if os.Remove(filepath.Join(m.dir, info.Name())) == nil {
			total -= info.Size()
		}
	}
}
