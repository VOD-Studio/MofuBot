package httpapi

import (
	"bufio"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/VOD-Studio/mofubot/internal/logs"
)

// maxLogs 是一次返回的日志条数，再早的用搜索找，或者下载。
const maxLogs = 500

// recentLogs 返回最近的日志，可以按级别、文字和平台账号筛选。
func (s *Server) recentLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := logs.Filter{Level: q.Get("level"), Text: q.Get("q")}
	if v := q.Get("account"); v != "" {
		f.Key, f.Value = "account", v
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > maxLogs {
		limit = maxLogs
	}
	list, err := s.Logs.Recent(f, limit)
	respond(w, r, map[string]any{"entries": list}, err)
}

// downloadLogs 下载保留的全部日志。
func (s *Server) downloadLogs(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="mofubot-`+time.Now().Format("20060102-150405")+`.log"`)
	out := bufio.NewWriter(w)
	err := s.Logs.Each(func(e logs.Entry) error {
		_, err := fmt.Fprintln(out, e)
		return err
	})
	if err == nil {
		err = out.Flush()
	}
	if err != nil {
		slog.Error("下载日志失败", "error", err)
		panic(http.ErrAbortHandler)
	}
}
