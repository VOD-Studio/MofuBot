package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/plugin"
)

const (
	pluginUploadChunkSize   = 2 << 20 // 2 MiB，兼容常见 8 MiB / 10 MiB 反向代理与 HTTP/2 代理限制
	pluginUploadMaxChunk    = 4 << 20 // 单分片服务端容忍上限 4 MiB
	pluginUploadTTL         = 15 * time.Minute
	pluginUploadMaxSessions = 16
)

type stagedUpload struct {
	id        string
	path      string
	size      int64
	expected  int64
	updatedAt time.Time
}

type pluginUploadStore struct {
	mu      sync.Mutex
	entries map[string]*stagedUpload
	now     func() time.Time
}

func newPluginUploadStore() *pluginUploadStore {
	return &pluginUploadStore{
		entries: map[string]*stagedUpload{},
		now:     time.Now,
	}
}

func (u *pluginUploadStore) pruneLocked(now time.Time) {
	for id, item := range u.entries {
		if now.Sub(item.updatedAt) > pluginUploadTTL {
			_ = os.Remove(item.path)
			delete(u.entries, id)
		}
	}
	for len(u.entries) >= pluginUploadMaxSessions {
		var oldestID string
		var oldestAt time.Time
		for id, item := range u.entries {
			if oldestID == "" || item.updatedAt.Before(oldestAt) {
				oldestID, oldestAt = id, item.updatedAt
			}
		}
		if oldestID == "" {
			break
		}
		_ = os.Remove(u.entries[oldestID].path)
		delete(u.entries, oldestID)
	}
}

func (u *pluginUploadStore) create(expected int64) (string, error) {
	if expected < 0 || expected > plugin.MaxArchive {
		return "", fmt.Errorf("安装包大小超过上限（最大 %d 字节）", plugin.MaxArchive)
	}
	f, err := os.CreateTemp("", "mofubot-plugin-upload-*.zip")
	if err != nil {
		return "", err
	}
	path := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	id := hex.EncodeToString(raw[:])

	u.mu.Lock()
	defer u.mu.Unlock()
	now := u.now()
	u.pruneLocked(now)
	u.entries[id] = &stagedUpload{
		id:        id,
		path:      path,
		expected:  expected,
		updatedAt: now,
	}
	return id, nil
}

func (u *pluginUploadStore) appendChunk(id string, offset int64, data []byte) (int64, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := u.now()
	u.pruneLocked(now)
	item, ok := u.entries[id]
	if !ok {
		return 0, os.ErrNotExist
	}
	if offset < 0 {
		return 0, errors.New("分片偏移量无效")
	}
	// 重试同一分片时幂等返回，避免网络抖动重传失败。
	if offset+int64(len(data)) == item.size && len(data) > 0 {
		item.updatedAt = now
		return item.size, nil
	}
	if offset != item.size {
		return 0, fmt.Errorf("分片偏移量不连续（期望 %d，收到 %d）", item.size, offset)
	}
	if item.size+int64(len(data)) > plugin.MaxArchive {
		return 0, fmt.Errorf("安装包超过大小上限（最大 %d 字节）", plugin.MaxArchive)
	}
	f, err := os.OpenFile(item.path, os.O_WRONLY|os.O_APPEND, 0o600) // #nosec G304 -- 路径由 CreateTemp 生成并由服务端持有
	if err != nil {
		return 0, err
	}
	n, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return 0, writeErr
	}
	if closeErr != nil {
		return 0, closeErr
	}
	item.size += int64(n)
	item.updatedAt = now
	return item.size, nil
}

func (u *pluginUploadStore) readArchive(id string) ([]byte, error) {
	u.mu.Lock()
	now := u.now()
	u.pruneLocked(now)
	item, ok := u.entries[id]
	if !ok {
		u.mu.Unlock()
		return nil, os.ErrNotExist
	}
	path := item.path
	expected := item.expected
	size := item.size
	item.updatedAt = now
	u.mu.Unlock()

	if size == 0 || (expected > 0 && size != expected) {
		return nil, fmt.Errorf("安装包尚未上传完整（已收 %d / 期望 %d 字节）", size, expected)
	}
	return os.ReadFile(path) // #nosec G304 -- 路径由 CreateTemp 生成并由服务端持有
}

func (u *pluginUploadStore) remove(id string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if item, ok := u.entries[id]; ok {
		_ = os.Remove(item.path)
		delete(u.entries, id)
	}
}

func (s *Server) pluginUploadRoutes() {
	s.admin("POST /v1/admin/plugins/uploads", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Size int64 `json:"size"`
		}
		if r.Body != nil && r.ContentLength != 0 {
			if !decode(w, r, 4<<10, &in) {
				return
			}
		}
		id, err := s.uploads.create(in.Size)
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":         id,
			"chunk_size": pluginUploadChunkSize,
			"max_size":   plugin.MaxArchive,
		})
	})

	s.admin("PUT /v1/admin/plugins/uploads/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.PathValue("id"))
		offsetStr := strings.TrimSpace(r.URL.Query().Get("offset"))
		offset, err := strconv.ParseInt(offsetStr, 10, 64)
		if err != nil || offset < 0 {
			writeError(w, http.StatusBadRequest, "invalid_offset", "缺少有效的分片 offset 参数")
			return
		}
		chunk, err := io.ReadAll(http.MaxBytesReader(w, r.Body, pluginUploadMaxChunk))
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "单个分片过大或上传中断")
			return
		}
		received, err := s.uploads.appendChunk(id, offset, chunk)
		if err != nil {
			switch {
			case errors.Is(err, os.ErrNotExist):
				writeError(w, http.StatusNotFound, "not_found", "上传会话已过期，请重新选择安装包")
			case strings.Contains(err.Error(), "上限"):
				writeError(w, http.StatusRequestEntityTooLarge, "too_large", err.Error())
			default:
				writeError(w, http.StatusBadRequest, "invalid_chunk", err.Error())
			}
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"received": received})
	})

	s.admin("POST /v1/admin/plugins/uploads/{id}/check", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.PathValue("id"))
		archive, err := s.uploads.readArchive(id)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				writeError(w, http.StatusNotFound, "not_found", "上传会话已过期，请重新选择安装包")
				return
			}
			writeError(w, http.StatusBadRequest, "incomplete_upload", err.Error())
			return
		}
		v, err := s.Plugins.Inspect(r.Context(), archive)
		respond(w, r, v, err)
	})

	s.admin("POST /v1/admin/plugins/uploads/{id}/install", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.PathValue("id"))
		var consent plugin.Consent
		if r.Body != nil && r.ContentLength != 0 {
			if !decode(w, r, 64<<10, &consent) {
				return
			}
		}
		archive, err := s.uploads.readArchive(id)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				writeError(w, http.StatusNotFound, "not_found", "上传会话已过期，请重新选择安装包")
				return
			}
			writeError(w, http.StatusBadRequest, "incomplete_upload", err.Error())
			return
		}
		v, err := s.Plugins.Install(r.Context(), archive, consent)
		if err == nil {
			s.uploads.remove(id)
		}
		respond(w, r, v, err)
	})

	s.admin("DELETE /v1/admin/plugins/uploads/{id}", func(w http.ResponseWriter, r *http.Request) {
		s.uploads.remove(strings.TrimSpace(r.PathValue("id")))
		w.WriteHeader(http.StatusNoContent)
	})
}
