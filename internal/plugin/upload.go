package plugin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	// MaxUpload 是界面里上传的一个文件的大小上限。
	MaxUpload = 20 << 20
	// maxUploads 是一个界面里最多传几个还没用上的。
	maxUploads = 20
	keepUpload = 24 * time.Hour
)

func (m *Manager) uploads(id string) string { return filepath.Join(m.data, id, "uploads") }

// Upload 收下界面里选的一个文件，表单提交时按返回的 ID 交给插件。
func (m *Manager) Upload(ctx context.Context, instance string, v plugin.Viewer, name string, body io.Reader) (plugin.Upload, error) {
	m.mu.Lock()
	s := m.screens[instance]
	if s == nil || s.viewer != v {
		m.mu.Unlock()
		return plugin.Upload{}, store.ErrNotFound
	}
	i, _, err := m.visible(s.plugin, s.ui.ID, v)
	allowed := err == nil && slices.Contains(granted(i.manifest, i.settings.Granted), plugin.PermissionUploads)
	full := len(s.files) >= maxUploads
	m.mu.Unlock()
	switch {
	case err != nil:
		return plugin.Upload{}, err
	case !allowed:
		return plugin.Upload{}, refusal("插件没有接收文件的权限")
	case full:
		return plugin.Upload{}, refusal("传的文件太多了，先提交或重新打开")
	}
	dir := m.uploads(s.plugin)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return plugin.Upload{}, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return plugin.Upload{}, err
	}
	defer root.Close()
	sweep(root)
	out := plugin.Upload{ID: store.NewID("file"), Name: plainName(name)}
	file := out.ID + plainExt(out.Name)
	f, err := root.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return plugin.Upload{}, err
	}
	out.Size, err = io.Copy(f, io.LimitReader(body, MaxUpload+1))
	if err = errors.Join(err, f.Close(), ctx.Err()); err == nil && out.Size > MaxUpload {
		err = refusal(fmt.Sprintf("文件最大 %d MB", MaxUpload>>20))
	}
	if err != nil {
		return plugin.Upload{}, errors.Join(err, root.Remove(file))
	}
	out.Path = filepath.Join(dir, file)
	m.mu.Lock()
	s.files = append(s.files, out)
	m.mu.Unlock()
	out.Path = "" // 位置只告诉插件
	return out, nil
}

// uploaded 找出内容里提到的文件，由调用方持有 mu。
func (s *screen) uploaded(given any) (out []plugin.Upload) {
	for _, f := range s.files {
		if mentions(given, f.ID) {
			out = append(out, f)
		}
	}
	return out
}

func mentions(v any, id string) bool {
	switch v := v.(type) {
	case string:
		return v == id
	case []any:
		return slices.ContainsFunc(v, func(v any) bool { return mentions(v, id) })
	case map[string]any:
		for _, v := range v {
			if mentions(v, id) {
				return true
			}
		}
	}
	return false
}

// sweep 删掉一天前传的。
func sweep(root *os.Root) {
	entries, _ := fs.ReadDir(root.FS(), ".")
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > keepUpload {
			_ = root.Remove(e.Name())
		}
	}
}

func plainName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '/' || r == '\\' {
			return -1
		}
		return r
	}, name)
	if runes := []rune(name); len(runes) > 200 {
		name = string(runes[len(runes)-200:])
	}
	return name
}

// plainExt 是文件名的后缀，只留字母和数字，免得影响存放的位置。
func plainExt(name string) string {
	ext := filepath.Ext(name)
	if len(ext) < 2 || len(ext) > 10 || strings.ContainsFunc(ext[1:], func(r rune) bool { return r > unicode.MaxASCII || !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		return ""
	}
	return strings.ToLower(ext)
}
