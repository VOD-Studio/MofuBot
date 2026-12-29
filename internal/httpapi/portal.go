package httpapi

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/internal/portal"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

// 看哪一种应用、哪个聊天室。只说明想看什么，是不是真的能看由服务端判断。
const (
	audienceHeader = "X-Mofubot-Audience"
	roomHeader     = "X-Mofubot-Room"
	telegramOrigin = "https://web.telegram.org"
)

// appCode 让聊天窗口用本人的身份打开应用。
func (s *Server) appCode(w http.ResponseWriter, r *http.Request, v *visitor) {
	if v.identity == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "登录后才能使用")
		return
	}
	var in struct {
		Back string `json:"back"`
	}
	if !decode(w, r, 8<<10, &in) {
		return
	}
	// 只能回到网站自己的页面。
	if u, err := url.Parse(in.Back); err != nil || !v.site.AllowsOrigin(u.Scheme+"://"+u.Host) {
		in.Back = v.site.Hello.URL
	}
	writeJSON(w, http.StatusCreated, map[string]string{"code": s.Portal.Code(portal.Person{
		SiteID: v.site.ID, Owner: v.owner, Name: v.identity.Name, Admin: v.identity.Admin, Token: v.identity.TokenID, Back: in.Back,
	})})
}

// viewer 认出请求是谁发来的，看聊天室时每次都核对。
func (s *Server) viewer(r *http.Request) (portal.Person, sdk.Viewer, error) {
	p, ok := s.Portal.Find(bearer(r))
	if !ok {
		return p, sdk.Viewer{}, errSignedOut
	}
	current, err := s.Sites.Get(r.Context(), p.SiteID)
	switch {
	case err != nil:
		return p, sdk.Viewer{}, err
	case !current.Enabled:
		return p, sdk.Viewer{}, errForbidden
	}
	audience := cmp.Or(r.Header.Get(audienceHeader), sdk.ForUser)
	if p.RoomID != "" && audience != sdk.ForRoom {
		return p, sdk.Viewer{}, errForbidden
	}
	switch audience {
	case sdk.ForUser, sdk.ForSite:
		return p, p.Viewer(audience), nil
	case sdk.ForRoom:
		id, err := url.PathUnescape(r.Header.Get(roomHeader))
		if err != nil || id == "" {
			return p, sdk.Viewer{}, portal.ErrNoAccess
		}
		room, err := s.Portal.Room(r.Context(), p, id)
		return p, p.In(room), err
	}
	return p, sdk.Viewer{}, errForbidden
}

var errSignedOut = errors.New("登录已经过期，从网站或聊天里重新打开")

func (s *Server) portalRoutes() {
	s.mux.HandleFunc("POST /v1/app/session", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Code string `json:"code"`
		}
		if !decode(w, r, 1<<10, &in) {
			return
		}
		token, ok := s.Portal.Exchange(in.Code)
		if !ok {
			writeError(w, http.StatusUnauthorized, "invalid_code", "这个链接用过了，或者过期了")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusCreated, map[string]string{"token": token})
	})
	s.mux.HandleFunc("DELETE /v1/app/session", func(w http.ResponseWriter, r *http.Request) {
		s.Portal.End(bearer(r))
		w.WriteHeader(http.StatusNoContent)
	})
	handle := func(pattern string, h func(http.ResponseWriter, *http.Request, portal.Person, sdk.Viewer)) {
		method, rest, _ := strings.Cut(pattern, " ")
		s.mux.HandleFunc(method+" /v1/app"+rest, func(w http.ResponseWriter, r *http.Request) {
			p, v, err := s.viewer(r)
			if err != nil {
				fail(w, r, err)
				return
			}
			h(w, r, p, v)
		})
	}
	// 应用的外壳要显示的：谁在看、哪个机器人、还有哪些应用。
	handle("GET /me", func(w http.ResponseWriter, r *http.Request, p portal.Person, v sdk.Viewer) {
		current, err := s.Sites.Get(r.Context(), p.SiteID)
		if err != nil {
			fail(w, r, err)
			return
		}
		robot, err := s.Chat.Persona(r.Context(), p.SiteID, v.RoomID)
		if err != nil {
			fail(w, r, err)
			return
		}
		seen := []sdk.Viewer{}
		if p.RoomID == "" {
			seen = append(seen, p.Viewer(sdk.ForUser), p.Viewer(sdk.ForSite))
		}
		out := map[string]any{
			"user": map[string]string{"name": p.Name}, "robot": map[string]string{"name": robot.Name, "avatar": robot.Avatar},
			"site": map[string]any{"id": current.ID, "name": current.Title(), "url": current.Hello.URL, "origins": s.siteFrameAncestors(r.Context(), current.ID)},
			"back": p.Back,
		}
		if v.Audience == sdk.ForRoom {
			out["room"] = map[string]any{"id": v.RoomID, "name": v.RoomName, "manage": v.Manage}
			seen = append(seen, v)
		}
		entries := []plugin.Entry{}
		for _, v := range seen {
			entries = append(entries, slices.DeleteFunc(s.Plugins.Entries(v), func(e plugin.Entry) bool { return e.At != sdk.AtApp })...)
		}
		out["apps"] = entries
		writeJSON(w, http.StatusOK, out)
	})
	s.screenRoutes(func(pattern string, h func(http.ResponseWriter, *http.Request, sdk.Viewer)) {
		handle(pattern, func(w http.ResponseWriter, r *http.Request, _ portal.Person, v sdk.Viewer) { h(w, r, v) })
	}, func(r *http.Request, v sdk.Viewer) bool {
		_, now, err := s.viewer(r)
		return err == nil && now == v
	})
}

// kit 是独立前端可以直接引用的脚本和样式。网页放在哪一层都能写成 ./mofubot/app.css，所以每一层都有这个文件夹。
const kit = "mofubot/"

// siteFrameAncestors 返回允许嵌入应用页面的站点来源列表，已剔除格式非法、通配符或包含指令字符的值。
func (s *Server) siteFrameAncestors(ctx context.Context, siteID string) []string {
	if siteID == "" || s.Sites == nil {
		return nil
	}
	current, err := s.Sites.Get(ctx, siteID)
	if err != nil || !current.Enabled {
		return nil
	}
	var out []string
	for _, raw := range current.Hello.Origins {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			continue
		}
		origin := u.Scheme + "://" + u.Host
		if strings.ContainsAny(origin, " \t\r\n;,*") {
			continue
		}
		if !slices.Contains(out, origin) {
			out = append(out, origin)
		}
	}
	return out
}

// pluginWeb 提供独立前端的文件。响应头让它们只能在隔离的框里运行，直接打开也一样。
func (s *Server) pluginWeb(files *assets) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, name := r.PathValue("token"), r.PathValue("path")
		_, base, siteID, err := s.Plugins.WebBase(token)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		own := base + "plugin-web/" + token + "/"
		origin, err := url.Parse(base)
		if err != nil || origin.Host == "" {
			http.NotFound(w, r)
			return
		}
		ancestors := []string{origin.Scheme + "://" + origin.Host}
		if r.URL.Query().Get(portal.TelegramQuery) == "1" {
			ancestors = append(ancestors, telegramOrigin)
		} else {
			for _, allowed := range s.siteFrameAncestors(r.Context(), siteID) {
				if !slices.Contains(ancestors, allowed) {
					ancestors = append(ancestors, allowed)
				}
			}
		}
		h := w.Header()
		h.Set("Content-Security-Policy", strings.Join([]string{
			"sandbox allow-scripts allow-forms allow-downloads", "default-src 'none'",
			"script-src " + own + " 'wasm-unsafe-eval'", "worker-src blob:", "style-src " + own + " 'unsafe-inline'", "font-src " + own + " data:",
			"img-src " + own + " " + base + "v1/plugin-media/ data: blob:", "media-src " + own + " " + base + "v1/plugin-media/ data: blob:",
			"connect-src 'none'", "form-action 'none'", "base-uri 'none'", "frame-ancestors " + strings.Join(ancestors, " "),
		}, "; "))
		h.Set("Referrer-Policy", "no-referrer")
		// 隔离以后来源是空的，读取自己的模块和字体也算跨站。
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Cache-Control", "no-cache")
		if at := strings.LastIndex("/"+name, "/"+kit); at >= 0 {
			rest := name[at+len(kit):]
			switch {
			case rest == "app.js":
				files.serve(w, r, "admin/kit.js")
			case rest == "app.css":
				s.kitCSS(w, r, files)
			case strings.HasPrefix(rest, "files/"):
				files.serve(w, r, path.Join("admin", path.Clean("/"+rest)))
			default:
				http.NotFound(w, r)
			}
			return
		}
		f, err := s.Plugins.Web(token, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer func() { _ = f.Close() }()
		info, err := f.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, path.Base(name), info.ModTime(), f)
	}
}
