package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/plugin"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

const maxScreen = 256 << 10

// screenRoutes 登记插件界面的接口。who 从认证过的请求得到看的人，请求里自报的身份一律不看。
//
// 地址里 open 后面是插件和界面的标识，其他的用打开时得到的 instance。
//
// still 重新判断一个人还能不能看，推送的连接会一直开着，隔一会儿就要问一次。为空时不用。
func (s *Server) screenRoutes(handle func(pattern string, h func(http.ResponseWriter, *http.Request, sdk.Viewer)), still func(*http.Request, sdk.Viewer) bool) {
	handle("POST /screens/open/{plugin}/{ui}", func(w http.ResponseWriter, r *http.Request, v sdk.Viewer) {
		var in plugin.Screen
		if !decode(w, r, maxScreen, &in) {
			return
		}
		// 来源只能是发出请求的页面自己，不能让别的网页把应用框进去。
		if origin := r.Header.Get("Origin"); origin != "" && !strings.HasPrefix(in.Base, origin+"/") {
			in.Base = ""
		}
		out, err := s.Plugins.OpenScreen(r.Context(), r.PathValue("plugin"), r.PathValue("ui"), v, in)
		respond(w, r, out, err)
	})
	handle("POST /screens/{instance}/act", func(w http.ResponseWriter, r *http.Request, v sdk.Viewer) {
		var in plugin.Screen
		if !decode(w, r, maxScreen, &in) {
			return
		}
		out, err := s.Plugins.ActScreen(r.Context(), r.PathValue("instance"), v, in)
		respond(w, r, out, err)
	})
	handle("POST /screens/{instance}/call", func(w http.ResponseWriter, r *http.Request, v sdk.Viewer) {
		var in plugin.Call
		if !decode(w, r, maxScreen, &in) {
			return
		}
		out, err := s.Plugins.CallScreen(r.Context(), r.PathValue("instance"), v, in)
		respond(w, r, map[string]any{"result": out}, err)
	})
	handle("POST /screens/{instance}/files", func(w http.ResponseWriter, r *http.Request, v sdk.Viewer) {
		out, err := s.Plugins.Upload(r.Context(), r.PathValue("instance"), v, r.URL.Query().Get("name"), http.MaxBytesReader(w, r.Body, plugin.MaxUpload+1))
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "文件过大")
			return
		}
		respond(w, r, out, err)
	})
	handle("DELETE /screens/{instance}", func(w http.ResponseWriter, r *http.Request, v sdk.Viewer) {
		if err := s.Plugins.CloseScreen(r.PathValue("instance"), v); err != nil {
			fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	handle("GET /screens/{instance}/events", func(w http.ResponseWriter, r *http.Request, v sdk.Viewer) {
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		var (
			mu      sync.Mutex
			started bool
		)
		rc := http.NewResponseController(w)
		write := func(body string) error {
			mu.Lock()
			defer mu.Unlock()
			if !started {
				h := w.Header()
				h.Set("Content-Type", "text/event-stream; charset=utf-8")
				h.Set("Cache-Control", "no-store")
				h.Set("X-Accel-Buffering", "no")
				started = true
			}
			if _, err := w.Write([]byte(body)); err != nil {
				return err
			}
			return rc.Flush()
		}
		var wg sync.WaitGroup
		wg.Go(func() {
			// 没有更新时定期发一行注释，代理才不会断开，浏览器走了也能及时发现。
			tick := time.NewTicker(15 * time.Second)
			defer tick.Stop()
			for n := 1; ; n++ {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
					if n%4 == 0 && still != nil && !still(r, v) {
						cancel()
						return
					}
					if write(": ping\n\n") != nil {
						cancel()
						return
					}
				}
			}
		})
		err := s.Plugins.WatchScreen(ctx, r.PathValue("instance"), v, func() error { return write(": ok\n\n") }, func(e plugin.ScreenEvent) error {
			raw, err := json.Marshal(e)
			if err != nil {
				return err
			}
			return write("data: " + string(raw) + "\n\n")
		})
		cancel()
		wg.Wait()
		if !started {
			fail(w, r, err)
		}
	})
}
