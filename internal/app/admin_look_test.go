package app

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestAdminLookIsServedAsStylesheets(t *testing.T) {
	h := newHarness(t)
	get := func(path, etag string) (int, string, string) {
		t.Helper()
		req, _ := http.NewRequestWithContext(t.Context(), "GET", h.url+path, nil)
		req.Header.Set("If-None-Match", etag)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body), res.Header.Get("ETag")
	}
	put := func(body string) int {
		t.Helper()
		req, _ := http.NewRequestWithContext(t.Context(), "PUT", h.url+"/v1/admin/look", bytes.NewReader([]byte(body)))
		req.Header.Set("Authorization", "Bearer "+adminToken)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}

	// 没有换过时也要有，否则每次打开后台都会报一次找不到
	if code, body, _ := get("/admin/look.css", ""); code != http.StatusOK || strings.TrimSpace(body) != "" {
		t.Fatalf("默认的样式表不对：%d %q", code, body)
	}
	if code := put(`{"options":{"tone":50},"css":"a","base":"html:root{--tone:50%}","style":".field{color:red}"}`); code != http.StatusOK {
		t.Fatal(code)
	}
	code, body, etag := get("/admin/look.css", "")
	if code != http.StatusOK || !strings.Contains(body, "--tone:50%") || !strings.Contains(body, ".field") {
		t.Fatalf("没有换上：%d %q", code, body)
	}
	if code, _, _ := get("/admin/look.css", etag); code != http.StatusNotModified {
		t.Fatalf("没有变时应该回 304：%d", code)
	}
	if _, body, _ := get("/admin/base.css", ""); !strings.Contains(body, "--tone:50%") || strings.Contains(body, ".field") {
		t.Fatalf("应用不该带上管理员写的 CSS：%q", body)
	}

	for _, body := range []string{
		`{"options":{},"style":".a{background:url(https://example.com/a.png)}"}`,
		`{"options":{},"base":"@import \"https://example.com/a.css\";"}`,
		`{"options":[]}`,
		`{"options":null}`,
	} {
		if code := put(body); code != http.StatusBadRequest {
			t.Errorf("%s：%d", body, code)
		}
	}
}
