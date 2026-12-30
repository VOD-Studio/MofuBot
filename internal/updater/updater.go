// Package updater 提供可选的独立容器更新服务，通过只挂载在辅助容器内的 Docker/Podman socket 平滑重建 MofuBot 容器。
package updater

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/updates"
)

const (
	defaultAddr      = ":8791"
	defaultSocket    = "/var/run/docker.sock"
	defaultContainer = "mofubot"
	defaultRoleLabel = "com.mofubot.role=server"
	minTokenLength   = 16
	maxRequestBody   = 8 << 10
)

// Config 是外部更新器的启动配置。
type Config struct {
	Addr       string
	Token      string
	DockerSock string
	// Container 是要更新的目标容器名；留空时按标签 com.mofubot.role=server 查找唯一容器。
	Container string
	// ImageRepo 是允许拉取的唯一镜像仓库，不能通过请求覆盖。
	ImageRepo string
	// HealthURL 是可选的容器内网健康地址，例如 http://mofubot:8787/healthz。
	HealthURL string
}

// LoadConfig 从环境变量读取外部更新器配置。
func LoadConfig(getenv func(string) string) (Config, error) {
	c := Config{
		Addr:       strings.TrimSpace(getenv("MOFUBOT_UPDATER_ADDR")),
		Token:      strings.TrimSpace(getenv("MOFUBOT_UPDATER_TOKEN")),
		DockerSock: strings.TrimSpace(getenv("MOFUBOT_UPDATER_DOCKER_SOCK")),
		Container:  strings.TrimSpace(getenv("MOFUBOT_UPDATER_CONTAINER")),
		ImageRepo:  strings.TrimRight(strings.TrimSpace(getenv("MOFUBOT_UPDATER_IMAGE_REPO")), "/"),
		HealthURL:  strings.TrimSpace(getenv("MOFUBOT_UPDATER_HEALTH_URL")),
	}
	if c.Addr == "" {
		c.Addr = defaultAddr
	}
	if c.DockerSock == "" {
		c.DockerSock = defaultSocket
	}
	if c.Container == "" {
		c.Container = defaultContainer
	}
	if c.ImageRepo == "" {
		c.ImageRepo = updates.DefaultImageRepo
	}
	if len(c.Token) < minTokenLength {
		return Config{}, errors.New("MOFUBOT_UPDATER_TOKEN 至少 16 个字符")
	}
	return c, nil
}

// Server 提供与 MofuBot 约定的 GET /status 与 POST /update 接口。
type Server struct {
	cfg     Config
	engine  *dockerClient
	health  *http.Client
	mux     *http.ServeMux
	waitFor time.Duration
	pollInt time.Duration

	mu        sync.Mutex
	running   bool
	startedAt *time.Time
	status    updates.UpdaterStatus
}

// New 创建外部更新器服务。
func New(cfg Config) *Server {
	now := time.Now().UTC()
	s := &Server{
		cfg:    cfg,
		engine: newDockerClient(cfg.DockerSock),
		// 容器重建后会换 IP，禁用长连接复用确保每次探测都连接新容器。
		health:  &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}},
		mux:     http.NewServeMux(),
		waitFor: 5 * time.Minute,
		pollInt: time.Second,
		status:  updates.UpdaterStatus{State: "idle", UpdatedAt: &now},
	}
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	s.mux.HandleFunc("GET /status", s.auth(s.handleStatus))
	s.mux.HandleFunc("POST /update", s.auth(s.handleUpdate))
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(tok), []byte(s.cfg.Token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "更新器凭据无效"})
			return
		}
		next(w, r)
	}
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	st := s.status
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	var req updates.ApplyRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	if _, extra := dec.Token(); !errors.Is(extra, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求包含多余内容"})
		return
	}
	req.Version = strings.TrimPrefix(strings.TrimSpace(req.Version), "v")
	req.Image = strings.TrimSpace(req.Image)
	req.CurrentVersion = strings.TrimPrefix(strings.TrimSpace(req.CurrentVersion), "v")
	if !updates.ValidVersion(req.Version) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "版本号格式不正确"})
		return
	}
	if req.CurrentVersion != "" && updates.ValidVersion(req.CurrentVersion) && updates.CompareVersion(req.Version, req.CurrentVersion) <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "只能更新到高于当前的版本；需要回退请从迁移前快照恢复"})
		return
	}
	targetRef := s.cfg.ImageRepo + ":" + req.Version
	if req.Image != "" {
		if !updates.ValidImageDigest(s.cfg.ImageRepo, req.Image) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "该版本的镜像地址不在允许的仓库中"})
			return
		}
		targetRef = req.Image
	}

	s.mu.Lock()
	if s.running {
		st := s.status
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, st)
		return
	}
	now := time.Now().UTC()
	initial := 2
	s.running = true
	s.startedAt = &now
	s.status = updates.UpdaterStatus{
		State:         "updating",
		TargetVersion: req.Version,
		Stage:         "pulling",
		Progress:      &initial,
		StartedAt:     &now,
		Message:       "正在拉取新镜像",
		UpdatedAt:     &now,
	}
	st := s.status
	s.mu.Unlock()

	go s.runUpdate(req.Version, targetRef)
	writeJSON(w, http.StatusAccepted, st)
}

type progressPatch struct {
	state        string
	version      string
	stage        string
	Message      string
	progress     *int
	currentBytes int64
	totalBytes   int64
	layersDone   int
	layersTotal  int
	done         bool
}

func intPtr(v int) *int { return &v }

func (s *Server) setProgress(p progressPatch) {
	now := time.Now().UTC()
	s.mu.Lock()
	next := updates.UpdaterStatus{
		State:         p.state,
		TargetVersion: p.version,
		Stage:         p.stage,
		Progress:      p.progress,
		CurrentBytes:  p.currentBytes,
		TotalBytes:    p.totalBytes,
		LayersDone:    p.layersDone,
		LayersTotal:   p.layersTotal,
		StartedAt:     s.startedAt,
		Message:       p.Message,
		UpdatedAt:     &now,
	}
	s.status = next
	if p.done {
		s.running = false
	}
	s.mu.Unlock()
}

func (s *Server) runUpdate(version, targetRef string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	err := s.applyContainerUpdate(ctx, version, targetRef)
	if err != nil {
		slog.Error("更新 MofuBot 容器失败", "version", version, "image", targetRef, "error", err)
		s.setProgress(progressPatch{
			state:   "failed",
			version: version,
			Message: err.Error(),
			done:    true,
		})
		return
	}
	slog.Info("MofuBot 容器已更新", "version", version, "image", targetRef)
	s.setProgress(progressPatch{
		state:    "succeeded",
		version:  version,
		stage:    "done",
		progress: intPtr(100),
		Message:  fmt.Sprintf("已更新到 %s", version),
		done:     true,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
