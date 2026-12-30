package updater

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/updates"
)

type fakeDocker struct {
	mu           sync.Mutex
	containers   map[string]*containerInspect
	pulled       []string
	connected    []string
	deleted      []string
	failStart    bool
	imageVersion string
}

func startFakeDocker(t *testing.T, fd *fakeDocker) string {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "docker.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fd.mu.Lock()
			defer fd.mu.Unlock()
			switch {
			case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/containers/") && strings.HasSuffix(r.URL.Path, "/json"):
				id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/containers/"), "/json")
				for _, c := range fd.containers {
					if c.ID == id || strings.TrimPrefix(c.Name, "/") == id {
						_ = json.NewEncoder(w).Encode(c)
						return
					}
				}
				w.WriteHeader(http.StatusNotFound)
			case r.Method == http.MethodPost && r.URL.Path == "/images/create":
				fd.pulled = append(fd.pulled, r.URL.Query().Get("fromImage")+":"+r.URL.Query().Get("tag"))
				_, _ = w.Write([]byte("{\"status\":\"Pulling\"}\n{\"status\":\"Complete\"}\n"))
			case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/images/") && strings.HasSuffix(r.URL.Path, "/json"):
				_ = json.NewEncoder(w).Encode(map[string]any{
					"Id": "sha256:newimg",
					"Config": map[string]any{
						"Labels": map[string]string{"org.opencontainers.image.version": fd.imageVersion},
					},
				})
			case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/stop"):
				id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/containers/"), "/stop")
				if c := fd.containers[id]; c != nil {
					c.State.Running = false
				}
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/rename"):
				id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/containers/"), "/rename")
				if c := fd.containers[id]; c != nil {
					c.Name = "/" + r.URL.Query().Get("name")
				}
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodPost && r.URL.Path == "/containers/create":
				var body map[string]any
				_ = json.NewDecoder(r.Body).Decode(&body)
				c := &containerInspect{
					ID:     "newcontainer123456",
					Name:   "/" + r.URL.Query().Get("name"),
					Image:  body["Image"].(string),
					Config: map[string]any{"Image": body["Image"]},
				}
				fd.containers[c.ID] = c
				w.WriteHeader(http.StatusCreated)
				_ = json.NewEncoder(w).Encode(map[string]string{"Id": c.ID})
			case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/networks/") && strings.HasSuffix(r.URL.Path, "/connect"):
				netName := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/networks/"), "/connect")
				fd.connected = append(fd.connected, netName)
				w.WriteHeader(http.StatusOK)
			case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/start"):
				id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/containers/"), "/start")
				if fd.failStart && id == "newcontainer123456" {
					w.WriteHeader(http.StatusInternalServerError)
					_ = json.NewEncoder(w).Encode(map[string]string{"message": "start boom"})
					return
				}
				if c := fd.containers[id]; c != nil {
					c.State.Running = true
					c.State.Status = "running"
				}
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/containers/"):
				id := strings.TrimPrefix(r.URL.Path, "/containers/")
				delete(fd.containers, id)
				fd.deleted = append(fd.deleted, id)
				w.WriteHeader(http.StatusNoContent)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return sock
}

func seedOldContainer() *containerInspect {
	c := &containerInspect{
		ID:    "oldcontainer123456",
		Name:  "/mofubot",
		Image: updates.DefaultImageRepo + ":0.2.31",
		Config: map[string]any{
			"Hostname": "oldcontainer",
			"Image":    updates.DefaultImageRepo + ":0.2.31",
			"Labels":   map[string]any{"org.opencontainers.image.version": "0.2.31"},
		},
		HostConfig: map[string]any{"RestartPolicy": map[string]any{"Name": "always"}},
	}
	c.NetworkSettings.Networks = map[string]networkEndpoint{
		"internal": {Aliases: []string{"mofubot", "oldcontainer"}},
		"proxy":    {Aliases: []string{"mofubot"}},
	}
	c.State.Running = true
	return c
}

func TestUpdaterAuthAndValidation(t *testing.T) {
	srv := New(Config{Token: "0123456789abcdef", ImageRepo: updates.DefaultImageRepo, Container: "mofubot", DockerSock: "/nonexistent"})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/status", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("未带凭据应返回 401，得到 %d", rec.Code)
	}

	// 非法仓库被拒绝。
	body := `{"version":"0.2.32","image":"evil.example/mofubot@sha256:` + strings.Repeat("a", 64) + `","current_version":"0.2.31"}`
	req := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer 0123456789abcdef")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非白名单仓库应返回 400，得到 %d", rec.Code)
	}

	// 降级被拒绝。
	req = httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(`{"version":"0.2.30","current_version":"0.2.31"}`))
	req.Header.Set("Authorization", "Bearer 0123456789abcdef")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("降级应返回 400，得到 %d", rec.Code)
	}
}

func TestUpdaterRecreatesContainerEndToEnd(t *testing.T) {
	fd := &fakeDocker{
		containers:   map[string]*containerInspect{"oldcontainer123456": seedOldContainer()},
		imageVersion: "0.2.32",
	}
	sock := startFakeDocker(t, fd)
	healthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer healthSrv.Close()

	srv := New(Config{
		Token:      "0123456789abcdef",
		DockerSock: sock,
		Container:  "mofubot",
		ImageRepo:  updates.DefaultImageRepo,
		HealthURL:  healthSrv.URL,
	})
	srv.pollInt = 10 * time.Millisecond
	srv.waitFor = 2 * time.Second

	digest := updates.DefaultImageRepo + "@sha256:" + strings.Repeat("a", 64)
	payload, _ := json.Marshal(updates.ApplyRequest{Version: "0.2.32", Image: digest, CurrentVersion: "0.2.31"})
	req := httptest.NewRequest(http.MethodPost, "/update", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer 0123456789abcdef")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("期望 202，得到 %d: %s", rec.Code, rec.Body.String())
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		stReq := httptest.NewRequest(http.MethodGet, "/status", nil)
		stReq.Header.Set("Authorization", "Bearer 0123456789abcdef")
		stRec := httptest.NewRecorder()
		srv.ServeHTTP(stRec, stReq)
		var st updates.UpdaterStatus
		_ = json.NewDecoder(stRec.Body).Decode(&st)
		if st.State == "succeeded" {
			fd.mu.Lock()
			defer fd.mu.Unlock()
			if len(fd.connected) != 1 {
				t.Fatalf("期望额外连接 1 个网络，实际 %v", fd.connected)
			}
			if len(fd.deleted) != 1 || fd.deleted[0] != "oldcontainer123456" {
				t.Fatalf("旧容器应被清理，实际删除 %v", fd.deleted)
			}
			if fd.containers["newcontainer123456"] == nil || fd.containers["newcontainer123456"].Name != "/mofubot" {
				t.Fatalf("新容器状态异常: %+v", fd.containers)
			}
			return
		}
		if st.State == "failed" {
			t.Fatalf("更新意外失败: %+v", st)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("等待更新完成超时")
}

func TestUpdaterRestoresOldContainerWhenStartFails(t *testing.T) {
	fd := &fakeDocker{
		containers:   map[string]*containerInspect{"oldcontainer123456": seedOldContainer()},
		imageVersion: "0.2.32",
		failStart:    true,
	}
	sock := startFakeDocker(t, fd)
	srv := New(Config{
		Token:      "0123456789abcdef",
		DockerSock: sock,
		Container:  "mofubot",
		ImageRepo:  updates.DefaultImageRepo,
	})
	srv.pollInt = 10 * time.Millisecond
	srv.waitFor = time.Second

	if err := srv.applyContainerUpdate(t.Context(), "0.2.32", updates.DefaultImageRepo+":0.2.32"); err == nil {
		t.Fatal("启动失败应返回错误")
	}
	fd.mu.Lock()
	defer fd.mu.Unlock()
	old := fd.containers["oldcontainer123456"]
	if old == nil || old.Name != "/mofubot" || !old.State.Running {
		t.Fatalf("新容器未启动成功时应恢复旧容器: %+v", old)
	}
}

func TestBuildCreatePayloadStripsImageLabelsAndMatchesNetworkMode(t *testing.T) {
	for range 20 {
		old := seedOldContainer()
		old.Config["Labels"] = map[string]any{
			"org.opencontainers.image.version":  "0.2.31",
			"org.opencontainers.image.revision": "deadbeef",
			"com.mofubot.role":                  "server",
			"com.docker.compose.service":        "mofubot",
		}
		old.HostConfig["NetworkMode"] = "proxy"
		old.HostConfig["Binds"] = []any{"mofubot_data:/data:rw"}
		old.HostConfig["Mounts"] = []any{
			map[string]any{"Type": "volume", "Source": "mofubot_data", "Target": "/data"},
			map[string]any{"Type": "tmpfs", "Target": "/tmp"},
		}

		body, extra := buildCreatePayload(old, updates.DefaultImageRepo+":0.2.33")
		labels, _ := body["Labels"].(map[string]any)
		if _, exists := labels["org.opencontainers.image.version"]; exists {
			t.Fatalf("不应沿用旧镜像的 OCI 版本标签: %v", labels)
		}
		if _, exists := labels["org.opencontainers.image.revision"]; exists {
			t.Fatalf("不应沿用旧镜像的 OCI 提交标签: %v", labels)
		}
		if labels["com.mofubot.role"] != "server" || labels["com.docker.compose.service"] != "mofubot" {
			t.Fatalf("应保留业务与编排标签: %v", labels)
		}

		netCfg, _ := body["NetworkingConfig"].(map[string]any)
		endpoints, _ := netCfg["EndpointsConfig"].(map[string]networkEndpoint)
		if _, ok := endpoints["proxy"]; !ok || len(endpoints) != 1 {
			t.Fatalf("主网络应始终匹配 HostConfig.NetworkMode(proxy)，实际 %+v", endpoints)
		}
		if len(extra) != 1 || extra[0].name != "internal" {
			t.Fatalf("附加网络应只有 internal，实际 %+v", extra)
		}
		if len(extra[0].endpoint.Aliases) != 1 || extra[0].endpoint.Aliases[0] != "mofubot" {
			t.Fatalf("应保留服务别名并剥离旧容器短 ID，实际 %+v", extra[0].endpoint.Aliases)
		}

		hc, _ := body["HostConfig"].(map[string]any)
		mounts, _ := hc["Mounts"].([]any)
		if len(mounts) != 1 {
			t.Fatalf("应去除与 Binds 重复的 /data 挂载，实际 %+v", mounts)
		}
	}
}

func TestPullTrackerDockerAndPodmanProgress(t *testing.T) {
	tracker := newPullTracker()
	frames := []pullFrame{
		{ID: "layer-a", Status: "Already exists"},
		{ID: "layer-b", Status: "Downloading", ProgressDetail: &struct {
			Current int64 `json:"current"`
			Total   int64 `json:"total"`
		}{Current: 500, Total: 1000}},
		{ID: "layer-c", Status: "Downloading", ProgressDetail: &struct {
			Current int64 `json:"current"`
			Total   int64 `json:"total"`
		}{Current: 250, Total: 1000}},
	}
	prev := 0
	for _, f := range frames {
		tracker.apply(f)
		pct, _, _, _, _ := tracker.snapshot()
		if pct < prev {
			t.Fatalf("进度不应倒退: %d < %d", pct, prev)
		}
		prev = pct
	}
	pct, cur, total, done, layers := tracker.snapshot()
	if cur != 750 || total != 2000 || done != 1 || layers != 3 {
		t.Fatalf("拉取中途统计异常: pct=%d cur=%d total=%d done=%d/%d", pct, cur, total, done, layers)
	}
	tracker.apply(pullFrame{ID: "layer-b", Status: "Pull complete"})
	tracker.apply(pullFrame{ID: "layer-c", Status: "Pull complete"})
	pct, cur, total, done, layers = tracker.snapshot()
	if pct != 75 || cur != 2000 || total != 2000 || done != 3 || layers != 3 {
		t.Fatalf("全部拉取完成后统计异常: pct=%d cur=%d total=%d done=%d/%d", pct, cur, total, done, layers)
	}

	// Podman 精简流帧也能平滑推进进度。
	podman := newPullTracker()
	for _, line := range []string{"Copying blob abc", "Copying blob def", "Copying config 123", "Writing manifest to image destination"} {
		podman.apply(pullFrame{Stream: line})
	}
	pPct, _, _, _, _ := podman.snapshot()
	if pPct <= 5 || pPct > 75 {
		t.Fatalf("Podman 流进度超出预期区间: %d", pPct)
	}
}

func TestWaitReadyFailsFastWhenContainerExits(t *testing.T) {
	crashed := &containerInspect{ID: "crashed123456", Name: "/mofubot"}
	crashed.State.Running = false
	crashed.State.Status = "exited"
	crashed.State.ExitCode = 1
	fd := &fakeDocker{
		containers: map[string]*containerInspect{"crashed123456": crashed},
	}
	sock := startFakeDocker(t, fd)
	srv := New(Config{
		Token:      "0123456789abcdef",
		DockerSock: sock,
		Container:  "mofubot",
		ImageRepo:  updates.DefaultImageRepo,
	})
	srv.pollInt = 10 * time.Millisecond
	srv.waitFor = 30 * time.Second

	start := time.Now()
	err := srv.waitReady(t.Context(), "0.2.40", "crashed123456")
	if err == nil {
		t.Fatal("已退出的容器应立即失败")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("退出容器未快速失败，耗时 %v", time.Since(start))
	}
}
