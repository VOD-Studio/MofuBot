package httpapi

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/internal/transfer"
)

const (
	backupKey = "last_backup"
	// maxImport 是导入文件的大小上限，表情与图片都在里面。
	maxImport = 512 << 20
)

// status 返回运行情况，供维护页显示。
func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	out := struct {
		Version       string     `json:"version"`
		Build         string     `json:"build"`
		StartedAt     time.Time  `json:"started_at"`
		Bytes         int64      `json:"bytes"`
		BackupAt      *time.Time `json:"backup_at"`
		LatestVersion string     `json:"latest_version,omitempty"`
	}{Version: s.Version, Build: s.Build, StartedAt: s.Started}
	if s.Releases != nil {
		out.LatestVersion = s.Releases.LatestVersion()
	}
	err := filepath.WalkDir(s.DataDir, func(_ string, d fs.DirEntry, err error) error {
		// 数据库的临时文件和插件的数据随时可能消失，只统计还在的。
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		info, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		out.Bytes += info.Size()
		return nil
	})
	if err == nil {
		err = s.Assistant.DB.Setting(r.Context(), backupKey, &out.BackupAt)
	}
	respond(w, r, out, err)
}

// backup 下载数据库、插件与工作区文件的一致快照。加密密钥不放进去，备份泄露时第三方密钥仍然安全。
func (s *Server) backup(w http.ResponseWriter, r *http.Request) {
	dir, err := os.MkdirTemp(s.DataDir, "backup-")
	if err != nil {
		fail(w, r, err)
		return
	}
	defer func() { _ = os.RemoveAll(dir) }()
	database := filepath.Join(dir, "mofubot.db")
	if _, err := s.Assistant.DB.Read.ExecContext(r.Context(), `VACUUM INTO ?`, database); err != nil {
		fail(w, r, err)
		return
	}
	// 数据库正在写入时直接复制文件会得到坏的一份。
	if err := s.Plugins.Data.Copy(r.Context(), filepath.Join(dir, "plugin-store")); err != nil {
		fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="mofubot-`+time.Now().Format("20060102-150405")+`.tar.gz"`)
	if err := s.archive(w, dir); err != nil {
		slog.Error("生成备份失败", "error", err)
		// 已经开始输出，只能中断连接让下载失败，避免留下残缺的备份。
		panic(http.ErrAbortHandler)
	}
	if err := s.Assistant.DB.SetSetting(context.WithoutCancel(r.Context()), backupKey, time.Now().UTC()); err != nil {
		slog.Warn("记录备份时间失败", "error", err)
	}
}

// exportSite 下载一个网站的数据，用来搬到另一套部署。
func (s *Server) exportSite(w http.ResponseWriter, r *http.Request) {
	current, err := s.Sites.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="mofubot-site-`+time.Now().Format("20060102-150405")+`.json.gz"`)
	if err := s.transfer().Export(r.Context(), current.ID, current.Name, w); err != nil {
		slog.Error("导出网站数据失败", "error", err)
		panic(http.ErrAbortHandler)
	}
}

// importSite 合并导出的数据。没有 apply=1 时只返回会新增多少内容，不保存。
func (s *Server) importSite(w http.ResponseWriter, r *http.Request) {
	kinds := transfer.Kinds
	if v := r.URL.Query().Get("kinds"); v != "" {
		kinds = strings.Split(v, ",")
	}
	report, err := s.transfer().Import(r.Context(), r.PathValue("id"), http.MaxBytesReader(w, r.Body, maxImport), kinds, r.URL.Query().Get("apply") == "1")
	switch {
	case errors.Is(err, transfer.ErrInvalid), errors.Is(err, settings.ErrInvalid), errors.Is(err, persona.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	default:
		respond(w, r, report, err)
	}
}

func (s *Server) transfer() *transfer.Service {
	return &transfer.Service{DB: s.Assistant.DB, Sites: s.Sites}
}

// archive 打包 copied 里复制好的数据库，以及数据目录里的其他文件。
func (s *Server) archive(w io.Writer, copied string) error {
	zip := gzip.NewWriter(w)
	out := tar.NewWriter(zip)
	add := func(path, name string) error {
		f, err := os.Open(path) // #nosec G304 -- 路径只来自数据目录
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		info, err := f.Stat()
		if err != nil {
			return err
		}
		h, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		h.Name = filepath.ToSlash(name)
		if err := out.WriteHeader(h); err != nil {
			return err
		}
		// 插件可能正在写自己的数据，只取打开时的长度。
		_, err = io.CopyN(out, f, h.Size)
		return err
	}
	for _, v := range [][2]string{{copied, "mofubot.db"}, {copied, "plugin-store"}, {s.DataDir, "plugins"}, {s.DataDir, "plugin-data"}, {s.DataDir, "files"}} {
		err := filepath.WalkDir(filepath.Join(v[0], v[1]), func(path string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			relative, err := filepath.Rel(v[0], path)
			if err != nil {
				return err
			}
			return add(path, relative)
		})
		if err != nil {
			return err
		}
	}
	return errors.Join(out.Close(), zip.Close())
}
