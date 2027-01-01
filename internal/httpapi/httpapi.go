// Package httpapi 提供网站接入接口与后台接口。
package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/adminlook"
	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/broker"
	"github.com/VOD-Studio/mofubot/internal/chat"
	"github.com/VOD-Studio/mofubot/internal/connect"
	"github.com/VOD-Studio/mofubot/internal/cover"
	"github.com/VOD-Studio/mofubot/internal/files"
	"github.com/VOD-Studio/mofubot/internal/journal"
	"github.com/VOD-Studio/mofubot/internal/logs"
	"github.com/VOD-Studio/mofubot/internal/memory"
	"github.com/VOD-Studio/mofubot/internal/platform"
	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/internal/portal"
	"github.com/VOD-Studio/mofubot/internal/reminder"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/songbook"
	"github.com/VOD-Studio/mofubot/internal/sticker"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/internal/updates"
	"github.com/VOD-Studio/mofubot/internal/voice"
	"github.com/VOD-Studio/mofubot/protocol"
)

// Deps 是接口层依赖。
type Deps struct {
	Sites       *site.Service
	Broker      *broker.Broker
	AdminToken  string
	Assistant   *assistant.Assistant
	Plugins     *plugin.Manager
	Memory      *memory.Service
	Stickers    *sticker.Service
	Songs       *songbook.Service
	Covers      *cover.Service
	Voice       *voice.Service
	Chat        *chat.Service
	Connections *connect.Service
	Reminders   *reminder.Service
	Journal     *journal.Service
	Platforms   *platform.Service
	Portal      *portal.Service
	Files       *files.Service
	// Look 是后台自己的外观。
	Look     *adminlook.Service
	Releases *updates.Checker
	// Logs 是保留的运行日志。
	Logs *logs.Keeper
	// DataDir 是需要备份的数据目录。
	DataDir string
	// Version 是当前版本，Build 是构建时的提交，Started 是启动时间。
	Version string
	Build   string
	Started time.Time
	// Assets 是构建好的窗口脚本与后台页面。
	Assets fs.FS
	// TrustProxy 表示请求来自可信的反向代理，可以采用它写入的客户端地址。
	TrustProxy bool
}

// Server 实现全部 HTTP 接口。
type Server struct {
	Deps
	mux     *http.ServeMux
	quota   quota
	logins  *logins
	uploads *pluginUploadStore
}

// New 注册路由。
func New(d Deps) *Server {
	s := &Server{Deps: d, mux: http.NewServeMux(), logins: newLogins(), uploads: newPluginUploadStore()}
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	s.siteRoutes()
	s.loginRoutes()
	s.adminRoutes()
	s.widgetRoutes()
	s.assistantAdminRoutes()
	s.pluginRoutes()
	s.stickerRoutes()
	s.songRoutes()
	s.voiceRoutes()
	s.platformRoutes()
	s.fileRoutes()
	s.portalRoutes()
	s.updateRoutes()
	s.lookRoutes()
	s.assetRoutes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if v := recover(); v != nil {
			if v == http.ErrAbortHandler {
				panic(v)
			}
			slog.Error("请求处理崩溃", "path", r.URL.Path, "panic", v)
			writeError(w, http.StatusInternalServerError, "internal", "服务内部错误")
		}
	}()
	w.Header().Set("X-Content-Type-Options", "nosniff")
	s.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, protocol.ErrorResponse{Error: protocol.Error{Code: code, Message: message}})
}

// fail 把业务错误映射为响应，未知错误只写日志。
func fail(w http.ResponseWriter, r *http.Request, err error) {
	if v, ok := errors.AsType[*http.MaxBytesError](err); ok {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("内容超过 %d 字节", v.Limit))
		return
	}
	if status, code, ok := widgetError(err); ok {
		writeError(w, status, code, err.Error())
		return
	}
	switch {
	case errors.Is(err, errSignedOut):
		writeError(w, http.StatusUnauthorized, "signed_out", err.Error())
	case errors.Is(err, portal.ErrNoAccess):
		writeError(w, http.StatusForbidden, "no_access", err.Error())
	case errors.Is(err, portal.ErrNoRooms):
		writeError(w, http.StatusConflict, "no_rooms", err.Error())
	case errors.Is(err, site.ErrInvalid), errors.Is(err, adminlook.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, site.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, "unauthorized", err.Error())
	case errors.Is(err, store.ErrNotFound), errors.Is(err, broker.ErrUnknownCall):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, broker.ErrOffline):
		writeError(w, http.StatusServiceUnavailable, "site_offline", err.Error())
	case errors.Is(err, broker.ErrTimeout):
		writeError(w, http.StatusGatewayTimeout, "timeout", err.Error())
	case errors.Is(err, context.Canceled):
	default:
		slog.Error("请求失败", "method", r.Method, "path", r.URL.Path, "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "服务内部错误")
	}
}

func decode(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	err := d.Decode(v)
	if err == nil {
		if _, extra := d.Token(); !errors.Is(extra, io.EOF) {
			err = errors.New("请求体包含多余内容")
		}
	}
	if err == nil {
		return true
	}
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("请求体超过 %d 字节", limit))
	} else {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
	}
	return false
}

func bearer(r *http.Request) string {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return token
}

func (s *Server) siteRoutes() {
	handle := func(pattern string, h func(http.ResponseWriter, *http.Request, *site.Site)) {
		s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			current, err := s.Sites.Authenticate(r.Context(), bearer(r))
			if err != nil {
				fail(w, r, err)
				return
			}
			h(w, r, current)
		})
	}
	noContent := func(w http.ResponseWriter, r *http.Request, err error) {
		if err != nil {
			fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}

	handle("PUT /v1/site", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.Hello
		if !decode(w, r, 1<<20, &in) {
			return
		}
		out, err := s.Sites.Hello(r.Context(), current.ID, in)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	handle("PUT /v1/site/documents", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.PushDocuments
		if decode(w, r, 64<<20, &in) {
			noContent(w, r, s.Sites.PushDocuments(r.Context(), current.ID, in.Documents))
		}
	})
	handle("POST /v1/site/documents/delete", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.DeleteDocuments
		if decode(w, r, 4<<20, &in) {
			noContent(w, r, s.Sites.DeleteDocuments(r.Context(), current.ID, in.IDs))
		}
	})
	handle("POST /v1/site/documents/manifest", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.Manifest
		if !decode(w, r, 32<<20, &in) {
			return
		}
		out, err := s.Sites.Reconcile(r.Context(), current.ID, in)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	handle("POST /v1/site/identities/revoke", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.RevokeIdentities
		if decode(w, r, 1<<20, &in) {
			err := s.Sites.RevokeIdentities(r.Context(), current.ID, in.TokenIDs)
			s.Portal.Revoke(current.ID, in.TokenIDs)
			noContent(w, r, err)
		}
	})
	handle("PUT /v1/site/functions", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.RegisterFunctions
		if decode(w, r, 16<<20, &in) {
			noContent(w, r, s.Sites.RegisterFunctions(r.Context(), current.ID, in.Functions))
		}
	})
	handle("PUT /v1/site/releases", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.SetReleases
		if decode(w, r, 4<<20, &in) {
			noContent(w, r, s.Sites.SetReleases(r.Context(), current.ID, in.Releases))
		}
	})
	handle("POST /v1/site/events", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.PollRequest
		if !decode(w, r, 1<<10, &in) {
			return
		}
		limit := in.Max
		if limit <= 0 || limit > 50 {
			limit = 10
		}
		events := s.Broker.Poll(r.Context(), current.ID, time.Duration(in.WaitSeconds)*time.Second, limit)
		writeJSON(w, http.StatusOK, protocol.PollResponse{Events: events})
	})
	handle("POST /v1/site/calls/{id}/result", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.CallResult
		if !decode(w, r, 1<<20, &in) {
			return
		}
		if err := in.Validate(); err != nil {
			fail(w, r, fmt.Errorf("%w: %w", site.ErrInvalid, err))
			return
		}
		noContent(w, r, s.Broker.Finish(current.ID, r.PathValue("id"), in))
	})
	handle("POST /v1/site/songs/{id}/result", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.SongResult
		// 另留出歌名等字段的余量。
		if !decode(w, r, int64(base64.StdEncoding.EncodedLen(protocol.MaxSongAudio))+64<<10, &in) {
			return
		}
		if in.Error == nil {
			if _, err := in.Sound(); err != nil {
				fail(w, r, fmt.Errorf("%w: %w", site.ErrInvalid, err))
				return
			}
		}
		noContent(w, r, s.Broker.FinishSong(current.ID, r.PathValue("id"), in))
	})
	handle("POST /v1/site/grants/{id}/result", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.GrantsResult
		if !decode(w, r, 2<<20, &in) {
			return
		}
		if err := in.Validate(); err != nil {
			fail(w, r, fmt.Errorf("%w: %w", site.ErrInvalid, err))
			return
		}
		noContent(w, r, s.Broker.FinishGrants(current.ID, r.PathValue("id"), in))
	})
	handle("POST /v1/site/rooms/{id}/result", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.RoomResult
		if !decode(w, r, 16<<10, &in) {
			return
		}
		if err := in.Validate(); err != nil {
			fail(w, r, fmt.Errorf("%w: %w", site.ErrInvalid, err))
			return
		}
		noContent(w, r, s.Broker.FinishRoom(current.ID, r.PathValue("id"), in))
	})
	handle("POST /v1/site/chat", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.ChatIncoming
		if !decode(w, r, 64<<20, &in) {
			return
		}
		if strings.HasPrefix(in.Room.ID, chat.ExternalPrefix) {
			fail(w, r, fmt.Errorf("%w: 聊天室编号不能以 %s 开头", chat.ErrInvalid, chat.ExternalPrefix))
			return
		}
		noContent(w, r, s.Chat.Receive(r.Context(), current, in))
	})
	handle("POST /v1/site/links", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.LinksRequest
		if decode(w, r, 4<<10, &in) {
			list, err := s.Platforms.Channels(r.Context(), current, in.UserID)
			respond(w, r, protocol.LinkChannels{Channels: list}, err)
		}
	})
	handle("POST /v1/site/links/start", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.StartLink
		if decode(w, r, 4<<10, &in) {
			out, err := s.Platforms.StartLink(r.Context(), current, in)
			respond(w, r, out, err)
		}
	})
	handle("POST /v1/site/links/remove", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.RemoveLink
		if decode(w, r, 4<<10, &in) {
			noContent(w, r, s.Platforms.RemoveLink(r.Context(), current.ID, in))
		}
	})
	handle("GET /v1/site/chat/policy", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		config, err := s.Assistant.Settings.Get(r.Context(), current.ID)
		if err != nil {
			fail(w, r, err)
			return
		}
		peers := config.Chat.PeerAdminsOnly
		if peers == nil {
			peers = map[string]bool{}
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, protocol.ChatPolicy{Enabled: config.Chat.Enabled, AdminsOnly: config.Chat.AdminsOnly, PeerAdminsOnly: peers})
	})
	handle("POST /v1/site/chat/commands", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.ChatCommandsRequest
		if !decode(w, r, 4<<10, &in) {
			return
		}
		list, err := s.Chat.Commands(r.Context(), current, in)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, protocol.ChatCommands{Commands: list})
	})
	handle("POST /v1/site/chat/stop", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.ChatStop
		if decode(w, r, 4<<10, &in) {
			noContent(w, r, s.Chat.Stop(current.ID, in))
		}
	})
	handle("POST /v1/site/chat/next", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.ChatNext
		if decode(w, r, 4<<10, &in) {
			noContent(w, r, s.Chat.Next(current.ID, in))
		}
	})
	handle("POST /v1/site/chat/approvals/{id}", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.ChatDecision
		if decode(w, r, 4<<10, &in) {
			noContent(w, r, s.Chat.Decide(current.ID, r.PathValue("id"), in))
		}
	})
	handle("POST /v1/site/chat/events", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.ChatEvent
		if !decode(w, r, 64<<10, &in) {
			return
		}
		noContent(w, r, s.Chat.HandleMemberEvent(r.Context(), current, in))
	})
	handle("POST /v1/site/chat/reactions", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.ChatReactionEvent
		if !decode(w, r, 64<<10, &in) {
			return
		}
		noContent(w, r, s.Chat.ReceiveReaction(r.Context(), current, in))
	})
	handle("GET /v1/site/chat/tasks", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		list, err := s.Chat.ListTasks(r.Context(), current.ID, r.URL.Query().Get("user_id"))
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, protocol.ChatTaskList{Tasks: list})
	})
	handle("POST /v1/site/chat/tasks", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		var in protocol.ChatTaskCreate
		if !decode(w, r, 16<<10, &in) {
			return
		}
		task, err := s.Chat.CreateTask(r.Context(), current.ID, in)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, task)
	})
	handle("POST /v1/site/chat/tasks/{id}/toggle", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		userID := strings.TrimSpace(r.URL.Query().Get("user_id"))
		if userID == "" && r.Body != nil && r.ContentLength != 0 {
			var body protocol.ChatTaskUser
			if !decode(w, r, 4<<10, &body) {
				return
			}
			userID = strings.TrimSpace(body.UserID)
		}
		task, err := s.Chat.ToggleTask(r.Context(), current.ID, userID, r.PathValue("id"))
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, task)
	})
	handle("DELETE /v1/site/chat/tasks/{id}", func(w http.ResponseWriter, r *http.Request, current *site.Site) {
		noContent(w, r, s.Chat.DeleteTask(r.Context(), current.ID, r.URL.Query().Get("user_id"), r.PathValue("id")))
	})
}

// assetRoutes 提供窗口脚本与后台页面。
func (s *Server) assetRoutes() {
	files := &assets{files: s.Assets}
	s.mux.HandleFunc("GET /widget.js", func(w http.ResponseWriter, r *http.Request) {
		// 地址固定不变，因此每次都要向服务端确认是否更新。
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
		files.serve(w, r, "widget.js")
	})
	// 只有回答里出现过的网站才有图标。访客的浏览器因此不用直接连接那些网站。
	s.mux.HandleFunc("GET /v1/icons/{host}", func(w http.ResponseWriter, r *http.Request) {
		icon, err := s.Connections.Icon(r.Context(), r.PathValue("host"))
		switch {
		case err == nil:
			w.Header().Set("Cache-Control", "public, max-age=604800")
		case errors.Is(err, store.ErrNotFound):
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		writeImage(w, r, icon.Data, icon.MIME, err)
	})
	// 文件名里带有内容的摘要，内容变了地址也会变。
	for _, at := range []string{"admin", "app"} {
		s.mux.HandleFunc("GET /"+at+"/files/{name...}", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			files.serve(w, r, path.Join("admin/files", path.Clean("/"+r.PathValue("name"))))
		})
	}
	// 插件可以写任何名称，没有这个图标时显示拼图。
	s.mux.HandleFunc("GET /icons/{name}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
		name := path.Join("admin/icons", path.Clean("/"+r.PathValue("name")))
		if !files.has(name) {
			name = "admin/icons/plugin.svg"
		}
		files.serve(w, r, name)
	})
	page := func(w http.ResponseWriter) {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		// default-src 也管着框：插件的前端不能把自己的框换成别的网站。
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: https:; media-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
	}
	// Telegram Web 与已登记的网站分开授权；两种嵌入都不能借这个入口打开后台。
	s.mux.HandleFunc("GET /app/{$}", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var ancestors string
		if q.Get(portal.TelegramQuery) == "1" {
			ancestors = telegramOrigin
		} else if origins := s.siteFrameAncestors(r.Context(), q.Get("site")); len(origins) > 0 {
			ancestors = "'self' " + strings.Join(origins, " ")
		}
		page(w)
		if ancestors != "" {
			w.Header().Del("X-Frame-Options")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: https:; media-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors "+ancestors+"; base-uri 'none'")
		}
		files.serve(w, r, "admin/portal.html")
	})
	s.mux.HandleFunc("GET /plugin-web/{token}/{path...}", s.pluginWeb(files))
	s.mux.HandleFunc("GET /admin/", func(w http.ResponseWriter, r *http.Request) {
		page(w)
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "admin" {
			name = "admin/index.html"
		}
		files.serve(w, r, name)
	})
}

// admin 注册只允许后台管理者访问的接口。
func (s *Server) admin(pattern string, h http.HandlerFunc) {
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if !s.ownsAdminToken(r) && !s.logins.valid(bearer(r), time.Now()) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "后台凭据无效")
			return
		}
		h(w, r)
	})
}

type siteView struct {
	site.Site
	site.Counts
	Online bool `json:"online"`
}

func (s *Server) adminRoutes() {
	s.admin("GET /v1/admin/sites", func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Sites.List(r.Context())
		if err != nil {
			fail(w, r, err)
			return
		}
		out := make([]siteView, len(list))
		for i, v := range list {
			counts, err := s.Sites.Counts(r.Context(), v.ID)
			if err != nil {
				fail(w, r, err)
				return
			}
			out[i] = siteView{Site: v, Counts: counts, Online: s.Broker.Online(v.ID)}
		}
		writeJSON(w, http.StatusOK, map[string]any{"sites": out})
	})
	s.admin("POST /v1/admin/sites", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name string `json:"name"`
		}
		if !decode(w, r, 4<<10, &in) {
			return
		}
		created, key, err := s.Sites.Create(r.Context(), in.Name)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"site": created, "key": key})
	})
	s.admin("PATCH /v1/admin/sites/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Enabled bool `json:"enabled"`
		}
		if !decode(w, r, 4<<10, &in) {
			return
		}
		if err := errors.Join(s.Sites.SetEnabled(r.Context(), r.PathValue("id"), in.Enabled), s.Platforms.Reload(r.Context())); err != nil {
			fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	s.admin("DELETE /v1/admin/sites/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := errors.Join(s.Sites.Delete(r.Context(), r.PathValue("id")), s.Platforms.Reload(r.Context())); err != nil {
			fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	s.admin("POST /v1/admin/sites/{id}/key", func(w http.ResponseWriter, r *http.Request) {
		key, err := s.Sites.RotateKey(r.Context(), r.PathValue("id"))
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"key": key})
	})
	s.admin("GET /v1/admin/sites/{id}/functions", func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Sites.Functions(r.Context(), r.PathValue("id"))
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"functions": list})
	})
	s.grants()
	// 试调用用于接入调试与一致性测试，以访客身份执行。
	s.admin("POST /v1/admin/sites/{id}/calls", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Function  string          `json:"function"`
			Arguments json.RawMessage `json:"arguments"`
			Identity  string          `json:"identity"`
		}
		if !decode(w, r, 1<<20, &in) {
			return
		}
		fn, err := s.Sites.Function(r.Context(), r.PathValue("id"), in.Function)
		if err != nil {
			fail(w, r, err)
			return
		}
		if fn.Target == protocol.TargetPage {
			writeError(w, http.StatusBadRequest, "invalid_request", "页面功能只能在聊天窗口中执行")
			return
		}
		confirmation := make(chan protocol.Confirmation, 1)
		type outcome struct {
			result *protocol.CallResult
			err    error
		}
		done := make(chan outcome, 1)
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		go func() {
			result, err := s.Broker.Do(ctx, broker.Request{
				SiteID: r.PathValue("id"), Function: *fn, Arguments: in.Arguments, Identity: in.Identity, UserID: "admin",
				OnConfirmation: func(c protocol.Confirmation) { confirmation <- c },
			})
			done <- outcome{result, err}
		}()
		select {
		case c := <-confirmation:
			writeJSON(w, http.StatusOK, protocol.CallResult{Status: protocol.ResultConfirmation, Confirmation: &c})
		case o := <-done:
			if o.err != nil {
				fail(w, r, o.err)
				return
			}
			writeJSON(w, http.StatusOK, o.result)
		}
	})
}
