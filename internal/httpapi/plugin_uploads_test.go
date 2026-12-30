package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/plugin"
)

type failingReader struct {
	prefix []byte
	done   bool
}

func (f *failingReader) Read(p []byte) (int, error) {
	if !f.done && len(f.prefix) > 0 {
		n := copy(p, f.prefix)
		f.prefix = f.prefix[n:]
		if len(f.prefix) == 0 {
			f.done = true
		}
		return n, nil
	}
	return 0, errors.New("connection reset by peer")
}

func TestPluginUploadStoreConcurrentOutOfOrderAndIdempotentRetry(t *testing.T) {
	store := newPluginUploadStore()
	payload := make([]byte, 10<<20) // 10 MiB 真实大包分片并发组装测试
	for i := range payload {
		payload[i] = byte((i*31 + 17) & 0xff)
	}

	id, err := store.create(int64(len(payload)))
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	defer store.remove(id)

	type chunkSpec struct {
		offset int
		data   []byte
	}
	var chunks []chunkSpec
	for offset := 0; offset < len(payload); offset += pluginUploadChunkSize {
		end := min(offset+pluginUploadChunkSize, len(payload))
		chunks = append(chunks, chunkSpec{offset: offset, data: payload[offset:end]})
	}

	// 逆序 + 并发写入所有分片，并刻意重复写入首片验证幂等性。
	var wg sync.WaitGroup
	errCh := make(chan error, len(chunks)+1)
	for i := len(chunks) - 1; i >= 0; i-- {
		c := chunks[i]
		wg.Go(func() {
			if _, err := store.writeChunk(id, int64(c.offset), c.data); err != nil {
				errCh <- err
			}
		})
	}
	wg.Go(func() {
		if _, err := store.writeChunk(id, 0, chunks[0].data); err != nil {
			errCh <- err
		}
	})
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent writeChunk failed: %v", err)
	}

	received, expected, err := store.status(id)
	if err != nil || received != int64(len(payload)) || expected != int64(len(payload)) {
		t.Fatalf("status = (%d, %d, %v), want (%d, %d, nil)", received, expected, err, len(payload), len(payload))
	}

	got, err := store.readArchive(id)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("assembled archive mismatch: len=%d err=%v", len(got), err)
	}

	// 超大声明在握手阶段立即拒绝。
	if _, err := store.create(plugin.MaxArchive + 1); err == nil {
		t.Fatal("expected error for oversized archive")
	}
}

func TestPluginUploadStoreRejectsGapAndOverflow(t *testing.T) {
	store := newPluginUploadStore()
	id, err := store.create(10)
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	defer store.remove(id)

	// 超出声明大小的分片应立即拒绝。
	if _, err := store.writeChunk(id, 6, []byte("12345")); err == nil {
		t.Fatal("expected error for chunk exceeding expected size")
	}
	// 只上传 [0,4) 和 [6,10)，中间缺洞 [4,6) 时 readArchive 必须拒绝。
	if _, err := store.writeChunk(id, 0, []byte("abcd")); err != nil {
		t.Fatalf("first chunk failed: %v", err)
	}
	if _, err := store.writeChunk(id, 6, []byte("ghij")); err != nil {
		t.Fatalf("last chunk failed: %v", err)
	}
	if _, err := store.readArchive(id); err == nil {
		t.Fatal("expected error for archive with missing gap")
	}
	// 补齐缺洞后应完整可读。
	if _, err := store.writeChunk(id, 4, []byte("ef")); err != nil {
		t.Fatalf("gap chunk failed: %v", err)
	}
	got, err := store.readArchive(id)
	if err != nil || string(got) != "abcdefghij" {
		t.Fatalf("assembled = %q err=%v", string(got), err)
	}
}

func TestPluginUploadRoutesHTTPFlow(t *testing.T) {
	srv := &Server{
		Deps:    Deps{AdminToken: "secret-admin-token-1234567890"},
		mux:     http.NewServeMux(),
		logins:  newLogins(),
		uploads: newPluginUploadStore(),
	}
	srv.pluginRoutes()
	auth := "Bearer secret-admin-token-1234567890"

	// 1. 创建分片上传会话，应返回并发能力声明与 512 KiB 默认分片。
	req := httptest.NewRequest(http.MethodPost, "/v1/admin/plugin-uploads", bytes.NewBufferString(`{"size":10}`))
	req.Header.Set("Authorization", auth)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("create upload status = %d body = %s", rr.Code, rr.Body.String())
	}
	var created struct {
		ID          string `json:"id"`
		ChunkSize   int64  `json:"chunk_size"`
		Parallel    bool   `json:"parallel"`
		Concurrency int    `json:"concurrency"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil || created.ID == "" || created.ChunkSize != pluginUploadChunkSize || !created.Parallel || created.Concurrency < 2 {
		t.Fatalf("unexpected create response: %s", rr.Body.String())
	}

	// 2. 乱序上传两片。
	chunks := []struct {
		offset int
		part   string
	}{
		{offset: 5, part: "world"},
		{offset: 0, part: "hello"},
	}
	for _, chunk := range chunks {
		putReq := httptest.NewRequest(http.MethodPut, "/v1/admin/plugin-uploads/"+created.ID+"?offset="+strconv.Itoa(chunk.offset), bytes.NewBufferString(chunk.part))
		putReq.Header.Set("Authorization", auth)
		putRR := httptest.NewRecorder()
		srv.ServeHTTP(putRR, putReq)
		if putRR.Code != http.StatusOK {
			t.Fatalf("chunk offset %d status = %d body = %s", chunk.offset, putRR.Code, putRR.Body.String())
		}
	}

	// 3. 查询上传进度。
	statusReq := httptest.NewRequest(http.MethodGet, "/v1/admin/plugin-uploads/"+created.ID, nil)
	statusReq.Header.Set("Authorization", auth)
	statusRR := httptest.NewRecorder()
	srv.ServeHTTP(statusRR, statusReq)
	if statusRR.Code != http.StatusOK {
		t.Fatalf("status code = %d body = %s", statusRR.Code, statusRR.Body.String())
	}

	// 4. 读取中断返回 408（可重试），而非误报 413。
	interruptedReq := httptest.NewRequest(http.MethodPut, "/v1/admin/plugin-uploads/"+created.ID+"?offset=0", &failingReader{prefix: []byte("he")})
	interruptedReq.Header.Set("Authorization", auth)
	interruptedRR := httptest.NewRecorder()
	srv.ServeHTTP(interruptedRR, interruptedReq)
	if interruptedRR.Code != http.StatusRequestTimeout {
		t.Fatalf("interrupted upload status = %d body = %s, want 408", interruptedRR.Code, interruptedRR.Body.String())
	}

	// 5. 超大分片返回 413。
	oversizedReq := httptest.NewRequest(http.MethodPut, "/v1/admin/plugin-uploads/"+created.ID+"?offset=0", bytes.NewReader(make([]byte, pluginUploadMaxChunk+1)))
	oversizedReq.Header.Set("Authorization", auth)
	oversizedRR := httptest.NewRecorder()
	srv.ServeHTTP(oversizedRR, oversizedReq)
	if oversizedRR.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized chunk status = %d body = %s, want 413", oversizedRR.Code, oversizedRR.Body.String())
	}

	// 6. 验证内容已完整拼接。
	got, err := srv.uploads.readArchive(created.ID)
	if err != nil || string(got) != "helloworld" {
		t.Fatalf("assembled bytes = %q err = %v", string(got), err)
	}

	// 7. 删除会话清理暂存文件。
	delReq := httptest.NewRequest(http.MethodDelete, "/v1/admin/plugin-uploads/"+created.ID, nil)
	delReq.Header.Set("Authorization", auth)
	delRR := httptest.NewRecorder()
	srv.ServeHTTP(delRR, delReq)
	if delRR.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d", delRR.Code)
	}
	if _, err := srv.uploads.readArchive(created.ID); err == nil {
		t.Fatal("expected staged upload to be removed")
	}
}
