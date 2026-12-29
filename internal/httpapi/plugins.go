package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/internal/pluginstore"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

func (s *Server) pluginRoutes() {
	s.pluginUploadRoutes()
	s.admin("GET /v1/admin/plugins", func(w http.ResponseWriter, r *http.Request) {
		respond(w, r, map[string]any{"plugins": s.Plugins.List()}, nil)
	})
	s.admin("POST /v1/admin/plugins", func(w http.ResponseWriter, r *http.Request) {
		archive, err := io.ReadAll(http.MaxBytesReader(w, r.Body, plugin.MaxArchive))
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "安装包过大或上传中断")
			return
		}
		q := r.URL.Query()
		if q.Get("check") == "1" {
			v, err := s.Plugins.Inspect(r.Context(), archive)
			respond(w, r, v, err)
			return
		}
		c := plugin.Consent{Restore: q.Get("restore") == "1"}
		if q.Has("granted") {
			c.Granted = strings.FieldsFunc(q.Get("granted"), func(r rune) bool { return r == ',' })
			c.Granted = append([]string{}, c.Granted...)
		}
		v, err := s.Plugins.Install(r.Context(), archive, c)
		respond(w, r, v, err)
	})
	s.admin("GET /v1/admin/plugin-shelf", func(w http.ResponseWriter, r *http.Request) {
		respond(w, r, s.Plugins.Shelf(), nil)
	})
	save(s, "PUT /v1/admin/plugin-shelf", 256<<10, func(ctx context.Context, _ *http.Request, in plugin.Shelf) (plugin.Shelf, error) {
		return s.Plugins.Arrange(ctx, in)
	})
	s.remove("DELETE /v1/admin/plugins/{id}/setback", s.Plugins.Dismiss)
	s.admin("GET /v1/admin/plugins/{id}/data", func(w http.ResponseWriter, r *http.Request) {
		if _, err := s.Plugins.Get(r.PathValue("id")); err != nil {
			fail(w, r, err)
			return
		}
		v, err := s.Plugins.Data.Facts(r.Context(), r.PathValue("id"))
		respond(w, r, v, err)
	})
	s.admin("GET /v1/admin/plugins/{id}/data/export", s.exportPlugin)
	// 媒体标签不能带凭据，靠地址里的签名认。
	s.mux.HandleFunc("GET /v1/plugin-media/{owner}/{mac}/{source}", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Plugins.Picture(r.Context(), r.PathValue("owner"), r.PathValue("mac"), r.PathValue("source"))
		w.Header().Set("Cache-Control", "private, max-age=604800")
		if err != nil {
			w.Header().Set("Cache-Control", "no-store")
			writeImage(w, r, v.Data, v.MIME, err)
			return
		}
		if strings.HasPrefix(v.MIME, "audio/") {
			w.Header().Set("Content-Type", v.MIME)
			w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
			http.ServeContent(w, r, "audio", time.Time{}, bytes.NewReader(v.Data))
			return
		}
		writeImage(w, r, v.Data, v.MIME, nil)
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
		plugin.Consent
	}) (plugin.View, error) {
		return s.Plugins.InstallOffer(ctx, in.Source, in.ID, in.Version, in.Consent)
	})
	save(s, "POST /v1/admin/market/check", 4<<10, func(ctx context.Context, _ *http.Request, in struct {
		Source  string `json:"source"`
		ID      string `json:"id"`
		Version string `json:"version"`
	}) (plugin.Package, error) {
		return s.Plugins.InspectOffer(ctx, in.Source, in.ID, in.Version)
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
	}, nil)
	s.remove("DELETE /v1/admin/plugins/{id}", s.Plugins.Remove)
	s.admin("GET /v1/admin/plugins/{id}/logs", func(w http.ResponseWriter, r *http.Request) {
		lines, err := s.Plugins.Logs(r.PathValue("id"))
		respond(w, r, map[string]any{"lines": lines}, err)
	})
	s.admin("GET /v1/admin/plugins/{id}/diagnostics", func(w http.ResponseWriter, r *http.Request) {
		var isDirect func(siteID, roomID string) bool
		if s.Chat != nil {
			ctx := r.Context()
			isDirect = func(siteID, roomID string) bool { return s.Chat.IsDirectRoom(ctx, siteID, roomID) }
		}
		v, err := s.Plugins.Diagnostics(r.Context(), r.PathValue("id"), isDirect)
		respond(w, r, v, err)
	})
}

// exportPlugin 把插件存的数据写成一个 JSON 文件，每行一条。
func (s *Server) exportPlugin(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	v, err := s.Plugins.Get(id)
	if err != nil {
		fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+id+"-"+time.Now().Format("20060102")+`.json"`)
	head, err := json.Marshal(map[string]any{"plugin": id, "version": v.Manifest.Version, "data_version": v.Manifest.DataVersion})
	if err != nil {
		fail(w, r, err)
		return
	}
	out := bufio.NewWriter(w)
	_, _ = out.Write(append(head[:len(head)-1], `,"records":[`...))
	sep := "\n"
	if err := s.Plugins.Data.Export(r.Context(), id, func(v pluginstore.Record) error {
		raw, err := json.Marshal(v)
		if err == nil {
			_, err = out.WriteString(sep + string(raw))
			sep = ",\n"
		}
		return err
	}); err != nil {
		slog.Warn("导出插件的数据中断", "plugin", id, "error", err)
		return // 不写结尾，免得缺了一截的文件看起来是完整的
	}
	_, _ = out.WriteString("\n]}\n")
	_ = out.Flush()
}
