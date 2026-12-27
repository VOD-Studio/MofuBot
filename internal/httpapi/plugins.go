package httpapi

import (
	"context"
	"io"
	"net/http"
	"strings"

	"github.com/VOD-Studio/mofubot/internal/plugin"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

func (s *Server) pluginRoutes() {
	s.admin("GET /v1/admin/plugins", func(w http.ResponseWriter, r *http.Request) {
		respond(w, r, map[string]any{"plugins": s.Plugins.List()}, nil)
	})
	s.admin("POST /v1/admin/plugins", func(w http.ResponseWriter, r *http.Request) {
		archive, err := io.ReadAll(http.MaxBytesReader(w, r.Body, plugin.MaxArchive))
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "安装包过大或上传中断")
			return
		}
		v, err := s.Plugins.Install(r.Context(), archive, r.URL.Query().Get("restore") == "1")
		respond(w, r, v, err)
	})
	save(s, "PUT /v1/admin/plugins/{id}", 256<<10, func(ctx context.Context, r *http.Request, in plugin.Settings) (plugin.View, error) {
		return s.Plugins.Save(ctx, r.PathValue("id"), in)
	})
	s.admin("POST /v1/admin/plugins/{id}/restart", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Plugins.Restart(r.Context(), r.PathValue("id"))
		respond(w, r, v, err)
	})
	s.admin("GET /v1/admin/places/{place}/plugins", func(w http.ResponseWriter, r *http.Request) {
		respond(w, r, map[string]any{"off": s.Plugins.OffAt(r.PathValue("place"))}, nil)
	})
	save(s, "PUT /v1/admin/places/{place}/plugins", 64<<10, func(ctx context.Context, r *http.Request, in struct {
		Plugins []string `json:"plugins"`
		On      bool     `json:"on"`
	}) (map[string]any, error) {
		if err := s.Plugins.TurnAt(ctx, r.PathValue("place"), in.Plugins, in.On); err != nil {
			return nil, err
		}
		s.Platforms.Refresh() // 平台上的命令菜单跟着换
		return map[string]any{"off": s.Plugins.OffAt(r.PathValue("place"))}, nil
	})
	s.admin("GET /v1/admin/market", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Plugins.Market(r.Context())
		respond(w, r, v, err)
	})
	save(s, "PUT /v1/admin/market/sources", 64<<10, func(ctx context.Context, _ *http.Request, in struct {
		Sources []string `json:"sources"`
	}) (*plugin.Market, error) {
		if err := s.Plugins.SaveSources(ctx, in.Sources); err != nil {
			return nil, err
		}
		return s.Plugins.Market(ctx)
	})
	save(s, "POST /v1/admin/market/install", 4<<10, func(ctx context.Context, _ *http.Request, in struct {
		Source string `json:"source"`
		ID     string `json:"id"`
		// Version 为空时装能装的最新一版。
		Version string `json:"version"`
		// Restore 同意换回升级前留的底，丢掉之后的记录。
		Restore bool `json:"restore"`
	}) (plugin.View, error) {
		return s.Plugins.InstallOffer(ctx, in.Source, in.ID, in.Version, in.Restore)
	})
	s.admin("GET /v1/admin/plugins/{id}/pages/{page}", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Plugins.Page(r.Context(), r.PathValue("id"), sdk.PageParams{Page: r.PathValue("page"), Lang: r.URL.Query().Get("lang")})
		respond(w, r, v, err)
	})
	save(s, "POST /v1/admin/plugins/{id}/pages/{page}", 256<<10, func(ctx context.Context, r *http.Request, in sdk.PageParams) (sdk.Page, error) {
		in.Page = r.PathValue("page")
		return s.Plugins.Page(ctx, r.PathValue("id"), in)
	})
	s.screenRoutes(func(pattern string, h func(http.ResponseWriter, *http.Request, sdk.Viewer)) {
		method, path, _ := strings.Cut(pattern, " ")
		s.admin(method+" /v1/admin"+path, func(w http.ResponseWriter, r *http.Request) { h(w, r, sdk.Viewer{Audience: sdk.ForAdmin}) })
	})
	s.remove("DELETE /v1/admin/plugins/{id}", s.Plugins.Remove)
	s.admin("GET /v1/admin/plugins/{id}/logs", func(w http.ResponseWriter, r *http.Request) {
		lines, err := s.Plugins.Logs(r.PathValue("id"))
		respond(w, r, map[string]any{"lines": lines}, err)
	})
}
