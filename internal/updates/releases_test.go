package updates

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompareVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.2.31", "0.2.30", 1},
		{"0.2.31", "0.2.31", 0},
		{"0.2.30", "0.2.31", -1},
		{"0.3.0", "0.3.0-beta.1", 1},
		{"0.3.0-beta.10", "0.3.0-beta.2", 1},
		{"0.3.0-rc.1", "0.3.0-beta.9", 1},
		{"1.0.0", "0.99.99", 1},
		{"v0.2.32", "0.2.31", 1},
	}
	for _, tc := range cases {
		if got := CompareVersion(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersion(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckerFetchesGitHubFeedAndCaches(t *testing.T) {
	digest32 := "sha256:" + strings.Repeat("a", 64)
	digest31 := "sha256:" + strings.Repeat("b", 64)
	digestBeta := "sha256:" + strings.Repeat("c", 64)
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{
				"tag_name":     "v0.3.0-beta.1",
				"html_url":     "https://github.com/VOD-Studio/MofuBot/releases/tag/v0.3.0-beta.1",
				"published_at": "2026-12-28T01:00:00Z",
				"prerelease":   true,
				"body":         "### 新增\n\n- 尝鲜功能\n\n### 镜像\n\n`ghcr.io/vod-studio/mofubot:0.3.0-beta.1`，摘要 `" + digestBeta + "`",
			},
			{
				"tag_name":     "v0.2.32",
				"html_url":     "https://github.com/VOD-Studio/MofuBot/releases/tag/v0.2.32",
				"published_at": "2026-12-27T12:00:00Z",
				"body":         "### 升级提醒\n\n- 升级前请保留 secret-key。\n\n### 新增\n\n- 后台检查更新\n\n### 镜像\n\n`ghcr.io/vod-studio/mofubot:0.2.32`，摘要 `" + digest32 + "`",
			},
			{
				"tag_name":     "v0.2.31",
				"html_url":     "https://github.com/VOD-Studio/MofuBot/releases/tag/v0.2.31",
				"published_at": "2026-12-26T12:00:00Z",
				"body":         "### 修复\n\n- 修了一个小问题\n\n### 镜像\n\n`ghcr.io/vod-studio/mofubot:0.2.31`，摘要 `" + digest31 + "`",
			},
			{
				"tag_name": "v0.2.99",
				"draft":    true,
				"body":     "草稿不应出现",
			},
		})
	}))
	defer srv.Close()

	dir := t.TempDir()
	c := &Checker{Current: "0.2.31", DataDir: dir, ReleasesURL: srv.URL, Client: srv.Client()}
	ov := c.Overview(t.Context(), false)
	if ov.Latest != "0.2.32" {
		t.Fatalf("Latest = %q, want 0.2.32", ov.Latest)
	}
	if len(ov.Releases) != 3 {
		t.Fatalf("期望 3 条版本，得到 %d", len(ov.Releases))
	}
	if ov.Releases[0].Version != "0.3.0-beta.1" || !ov.Releases[0].Prerelease || ov.Releases[0].Relation != "newer" {
		t.Fatalf("首条测试版异常: %+v", ov.Releases[0])
	}
	r32 := ov.Releases[1]
	if r32.Version != "0.2.32" || r32.Image != DefaultImageRepo+"@"+digest32 || len(r32.Notices) != 1 {
		t.Fatalf("0.2.32 解析异常: %+v", r32)
	}
	if ov.Releases[2].Relation != "current" {
		t.Fatalf("0.2.31 应为 current: %+v", ov.Releases[2])
	}
	// 命中缓存不再发请求。
	_ = c.Overview(t.Context(), false)
	if hits != 1 {
		t.Fatalf("期望命中缓存只请求 1 次，实际 %d", hits)
	}

	// 新实例从磁盘载入缓存，无需发网络请求。
	c2 := &Checker{Current: "0.2.31", DataDir: dir, ReleasesURL: ""}
	c2.Open()
	if got := c2.LatestVersion(); got != "0.2.32" {
		t.Fatalf("磁盘缓存恢复失败: LatestVersion=%q", got)
	}
}

func TestCheckerBacksOffAfterFailedCheck(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer srv.Close()

	c := &Checker{Current: "0.2.31", DataDir: t.TempDir(), ReleasesURL: srv.URL, Client: srv.Client()}
	if ov := c.Overview(t.Context(), false); ov.CheckError == "" {
		t.Fatal("发布源失败时应记录检查错误")
	}
	// 失败后的普通打开不应立即重试，避免每次都等满请求超时。
	_ = c.Overview(t.Context(), false)
	if hits != 1 {
		t.Fatalf("失败后普通检查应退避，实际请求 %d 次", hits)
	}
	// 手动检查只受较短的间隔限制。
	c.mu.Lock()
	c.lastAttempt = c.lastAttempt.Add(-releaseForceLimit)
	c.mu.Unlock()
	_ = c.Overview(t.Context(), true)
	if hits != 2 {
		t.Fatalf("手动检查应绕过普通退避，实际请求 %d 次", hits)
	}
}

func TestCheckerApplyValidationAndUpdaterProtocol(t *testing.T) {
	digest32 := "sha256:" + strings.Repeat("d", 64)
	feedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"releases": []map[string]any{
				{"version": "0.2.32", "date": "2026-12-28", "digest": digest32},
				{"version": "0.2.30", "date": "2026-12-25", "digest": "sha256:" + strings.Repeat("e", 64)},
			},
		})
	}))
	defer feedSrv.Close()

	var gotReq ApplyRequest
	var gotAuth string
	busy := false
	updSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/status":
			_ = json.NewEncoder(w).Encode(UpdaterStatus{State: "idle"})
		case "/update":
			if busy {
				w.WriteHeader(http.StatusConflict)
				return
			}
			_ = json.NewDecoder(r.Body).Decode(&gotReq)
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(UpdaterStatus{State: "updating", TargetVersion: gotReq.Version, Message: "开始更新"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer updSrv.Close()

	c := &Checker{
		Current:      "0.2.31",
		DataDir:      t.TempDir(),
		ReleasesURL:  feedSrv.URL,
		UpdaterURL:   updSrv.URL,
		UpdaterToken: "top-secret-token",
		Client:       feedSrv.Client(),
	}
	if _, err := c.Refresh(t.Context(), true); err != nil {
		t.Fatalf("刷新失败: %v", err)
	}

	// 禁止降级。
	if _, err := c.Apply(t.Context(), "0.2.30"); !errors.Is(err, ErrInvalidTarget) {
		t.Fatalf("降级应返回 ErrInvalidTarget，得到 %v", err)
	}
	// 禁止同版本。
	if _, err := c.Apply(t.Context(), "0.2.31"); !errors.Is(err, ErrInvalidTarget) {
		t.Fatalf("同版本应返回 ErrInvalidTarget，得到 %v", err)
	}
	// 禁止不在发布列表中的版本。
	if _, err := c.Apply(t.Context(), "9.9.9"); !errors.Is(err, ErrInvalidTarget) {
		t.Fatalf("未知版本应返回 ErrInvalidTarget，得到 %v", err)
	}

	// 合法升级。
	st, err := c.Apply(t.Context(), "0.2.32")
	if err != nil {
		t.Fatalf("升级请求失败: %v", err)
	}
	if st.State != "updating" || st.TargetVersion != "0.2.32" {
		t.Fatalf("返回状态异常: %+v", st)
	}
	if gotAuth != "Bearer top-secret-token" || gotReq.Image != DefaultImageRepo+"@"+digest32 || gotReq.CurrentVersion != "0.2.31" {
		t.Fatalf("更新器收到参数异常: auth=%q req=%+v", gotAuth, gotReq)
	}

	// 并发忙时返回 ErrUpdateBusy。
	busy = true
	if _, err := c.Apply(t.Context(), "0.2.32"); !errors.Is(err, ErrUpdateBusy) {
		t.Fatalf("忙时应返回 ErrUpdateBusy，得到 %v", err)
	}
}

func TestExtractImageRef(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	want := DefaultImageRepo + "@" + digest

	cases := []struct {
		name string
		body string
		repo string
		want string
	}{
		{
			name: "发版说明行内摘要",
			body: "`ghcr.io/vod-studio/mofubot:0.2.33`，摘要 `" + digest + "`",
			repo: DefaultImageRepo,
			want: want,
		},
		{
			name: "独立镜像摘要引用",
			body: "镜像：`ghcr.io/vod-studio/mofubot@" + digest + "`",
			repo: DefaultImageRepo,
			want: want,
		},
		{
			name: "拒绝仿冒主机前缀",
			body: "镜像：evil.ghcr.io/vod-studio/mofubot@" + digest,
			repo: DefaultImageRepo,
			want: "",
		},
		{
			name: "拒绝过长摘要后缀",
			body: "镜像：ghcr.io/vod-studio/mofubot@" + digest + "deadbeef",
			repo: DefaultImageRepo,
			want: "",
		},
		{
			name: "支持自定义仓库镜像源",
			body: "`registry.example/mofubot:0.2.33`，摘要 `" + digest + "`",
			repo: "registry.example/mofubot",
			want: "registry.example/mofubot@" + digest,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractImageRef(tc.body, tc.repo); got != tc.want {
				t.Fatalf("extractImageRef = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestReconcileUpdaterStatus(t *testing.T) {
	stale := &UpdaterStatus{State: "failed", TargetVersion: "0.2.39", Message: "等待新容器就绪超时"}
	reconcileUpdaterStatus("0.2.39", stale)
	if stale.State != "succeeded" || stale.Stage != "done" || stale.Progress == nil || *stale.Progress != 100 {
		t.Fatalf("目标版本已运行时应校准为成功，实际 %+v", stale)
	}

	realFail := &UpdaterStatus{State: "failed", TargetVersion: "0.2.40", Message: "拉取镜像失败"}
	reconcileUpdaterStatus("0.2.39", realFail)
	if realFail.State != "failed" {
		t.Fatalf("尚未升级到目标版本时应保留失败状态，实际 %+v", realFail)
	}
}
