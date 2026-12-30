package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/plugin"
)

const (
	pluginUploadChunkSize   = 512 << 10 // 512 KiB，降低弱网/代理下单片耗时与重传代价，且可完全驻留反代内存缓冲
	pluginUploadMaxChunk    = 4 << 20   // 单分片服务端容忍上限 4 MiB，兼容旧版客户端
	pluginUploadConcurrency = 3         // 建议并发分片数，突破单连接高延迟带宽瓶颈
	pluginUploadTTL         = 15 * time.Minute
	pluginUploadMaxSessions = 16
)

type byteRange struct {
	start int64
	end   int64
}

type stagedUpload struct {
	id        string
	path      string
	expected  int64
	ranges    []byteRange
	received  int64
	updatedAt time.Time
	writeMu   sync.Mutex
	removed   bool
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

func mergeByteRange(ranges []byteRange, add byteRange) ([]byteRange, int64) {
	if add.end <= add.start {
		var total int64
		for _, r := range ranges {
			total += r.end - r.start
		}
		return ranges, total
	}
	merged := append(slices.Clone(ranges), add)
	slices.SortFunc(merged, func(a, b byteRange) int {
		if a.start != b.start {
			if a.start < b.start {
				return -1
			}
			return 1
		}
		if a.end < b.end {
			return -1
		}
		if a.end > b.end {
			return 1
		}
		return 0
	})
	out := merged[:0]
	var total int64
	for _, r := range merged {
		if len(out) == 0 || r.start > out[len(out)-1].end {
			out = append(out, r)
		} else if r.end > out[len(out)-1].end {
			out[len(out)-1].end = r.end
		}
	}
	for _, r := range out {
		total += r.end - r.start
	}
	return out, total
}

func cleanupStaged(items []*stagedUpload) {
	for _, item := range items {
		item.writeMu.Lock()
		item.removed = true
		path := item.path
		item.writeMu.Unlock()
		_ = os.Remove(path)
	}
}

func (u *pluginUploadStore) pruneLocked(now time.Time) []*stagedUpload {
	var expired []*stagedUpload
	for id, item := range u.entries {
		if now.Sub(item.updatedAt) > pluginUploadTTL {
			expired = append(expired, item)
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
		expired = append(expired, u.entries[oldestID])
		delete(u.entries, oldestID)
	}
	return expired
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
	now := u.now()
	expired := u.pruneLocked(now)
	u.entries[id] = &stagedUpload{
		id:        id,
		path:      path,
		expected:  expected,
		updatedAt: now,
	}
	u.mu.Unlock()
	cleanupStaged(expired)
	return id, nil
}

func (u *pluginUploadStore) writeChunk(id string, offset int64, data []byte) (int64, error) {
	if offset < 0 {
		return 0, errors.New("分片偏移量无效")
	}

	u.mu.Lock()
	now := u.now()
	expired := u.pruneLocked(now)
	item, ok := u.entries[id]
	if ok {
		item.updatedAt = now
	}
	u.mu.Unlock()
	cleanupStaged(expired)
	if !ok {
		return 0, os.ErrNotExist
	}

	end := offset + int64(len(data))
	if end < offset || end > plugin.MaxArchive {
		return 0, fmt.Errorf("安装包超过大小上限（最大 %d 字节）", plugin.MaxArchive)
	}

	item.writeMu.Lock()
	defer item.writeMu.Unlock()
	if item.removed {
		return 0, os.ErrNotExist
	}
	if item.expected > 0 && end > item.expected {
		return 0, fmt.Errorf("分片超出声明的安装包大小（期望 %d，收到至 %d）", item.expected, end)
	}
	if len(data) == 0 {
		return item.received, nil
	}

	f, err := os.OpenFile(item.path, os.O_WRONLY, 0o600) // #nosec G304 -- 路径由 CreateTemp 生成并由服务端持有
	if err != nil {
		return 0, err
	}
	_, writeErr := f.WriteAt(data, offset)
	closeErr := f.Close()
	if writeErr != nil {
		return 0, writeErr
	}
	if closeErr != nil {
		return 0, closeErr
	}
	item.ranges, item.received = mergeByteRange(item.ranges, byteRange{start: offset, end: end})

	u.mu.Lock()
	if _, still := u.entries[id]; still {
		item.updatedAt = u.now()
	}
	u.mu.Unlock()
	return item.received, nil
}

func (u *pluginUploadStore) status(id string) (received, expected int64, err error) {
	u.mu.Lock()
	now := u.now()
	expired := u.pruneLocked(now)
	item, ok := u.entries[id]
	if ok {
		item.updatedAt = now
	}
	u.mu.Unlock()
	cleanupStaged(expired)
	if !ok {
		return 0, 0, os.ErrNotExist
	}
	item.writeMu.Lock()
	defer item.writeMu.Unlock()
	if item.removed {
		return 0, 0, os.ErrNotExist
	}
	return item.received, item.expected, nil
}

func (u *pluginUploadStore) readArchive(id string) ([]byte, error) {
	u.mu.Lock()
	now := u.now()
	expired := u.pruneLocked(now)
	item, ok := u.entries[id]
	if ok {
		item.updatedAt = now
	}
	u.mu.Unlock()
	cleanupStaged(expired)
	if !ok {
		return nil, os.ErrNotExist
	}

	item.writeMu.Lock()
	defer item.writeMu.Unlock()
	if item.removed {
		return nil, os.ErrNotExist
	}
	complete := len(item.ranges) == 1 && item.ranges[0].start == 0 && item.ranges[0].end > 0 &&
		(item.expected == 0 || item.ranges[0].end == item.expected)
	if !complete {
		return nil, fmt.Errorf("安装包尚未上传完整（已收 %d / 期望 %d 字节）", item.received, item.expected)
	}
	return os.ReadFile(item.path) // #nosec G304 -- 路径由 CreateTemp 生成并由服务端持有
}

func (u *pluginUploadStore) remove(id string) {
	u.mu.Lock()
	item, ok := u.entries[id]
	if ok {
		delete(u.entries, id)
	}
	u.mu.Unlock()
	if ok {
		cleanupStaged([]*stagedUpload{item})
	}
}

func (s *Server) pluginUploadRoutes() {
	s.admin("POST /v1/admin/plugin-uploads", func(w http.ResponseWriter, r *http.Request) {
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
			"id":          id,
			"chunk_size":  pluginUploadChunkSize,
			"max_size":    plugin.MaxArchive,
			"parallel":    true,
			"concurrency": pluginUploadConcurrency,
		})
	})

	s.admin("GET /v1/admin/plugin-uploads/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.PathValue("id"))
		received, expected, err := s.uploads.status(id)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				writeError(w, http.StatusNotFound, "not_found", "上传会话已过期，请重新选择安装包")
				return
			}
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":       id,
			"received": received,
			"expected": expected,
		})
	})

	s.admin("PUT /v1/admin/plugin-uploads/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.PathValue("id"))
		offsetStr := strings.TrimSpace(r.URL.Query().Get("offset"))
		offset, err := strconv.ParseInt(offsetStr, 10, 64)
		if err != nil || offset < 0 {
			writeError(w, http.StatusBadRequest, "invalid_offset", "缺少有效的分片 offset 参数")
			return
		}
		chunk, err := io.ReadAll(http.MaxBytesReader(w, r.Body, pluginUploadMaxChunk))
		if err != nil {
			if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
				writeError(w, http.StatusRequestEntityTooLarge, "too_large", "单个分片超过大小上限")
				return
			}
			writeError(w, http.StatusRequestTimeout, "upload_interrupted", "分片上传中断，请重试")
			return
		}
		received, err := s.uploads.writeChunk(id, offset, chunk)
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

	s.admin("POST /v1/admin/plugin-uploads/{id}/check", func(w http.ResponseWriter, r *http.Request) {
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

	s.admin("POST /v1/admin/plugin-uploads/{id}/install", func(w http.ResponseWriter, r *http.Request) {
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

	s.admin("DELETE /v1/admin/plugin-uploads/{id}", func(w http.ResponseWriter, r *http.Request) {
		s.uploads.remove(strings.TrimSpace(r.PathValue("id")))
		w.WriteHeader(http.StatusNoContent)
	})
}
