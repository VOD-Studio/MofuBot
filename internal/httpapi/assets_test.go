package httpapi

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestOnlyHashedFilesAreCachedForever(t *testing.T) {
	page := &fstest.MapFile{Data: []byte("x")}
	s := &Server{Deps: Deps{Assets: fstest.MapFS{"admin/index.html": page, "admin/files/app-1.js": page}}, mux: http.NewServeMux()}
	s.assetRoutes()
	const forever = "public, max-age=31536000, immutable"
	// 不存在的文件不能缓存，否则升级途中的一次 404 会留到一年后。
	for path, want := range map[string]string{"/admin/": "no-cache", "/admin/files/app-1.js": forever, "/admin/files/app-2.js": "", "/admin/files/": ""} {
		w := httptest.NewRecorder()
		s.mux.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		if got := w.Header().Get("Cache-Control"); got != want {
			t.Errorf("%s 的缓存设置是 %q，期望 %q", path, got, want)
		}
	}
}

func TestAssetsAreCompressedAndRevalidated(t *testing.T) {
	script := strings.Repeat("console.log(1);", 100)
	s := &Server{Deps: Deps{Assets: fstest.MapFS{"widget.js": {Data: []byte(script)}, "admin/files/a.woff2": {Data: []byte(script)}}}, mux: http.NewServeMux()}
	s.assetRoutes()
	get := func(path string, header ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		for i := 0; i < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		w := httptest.NewRecorder()
		s.mux.ServeHTTP(w, r)
		return w
	}

	zipped := get("/widget.js", "Accept-Encoding", "br, gzip")
	if zipped.Header().Get("Content-Encoding") != "gzip" || zipped.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("没有压缩：%v", zipped.Header())
	}
	r, err := gzip.NewReader(zipped.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(r); err != nil || string(got) != script {
		t.Fatalf("解压后内容不对：%v", err)
	}
	for _, accept := range []string{"", "gzip;q=0", "br"} {
		if w := get("/widget.js", "Accept-Encoding", accept); w.Header().Get("Content-Encoding") != "" || w.Body.String() != script {
			t.Errorf("Accept-Encoding 为 %q 时不应压缩", accept)
		}
	}
	if w := get("/admin/files/a.woff2", "Accept-Encoding", "gzip"); w.Header().Get("Content-Encoding") != "" {
		t.Error("字体不需要再压缩")
	}

	plain := get("/widget.js").Header().Get("ETag")
	if etag := zipped.Header().Get("ETag"); etag == "" || etag == plain {
		t.Errorf("压缩前后的内容不同，ETag 也要不同：%s", etag)
	}
	if w := get("/widget.js", "Accept-Encoding", "gzip", "If-None-Match", zipped.Header().Get("ETag")); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("没有变化时应只回 304，得到 %d", w.Code)
	}
}
