package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/adminlook"
)

// lookRoutes 读写后台的外观，并把它作为样式表提供给页面。
func (s *Server) lookRoutes() {
	s.admin("GET /v1/admin/look", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Look.Get(r.Context())
		respond(w, r, v, err)
	})
	save(s, "PUT /v1/admin/look", 1<<20, func(ctx context.Context, _ *http.Request, in adminlook.Look) (adminlook.Look, error) {
		if err := s.Look.Save(ctx, in); err != nil {
			return in, err
		}
		return s.Look.Get(ctx)
	})
	// 登录页也要用，所以不需要登录。
	s.mux.HandleFunc("GET /admin/look.css", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Look.Get(r.Context())
		if err != nil {
			fail(w, r, err)
			return
		}
		writeCSS(w, r, v.Base+"\n"+v.Style)
	})
	// 插件的应用给网站的用户看，管理员给后台写的 CSS 不带过去。
	s.mux.HandleFunc("GET /admin/base.css", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Look.Get(r.Context())
		if err != nil {
			fail(w, r, err)
			return
		}
		writeCSS(w, r, v.Base)
	})
}

// kitCSS 提供独立前端引用的样式，后台换过外观时接在后面，插件不用改就能跟上。
func (s *Server) kitCSS(w http.ResponseWriter, r *http.Request, files *assets) {
	const name = "admin/kit.css"
	v, err := s.Look.Get(r.Context())
	if err != nil || v.Base == "" || !files.has(name) {
		files.serve(w, r, name)
		return
	}
	writeCSS(w, r, string(files.find(name).data)+"\n"+v.Base)
}

// writeCSS 输出会变的样式表，浏览器里的还是最新时只回 304。
func writeCSS(w http.ResponseWriter, r *http.Request, css string) {
	sum := sha256.Sum256([]byte(css))
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("ETag", `"`+hex.EncodeToString(sum[:16])+`"`)
	http.ServeContent(w, r, "", time.Time{}, strings.NewReader(css))
}
