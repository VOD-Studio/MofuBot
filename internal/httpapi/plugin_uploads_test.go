package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/plugin"
)

func TestPluginUploadStoreChunkedAndIdempotentRetry(t *testing.T) {
	store := newPluginUploadStore()
	payload := bytes.Repeat([]byte("abc123"), 1024)

	id, err := store.create(int64(len(payload)))
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	defer store.remove(id)

	mid := len(payload) / 2
	n, err := store.appendChunk(id, 0, payload[:mid])
	if err != nil || n != int64(mid) {
		t.Fatalf("first chunk failed: n=%d err=%v", n, err)
	}
	// 相同分片重传应幂等成功。
	n, err = store.appendChunk(id, 0, payload[:mid])
	if err != nil || n != int64(mid) {
		t.Fatalf("idempotent retry failed: n=%d err=%v", n, err)
	}
	// 不连续偏移量应拒绝。
	if _, err := store.appendChunk(id, 1, payload[1:10]); err == nil {
		t.Fatal("expected error for non-contiguous offset")
	}
	n, err = store.appendChunk(id, int64(mid), payload[mid:])
	if err != nil || n != int64(len(payload)) {
		t.Fatalf("second chunk failed: n=%d err=%v", n, err)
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

func TestPluginUploadRoutesHTTPFlow(t *testing.T) {
	srv := &Server{
		Deps:    Deps{AdminToken: "secret-admin-token-1234567890"},
		mux:     http.NewServeMux(),
		logins:  newLogins(),
		uploads: newPluginUploadStore(),
	}
	srv.pluginRoutes()
	auth := "Bearer secret-admin-token-1234567890"

	// 1. 创建分片上传会话
	req := httptest.NewRequest(http.MethodPost, "/v1/admin/plugin-uploads", bytes.NewBufferString(`{"size":10}`))
	req.Header.Set("Authorization", auth)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("create upload status = %d body = %s", rr.Code, rr.Body.String())
	}
	var created struct {
		ID        string `json:"id"`
		ChunkSize int64  `json:"chunk_size"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil || created.ID == "" || created.ChunkSize <= 0 {
		t.Fatalf("unexpected create response: %s", rr.Body.String())
	}

	// 2. 分两片顺序上传
	chunks := []struct {
		offset int
		part   string
	}{
		{offset: 0, part: "hello"},
		{offset: 5, part: "world"},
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

	// 3. 验证内容已完整拼接
	got, err := srv.uploads.readArchive(created.ID)
	if err != nil || string(got) != "helloworld" {
		t.Fatalf("assembled bytes = %q err = %v", string(got), err)
	}

	// 4. 删除会话清理暂存文件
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
