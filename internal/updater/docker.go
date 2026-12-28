package updater

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/updates"
)

type dockerClient struct {
	http *http.Client
}

func newDockerClient(sock string) *dockerClient {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	return &dockerClient{
		http: &http.Client{
			Transport: &http.Transport{
				Proxy: nil,
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					return dialer.DialContext(ctx, "unix", sock)
				},
			},
		},
	}
}

func (d *dockerClient) do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return d.http.Do(req)
}

func (d *dockerClient) json(ctx context.Context, method, path string, body, out any) error {
	resp, err := d.do(ctx, method, path, body)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("容器接口返回 %d：%s", resp.StatusCode, dockerErrorMessage(raw))
	}
	if out != nil && len(bytes.TrimSpace(raw)) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func dockerErrorMessage(raw []byte) string {
	var msg struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &msg) == nil && strings.TrimSpace(msg.Message) != "" {
		return strings.TrimSpace(msg.Message)
	}
	return strings.TrimSpace(string(raw))
}

type containerInspect struct {
	ID              string         `json:"Id"`
	Name            string         `json:"Name"`
	Image           string         `json:"Image"`
	Config          map[string]any `json:"Config"`
	HostConfig      map[string]any `json:"HostConfig"`
	NetworkSettings struct {
		Networks map[string]networkEndpoint `json:"Networks"`
	} `json:"NetworkSettings"`
	State struct {
		Running bool   `json:"Running"`
		Status  string `json:"Status"`
		Health  *struct {
			Status string `json:"Status"`
		} `json:"Health"`
	} `json:"State"`
}

type networkEndpoint struct {
	IPAMConfig map[string]any `json:"IPAMConfig,omitempty"`
	Links      []string       `json:"Links,omitempty"`
	Aliases    []string       `json:"Aliases,omitempty"`
}

type imageInspect struct {
	ID     string `json:"Id"`
	Config struct {
		Labels map[string]string `json:"Labels"`
	} `json:"Config"`
}

func (s *Server) findTarget(ctx context.Context) (*containerInspect, error) {
	if s.cfg.Container != "" {
		var c containerInspect
		if err := s.engine.json(ctx, http.MethodGet, "/containers/"+url.PathEscape(s.cfg.Container)+"/json", nil, &c); err == nil {
			return &c, nil
		}
	}
	filters, _ := json.Marshal(map[string][]string{"label": {defaultRoleLabel}})
	var listed []struct {
		ID string `json:"Id"`
	}
	if err := s.engine.json(ctx, http.MethodGet, "/containers/json?all=1&filters="+url.QueryEscape(string(filters)), nil, &listed); err != nil {
		return nil, fmt.Errorf("查找目标容器失败：%w", err)
	}
	if len(listed) != 1 {
		return nil, fmt.Errorf("没有找到唯一的目标容器（名称 %s 或标签 %s）", s.cfg.Container, defaultRoleLabel)
	}
	var c containerInspect
	if err := s.engine.json(ctx, http.MethodGet, "/containers/"+url.PathEscape(listed[0].ID)+"/json", nil, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Server) pullImage(ctx context.Context, targetRef string) error {
	q := url.Values{}
	if strings.Contains(targetRef, "@sha256:") {
		q.Set("fromImage", targetRef)
	} else {
		repo, tag, _ := strings.Cut(targetRef, ":")
		q.Set("fromImage", repo)
		q.Set("tag", tag)
	}
	resp, err := s.engine.do(ctx, http.MethodPost, "/images/create?"+q.Encode(), nil)
	if err != nil {
		return fmt.Errorf("拉取镜像失败：%w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return fmt.Errorf("拉取镜像失败：%s", dockerErrorMessage(raw))
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64<<10), 1<<20)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var frame struct {
			Error       string `json:"error"`
			ErrorDetail *struct {
				Message string `json:"message"`
			} `json:"errorDetail"`
		}
		if json.Unmarshal(line, &frame) == nil {
			if frame.Error != "" {
				return fmt.Errorf("拉取镜像失败：%s", frame.Error)
			}
			if frame.ErrorDetail != nil && frame.ErrorDetail.Message != "" {
				return fmt.Errorf("拉取镜像失败：%s", frame.ErrorDetail.Message)
			}
		}
	}
	return scanner.Err()
}

func (s *Server) applyContainerUpdate(ctx context.Context, version, targetRef string) error {
	old, err := s.findTarget(ctx)
	if err != nil {
		return err
	}
	if labels, ok := old.Config["Labels"].(map[string]any); ok {
		if liveVer, ok := labels["org.opencontainers.image.version"].(string); ok && updates.ValidVersion(liveVer) {
			if updates.CompareVersion(version, liveVer) <= 0 {
				return errors.New("只能更新到高于当前的版本；需要回退请从迁移前快照恢复")
			}
		}
	}

	if err := s.pullImage(ctx, targetRef); err != nil {
		return err
	}
	var img imageInspect
	if err := s.engine.json(ctx, http.MethodGet, "/images/"+url.PathEscape(targetRef)+"/json", nil, &img); err != nil {
		return fmt.Errorf("核验拉取的新镜像失败：%w", err)
	}
	if got := strings.TrimPrefix(strings.TrimSpace(img.Config.Labels["org.opencontainers.image.version"]), "v"); got != "" && got != version {
		return fmt.Errorf("镜像标注的版本 %s 与请求的版本 %s 不一致", got, version)
	}

	s.setProgress("updating", version, "正在平滑重建容器", false)
	origName := strings.TrimPrefix(old.Name, "/")
	if origName == "" {
		origName = s.cfg.Container
	}
	backupName := fmt.Sprintf("%s-prev-%d", origName, time.Now().Unix())

	if err := s.engine.json(ctx, http.MethodPost, "/containers/"+url.PathEscape(old.ID)+"/stop?t=20", nil, nil); err != nil {
		// 已经停止的容器在 Docker API 返回 304，允许继续；其他错误直接中止。
		if !strings.Contains(err.Error(), "304") {
			return fmt.Errorf("停止旧容器失败：%w", err)
		}
	}
	if err := s.engine.json(ctx, http.MethodPost, "/containers/"+url.PathEscape(old.ID)+"/rename?name="+url.QueryEscape(backupName), nil, nil); err != nil {
		_ = s.engine.json(ctx, http.MethodPost, "/containers/"+url.PathEscape(old.ID)+"/start", nil, nil)
		return fmt.Errorf("重命名旧容器失败：%w", err)
	}

	restoreOld := func() {
		if err := s.engine.json(ctx, http.MethodPost, "/containers/"+url.PathEscape(old.ID)+"/rename?name="+url.QueryEscape(origName), nil, nil); err != nil {
			slog.Warn("恢复旧容器名称失败", "error", err)
			return
		}
		if err := s.engine.json(ctx, http.MethodPost, "/containers/"+url.PathEscape(old.ID)+"/start", nil, nil); err != nil {
			slog.Warn("重启旧容器失败", "error", err)
		}
	}

	createBody, extraNets := buildCreatePayload(old, targetRef)
	var created struct {
		ID string `json:"Id"`
	}
	if err := s.engine.json(ctx, http.MethodPost, "/containers/create?name="+url.QueryEscape(origName), createBody, &created); err != nil {
		restoreOld()
		return fmt.Errorf("创建新容器失败：%w", err)
	}
	for _, netItem := range extraNets {
		body := map[string]any{"Container": created.ID, "EndpointConfig": netItem.endpoint}
		if err := s.engine.json(ctx, http.MethodPost, "/networks/"+url.PathEscape(netItem.name)+"/connect", body, nil); err != nil {
			_ = s.engine.json(ctx, http.MethodDelete, "/containers/"+url.PathEscape(created.ID)+"?force=1", nil, nil)
			restoreOld()
			return fmt.Errorf("连接容器网络 %s 失败：%w", netItem.name, err)
		}
	}
	if err := s.engine.json(ctx, http.MethodPost, "/containers/"+url.PathEscape(created.ID)+"/start", nil, nil); err != nil {
		_ = s.engine.json(ctx, http.MethodDelete, "/containers/"+url.PathEscape(created.ID)+"?force=1", nil, nil)
		restoreOld()
		return fmt.Errorf("启动新容器失败：%w", err)
	}

	s.setProgress("updating", version, "等待新容器就绪", false)
	if err := s.waitReady(ctx, created.ID); err != nil {
		// 新容器已经启动过，数据库可能已迁移，不能自动退回旧容器；保留旧容器供人工核查。
		return fmt.Errorf("新容器未通过就绪检查，旧容器已保留为 %s：%w", backupName, err)
	}
	if err := s.engine.json(ctx, http.MethodDelete, "/containers/"+url.PathEscape(old.ID), nil, nil); err != nil {
		slog.Warn("清理旧容器失败", "container", backupName, "error", err)
	}
	return nil
}

type namedNetwork struct {
	name     string
	endpoint networkEndpoint
}

func buildCreatePayload(old *containerInspect, targetRef string) (map[string]any, []namedNetwork) {
	payload := make(map[string]any, len(old.Config)+2)
	for k, v := range old.Config {
		payload[k] = v
	}
	payload["Image"] = targetRef
	if host, ok := payload["Hostname"].(string); ok && len(old.ID) >= 12 && host == old.ID[:12] {
		delete(payload, "Hostname")
	}
	// 剥离旧镜像的 OCI 标签，避免重建后覆盖新镜像自带的版本与提交标签。
	if labels, ok := old.Config["Labels"].(map[string]any); ok {
		cleaned := make(map[string]any, len(labels))
		for k, v := range labels {
			if strings.HasPrefix(k, "org.opencontainers.image.") {
				continue
			}
			cleaned[k] = v
		}
		payload["Labels"] = cleaned
	}

	var hostConfig map[string]any
	if old.HostConfig != nil {
		hostConfig = make(map[string]any, len(old.HostConfig))
		for k, v := range old.HostConfig {
			hostConfig[k] = v
		}
		dedupeHostMounts(hostConfig)
		payload["HostConfig"] = hostConfig
	}

	mode, _ := hostConfig["NetworkMode"].(string)
	if mode == "host" || mode == "none" || strings.HasPrefix(mode, "container:") {
		return payload, nil
	}

	names := make([]string, 0, len(old.NetworkSettings.Networks))
	for name := range old.NetworkSettings.Networks {
		names = append(names, name)
	}
	slices.Sort(names)
	if len(names) == 0 {
		return payload, nil
	}

	// 主网络优先匹配 HostConfig.NetworkMode，防止多网络容器在 create 与 connect 之间重复接入同一网络。
	primaryName := names[0]
	if _, ok := old.NetworkSettings.Networks[mode]; ok {
		primaryName = mode
	} else if hostConfig != nil && (mode == "" || mode == "default" || mode == "bridge") {
		hostConfig["NetworkMode"] = primaryName
	}

	var extra []namedNetwork
	primary := map[string]networkEndpoint{}
	for _, name := range names {
		ep := old.NetworkSettings.Networks[name]
		clean := networkEndpoint{
			IPAMConfig: ep.IPAMConfig,
			Links:      ep.Links,
			Aliases:    stripContainerIDAlias(ep.Aliases, old.ID),
		}
		if name == primaryName {
			primary[name] = clean
		} else {
			extra = append(extra, namedNetwork{name: name, endpoint: clean})
		}
	}
	if len(primary) > 0 {
		payload["NetworkingConfig"] = map[string]any{"EndpointsConfig": primary}
	}
	return payload, extra
}

// dedupeHostMounts 去掉 HostConfig.Mounts 中已出现在 HostConfig.Binds 里的重复目标路径。
func dedupeHostMounts(hostConfig map[string]any) {
	binds, ok := hostConfig["Binds"].([]any)
	if !ok || len(binds) == 0 {
		return
	}
	mounts, ok := hostConfig["Mounts"].([]any)
	if !ok || len(mounts) == 0 {
		return
	}
	targets := make(map[string]struct{}, len(binds))
	for _, raw := range binds {
		spec, ok := raw.(string)
		if !ok {
			continue
		}
		parts := strings.Split(spec, ":")
		if len(parts) >= 2 && parts[1] != "" {
			targets[parts[1]] = struct{}{}
		}
	}
	kept := make([]any, 0, len(mounts))
	for _, raw := range mounts {
		m, ok := raw.(map[string]any)
		if ok {
			if target, _ := m["Target"].(string); target != "" {
				if _, dup := targets[target]; dup {
					continue
				}
			}
		}
		kept = append(kept, raw)
	}
	hostConfig["Mounts"] = kept
}

func stripContainerIDAlias(aliases []string, id string) []string {
	if len(aliases) == 0 {
		return nil
	}
	short := id
	if len(short) > 12 {
		short = short[:12]
	}
	out := make([]string, 0, len(aliases))
	for _, a := range aliases {
		if a == id || a == short {
			continue
		}
		out = append(out, a)
	}
	return out
}

func (s *Server) waitReady(ctx context.Context, containerID string) error {
	deadline := time.Now().Add(s.waitFor)
	runningSince := time.Time{}
	for {
		var c containerInspect
		if err := s.engine.json(ctx, http.MethodGet, "/containers/"+url.PathEscape(containerID)+"/json", nil, &c); err != nil {
			return err
		}
		if !c.State.Running {
			if time.Now().After(deadline) {
				return fmt.Errorf("容器处于 %s 状态", c.State.Status)
			}
		} else if s.cfg.HealthURL != "" {
			if s.probeHealth(ctx) {
				return nil
			}
		} else if c.State.Health != nil {
			switch c.State.Health.Status {
			case "healthy":
				return nil
			case "unhealthy":
				return errors.New("容器健康检查报告不健康")
			}
		} else {
			if runningSince.IsZero() {
				runningSince = time.Now()
			}
			if time.Since(runningSince) >= 2*s.pollInt {
				return nil
			}
		}
		if time.Now().After(deadline) {
			return errors.New("等待新容器就绪超时")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.pollInt):
		}
	}
}

func (s *Server) probeHealth(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.cfg.HealthURL, nil)
	if err != nil {
		return false
	}
	resp, err := s.health.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
