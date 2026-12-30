package updates

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/outbound"
)

const (
	updaterStatusTimeout = 5 * time.Second
	updaterApplyTimeout  = 20 * time.Second
	maxUpdaterBody       = 64 << 10
)

var (
	// ErrNoUpdater 表示没有配置外部更新器。
	ErrNoUpdater = errors.New("没有配置外部更新器")
	// ErrInvalidTarget 表示目标版本不合法或试图降级。
	ErrInvalidTarget = errors.New("目标版本无效")
	// ErrUpdateBusy 表示外部更新器正在执行另一次更新。
	ErrUpdateBusy = errors.New("已有更新正在进行")
)

// ApplyRequest 是 MofuBot 发往外部更新器的升级请求。
type ApplyRequest struct {
	Version        string `json:"version"`
	Image          string `json:"image,omitempty"`
	CurrentVersion string `json:"current_version"`
}

// UpdaterStatus 是外部更新器返回的当前状态。
type UpdaterStatus struct {
	State         string     `json:"state"`
	TargetVersion string     `json:"target_version,omitempty"`
	Stage         string     `json:"stage,omitempty"`
	Progress      *int       `json:"progress,omitempty"`
	CurrentBytes  int64      `json:"current_bytes,omitempty"`
	TotalBytes    int64      `json:"total_bytes,omitempty"`
	LayersDone    int        `json:"layers_done,omitempty"`
	LayersTotal   int        `json:"layers_total,omitempty"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	Message       string     `json:"message,omitempty"`
	URL           string     `json:"url,omitempty"`
	UpdatedAt     *time.Time `json:"updated_at,omitempty"`
}

// UpdaterInfo 是后台接口看到的更新器连接情况。
type UpdaterInfo struct {
	Configured bool           `json:"configured"`
	Status     *UpdaterStatus `json:"status,omitempty"`
	Error      string         `json:"error,omitempty"`
}

// UpdaterStatus 查询外部更新器的当前状态；未配置时直接返回 Configured=false。
func (c *Checker) UpdaterStatus(ctx context.Context) UpdaterInfo {
	if c.UpdaterURL == "" {
		return UpdaterInfo{}
	}
	reqCtx, cancel := context.WithTimeout(ctx, updaterStatusTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, c.UpdaterURL+"/status", nil)
	if err != nil {
		return UpdaterInfo{Configured: true, Error: err.Error()}
	}
	if c.UpdaterToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.UpdaterToken)
	}
	resp, err := outbound.Do(c.client(), req)
	if err != nil {
		return UpdaterInfo{Configured: true, Error: outbound.Plain(err).Error()}
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUpdaterBody))
	if err != nil {
		return UpdaterInfo{Configured: true, Error: outbound.Plain(err).Error()}
	}
	if resp.StatusCode != http.StatusOK {
		return UpdaterInfo{Configured: true, Error: updaterErrorText(resp.StatusCode, body)}
	}
	var st UpdaterStatus
	if err := json.Unmarshal(body, &st); err != nil {
		return UpdaterInfo{Configured: true, Error: "外部更新器返回了无效的状态"}
	}
	reconcileUpdaterStatus(c.Current, &st)
	return UpdaterInfo{Configured: true, Status: &st}
}

// reconcileUpdaterStatus 对账当前运行版本与更新器状态：
// 若大库迁移导致就绪探测超时误报失败，但目标版本实际已经启动上线，则校准为已完成，避免误导管理员。
func reconcileUpdaterStatus(current string, st *UpdaterStatus) {
	if st == nil || st.TargetVersion == "" {
		return
	}
	cur := strings.TrimPrefix(strings.TrimSpace(current), "v")
	target := strings.TrimPrefix(strings.TrimSpace(st.TargetVersion), "v")
	if !ValidVersion(cur) || !ValidVersion(target) || CompareVersion(cur, target) < 0 {
		return
	}
	if st.State == "failed" || st.State == "updating" {
		done := 100
		st.State = "succeeded"
		st.Stage = "done"
		st.Progress = &done
		st.Message = fmt.Sprintf("已更新到 %s", cur)
	}
}

// Apply 校验目标版本高于当前版本后，请外部更新器执行升级。
// 数据库迁移是单向的，不支持通过此接口降级到旧版本。
func (c *Checker) Apply(ctx context.Context, targetVersion string) (UpdaterStatus, error) {
	if c.UpdaterURL == "" {
		return UpdaterStatus{}, ErrNoUpdater
	}
	target := strings.TrimPrefix(strings.TrimSpace(targetVersion), "v")
	if !ValidVersion(target) {
		return UpdaterStatus{}, fmt.Errorf("%w：版本号格式不正确", ErrInvalidTarget)
	}
	if c.Current != "" && ValidVersion(c.Current) && CompareVersion(target, c.Current) <= 0 {
		return UpdaterStatus{}, fmt.Errorf("%w：只能更新到高于当前的版本；需要回退请从迁移前快照恢复", ErrInvalidTarget)
	}

	found, ok := c.findRelease(target)
	if !ok && c.ReleasesURL != "" {
		_, _ = c.Refresh(ctx, true)
		found, ok = c.findRelease(target)
	}
	if !ok {
		return UpdaterStatus{}, fmt.Errorf("%w：发布列表里没有找到版本 %s", ErrInvalidTarget, target)
	}
	if found.Image != "" && !ValidImageDigest(c.repo(), found.Image) {
		return UpdaterStatus{}, fmt.Errorf("%w：该版本的镜像地址不在允许的仓库中", ErrInvalidTarget)
	}

	payload, err := json.Marshal(ApplyRequest{
		Version:        found.Version,
		Image:          found.Image,
		CurrentVersion: c.Current,
	})
	if err != nil {
		return UpdaterStatus{}, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, updaterApplyTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.UpdaterURL+"/update", bytes.NewReader(payload))
	if err != nil {
		return UpdaterStatus{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.UpdaterToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.UpdaterToken)
	}
	resp, err := outbound.Do(c.client(), req)
	if err != nil {
		return UpdaterStatus{}, outbound.Plain(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUpdaterBody))
	if err != nil {
		return UpdaterStatus{}, outbound.Plain(err)
	}
	switch resp.StatusCode {
	case http.StatusOK, http.StatusAccepted:
		var st UpdaterStatus
		if len(bytes.TrimSpace(body)) > 0 {
			if err := json.Unmarshal(body, &st); err != nil {
				return UpdaterStatus{}, errors.New("外部更新器返回了无效的响应")
			}
		}
		if st.State == "" {
			st.State = "updating"
		}
		if st.TargetVersion == "" {
			st.TargetVersion = found.Version
		}
		return st, nil
	case http.StatusConflict:
		return UpdaterStatus{}, ErrUpdateBusy
	case http.StatusBadRequest:
		return UpdaterStatus{}, fmt.Errorf("%w：%s", ErrInvalidTarget, updaterErrorText(resp.StatusCode, body))
	default:
		return UpdaterStatus{}, errors.New(updaterErrorText(resp.StatusCode, body))
	}
}

func (c *Checker) findRelease(version string) (AvailableRelease, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, r := range c.releases {
		if r.Version == version {
			return r, true
		}
	}
	return AvailableRelease{}, false
}

func updaterErrorText(status int, body []byte) string {
	var parsed struct {
		Error any `json:"error"`
	}
	if json.Unmarshal(body, &parsed) == nil {
		switch v := parsed.Error.(type) {
		case string:
			if strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		case map[string]any:
			if msg, ok := v["message"].(string); ok && strings.TrimSpace(msg) != "" {
				return strings.TrimSpace(msg)
			}
		}
	}
	return fmt.Sprintf("外部更新器返回状态 %d", status)
}
