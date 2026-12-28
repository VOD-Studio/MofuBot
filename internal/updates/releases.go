package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/outbound"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
)

const (
	releaseCacheTTL   = 6 * time.Hour
	releaseForceLimit = 10 * time.Second
	// 非强制检查失败后的退避时间：发布源连不上时每次请求最多卡 releaseFetchLimit，不能让每次打开维护页都重试。
	releaseRetryAfter = 10 * time.Minute
	releaseFetchLimit = 20 * time.Second
	maxReleaseBody    = 4 << 20
	maxReleaseItems   = 30
)

// AvailableRelease 是远端发布源里的一条版本记录。
type AvailableRelease struct {
	Version    string                    `json:"version"`
	Date       string                    `json:"date,omitempty"`
	URL        string                    `json:"url,omitempty"`
	Image      string                    `json:"image,omitempty"`
	Prerelease bool                      `json:"prerelease,omitempty"`
	Relation   string                    `json:"relation"`
	Sections   []protocol.ReleaseSection `json:"sections,omitempty"`
	Notices    []string                  `json:"notices,omitempty"`
}

// Overview 是后台“检查更新”与“维护”页读取的汇总视图。
type Overview struct {
	Current           string             `json:"current"`
	SchemaVersion     int                `json:"schema_version"`
	CheckEnabled      bool               `json:"check_enabled"`
	CheckedAt         *time.Time         `json:"checked_at,omitempty"`
	CheckError        string             `json:"check_error,omitempty"`
	Latest            string             `json:"latest,omitempty"`
	Releases          []AvailableRelease `json:"releases"`
	Updater           UpdaterInfo        `json:"updater"`
	PreMigrateBackups []store.Backup     `json:"pre_migrate_backups,omitempty"`
}

type releaseCache struct {
	CheckedAt time.Time          `json:"checked_at"`
	Releases  []AvailableRelease `json:"releases"`
}

// Checker 管理远端版本发现、缓存与外部更新器调用。
type Checker struct {
	Current      string
	DataDir      string
	ReleasesURL  string
	UpdaterURL   string
	UpdaterToken string
	ImageRepo    string
	Client       *http.Client

	mu          sync.Mutex
	fetchMu     sync.Mutex
	checkedAt   time.Time
	lastAttempt time.Time
	checkErr    string
	releases    []AvailableRelease
}

func (c *Checker) client() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return outbound.Client
}

func (c *Checker) repo() string {
	if c.ImageRepo != "" {
		return strings.TrimRight(c.ImageRepo, "/")
	}
	return DefaultImageRepo
}

func (c *Checker) cachePath() string {
	if c.DataDir == "" {
		return ""
	}
	return filepath.Join(c.DataDir, "releases-cache.json")
}

// Open 从数据目录载入上次缓存的发布列表，不触发网络请求。
func (c *Checker) Open() {
	path := c.cachePath()
	if path == "" {
		return
	}
	raw, err := os.ReadFile(path) // #nosec G304 -- 路径只来自配置的数据目录
	if err != nil {
		return
	}
	var saved releaseCache
	if err := json.Unmarshal(raw, &saved); err != nil {
		return
	}
	c.mu.Lock()
	c.checkedAt = saved.CheckedAt
	c.releases = saved.Releases
	c.mu.Unlock()
}

// LatestVersion 返回缓存里比当前更新的最新正式版本号，没有或未检查时返回空。
func (c *Checker) LatestVersion() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return latestStable(c.releases, c.Current)
}

// Tick 供后台定时调用，按缓存过期时间静默刷新发布列表。
func (c *Checker) Tick(ctx context.Context) error {
	if c.ReleasesURL == "" {
		return nil
	}
	_, _ = c.Refresh(ctx, false)
	return nil
}

// Refresh 查询远端发布列表；force 为 false 时命中缓存直接返回，失败时不丢弃已有缓存。
func (c *Checker) Refresh(ctx context.Context, force bool) ([]AvailableRelease, error) {
	if c.ReleasesURL == "" {
		return nil, nil
	}
	c.fetchMu.Lock()
	defer c.fetchMu.Unlock()

	c.mu.Lock()
	now := time.Now().UTC()
	fresh := !c.checkedAt.IsZero() && now.Sub(c.checkedAt) < releaseCacheTTL
	// 成功后 checkedAt 与 lastAttempt 相同，所以这里的退避只会在上次失败且缓存已过期时起作用。
	retryAfter := releaseRetryAfter
	if force {
		retryAfter = releaseForceLimit
	}
	tooSoon := !c.lastAttempt.IsZero() && now.Sub(c.lastAttempt) < retryAfter
	cached := slices.Clone(c.releases)
	c.mu.Unlock()

	if (!force && fresh) || tooSoon {
		return cached, nil
	}

	reqCtx, cancel := context.WithTimeout(ctx, releaseFetchLimit)
	defer cancel()
	list, err := c.fetch(reqCtx)
	now = time.Now().UTC()

	c.mu.Lock()
	c.lastAttempt = now
	if err != nil {
		c.checkErr = outbound.Plain(err).Error()
		cached = slices.Clone(c.releases)
		c.mu.Unlock()
		slog.Warn("检查新版本失败", "error", err)
		return cached, err
	}
	c.checkedAt = now
	c.checkErr = ""
	c.releases = list
	c.mu.Unlock()

	c.saveCache(releaseCache{CheckedAt: now, Releases: list})
	return slices.Clone(list), nil
}

// Overview 返回供后台维护页展示的完整更新状态。
func (c *Checker) Overview(ctx context.Context, forceCheck bool) Overview {
	if c.ReleasesURL != "" {
		_, _ = c.Refresh(ctx, forceCheck)
	}
	c.mu.Lock()
	checkedAt := c.checkedAt
	checkErr := c.checkErr
	raw := slices.Clone(c.releases)
	c.mu.Unlock()

	annotated := make([]AvailableRelease, 0, len(raw))
	for _, r := range raw {
		r.Relation = relation(r.Version, c.Current)
		annotated = append(annotated, r)
	}
	var checkedPtr *time.Time
	if !checkedAt.IsZero() {
		t := checkedAt
		checkedPtr = &t
	}
	backups, _ := store.Backups(c.DataDir)
	return Overview{
		Current:           c.Current,
		SchemaVersion:     store.SchemaVersion(),
		CheckEnabled:      c.ReleasesURL != "",
		CheckedAt:         checkedPtr,
		CheckError:        checkErr,
		Latest:            latestStable(annotated, c.Current),
		Releases:          annotated,
		Updater:           c.UpdaterStatus(ctx),
		PreMigrateBackups: backups,
	}
}

func (c *Checker) saveCache(cache releaseCache) {
	path := c.cachePath()
	if path == "" {
		return
	}
	raw, err := json.Marshal(cache)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

func (c *Checker) fetch(ctx context.Context) ([]AvailableRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.ReleasesURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json, application/json")
	if c.Current != "" {
		req.Header.Set("User-Agent", "MofuBot/"+c.Current)
	} else {
		req.Header.Set("User-Agent", "MofuBot")
	}
	resp, err := outbound.Do(c.client(), req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("发布源返回状态 %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReleaseBody))
	if err != nil {
		return nil, err
	}
	return parseReleasesFeed(body, c.repo())
}

type githubRelease struct {
	TagName     string `json:"tag_name"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	CreatedAt   string `json:"created_at"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	Body        string `json:"body"`
}

type customFeed struct {
	Releases []struct {
		Version    string                    `json:"version"`
		Date       string                    `json:"date"`
		URL        string                    `json:"url"`
		Image      string                    `json:"image"`
		Digest     string                    `json:"digest"`
		Prerelease bool                      `json:"prerelease"`
		Body       string                    `json:"body"`
		Sections   []protocol.ReleaseSection `json:"sections"`
		Notices    []string                  `json:"notices"`
	} `json:"releases"`
}

func parseReleasesFeed(raw []byte, repo string) ([]AvailableRelease, error) {
	trimmed := strings.TrimSpace(string(raw))
	var out []AvailableRelease
	switch {
	case strings.HasPrefix(trimmed, "["):
		var items []githubRelease
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, errors.New("发布列表格式无效")
		}
		for _, item := range items {
			if item.Draft {
				continue
			}
			ver := strings.TrimPrefix(strings.TrimSpace(item.TagName), "v")
			if !ValidVersion(ver) {
				continue
			}
			sections, notices := parseReleaseBody(item.Body)
			date := firstDate(item.PublishedAt, item.CreatedAt)
			image := extractImageRef(item.Body, repo)
			out = append(out, AvailableRelease{
				Version:    ver,
				Date:       date,
				URL:        safeHTTPURL(item.HTMLURL),
				Image:      image,
				Prerelease: item.Prerelease || IsPrerelease(ver),
				Sections:   sections,
				Notices:    notices,
			})
		}
	case strings.HasPrefix(trimmed, "{"):
		var feed customFeed
		if err := json.Unmarshal(raw, &feed); err != nil {
			return nil, errors.New("发布列表格式无效")
		}
		for _, item := range feed.Releases {
			ver := strings.TrimPrefix(strings.TrimSpace(item.Version), "v")
			if !ValidVersion(ver) {
				continue
			}
			sections, notices := item.Sections, item.Notices
			if len(sections) == 0 && item.Body != "" {
				sections, notices = parseReleaseBody(item.Body)
			}
			if len(notices) == 0 {
				notices = collectNotices(sections)
			}
			image := strings.TrimSpace(item.Image)
			if image == "" && digestRe.MatchString(strings.TrimSpace(item.Digest)) {
				image = repo + "@" + strings.TrimSpace(item.Digest)
			}
			if image == "" && item.Body != "" {
				image = extractImageRef(item.Body, repo)
			}
			if image != "" && !ValidImageDigest(repo, image) {
				image = ""
			}
			out = append(out, AvailableRelease{
				Version:    ver,
				Date:       firstDate(item.Date),
				URL:        safeHTTPURL(item.URL),
				Image:      image,
				Prerelease: item.Prerelease || IsPrerelease(ver),
				Sections:   sections,
				Notices:    notices,
			})
		}
	default:
		return nil, errors.New("发布列表格式无效")
	}

	slices.SortFunc(out, func(a, b AvailableRelease) int {
		return CompareVersion(b.Version, a.Version)
	})
	if len(out) > maxReleaseItems {
		out = out[:maxReleaseItems]
	}
	return out, nil
}

func parseReleaseBody(body string) ([]protocol.ReleaseSection, []string) {
	var sections []protocol.ReleaseSection
	skip := false
	for line := range strings.Lines(strings.ReplaceAll(body, "\r\n", "\n")) {
		line = strings.TrimSpace(line)
		if title, ok := strings.CutPrefix(line, "### "); ok {
			title = strings.TrimSpace(title)
			if title == "镜像" || strings.EqualFold(title, "Image") {
				skip = true
				continue
			}
			skip = false
			sections = append(sections, protocol.ReleaseSection{Title: title})
			continue
		}
		if skip || len(sections) == 0 {
			continue
		}
		if item, ok := strings.CutPrefix(line, "- "); ok {
			if item = strings.TrimSpace(item); item != "" {
				s := &sections[len(sections)-1]
				s.Changes = append(s.Changes, item)
			}
		}
	}
	filtered := sections[:0]
	for _, s := range sections {
		if len(s.Changes) > 0 {
			filtered = append(filtered, s)
		}
	}
	return filtered, collectNotices(filtered)
}

func collectNotices(sections []protocol.ReleaseSection) []string {
	var notices []string
	for _, s := range sections {
		if s.Title == "升级提醒" {
			notices = append(notices, s.Changes...)
		}
	}
	return notices
}

func extractImageRef(body, repo string) string {
	repo = strings.TrimRight(strings.TrimSpace(repo), "/")
	if repo == "" {
		return ""
	}
	// 优先识别发版说明里的固定行内格式：`<repo>:<tag>`，摘要 `sha256:...`
	taggedPrefix := "`" + repo + ":"
	for line := range strings.SplitSeq(body, "\n") {
		if idx := strings.Index(line, taggedPrefix); idx >= 0 {
			rest := line[idx+len(taggedPrefix):]
			tag, afterTag, ok := strings.Cut(rest, "`")
			if ok && tag != "" && !strings.ContainsAny(tag, " \t\r") {
				if _, afterOpen, ok := strings.Cut(afterTag, "`"); ok {
					if digest, _, ok := strings.Cut(afterOpen, "`"); ok {
						ref := repo + "@" + digest
						if ValidImageDigest(repo, ref) {
							return ref
						}
					}
				}
			}
		}
		if ref := extractDigestToken(line, repo); ref != "" {
			return ref
		}
	}
	return ""
}

func extractDigestToken(line, repo string) string {
	prefix := repo + "@sha256:"
	const digestHexLen = 64
	offset := 0
	for {
		idx := strings.Index(line[offset:], prefix)
		if idx < 0 {
			return ""
		}
		start := offset + idx
		end := start + len(prefix) + digestHexLen
		offset = start + len(prefix)
		if start > 0 && isRepoBoundaryChar(line[start-1]) {
			continue
		}
		if end > len(line) {
			continue
		}
		if end < len(line) && isDigestChar(line[end]) {
			continue
		}
		ref := line[start:end]
		if ValidImageDigest(repo, ref) {
			return ref
		}
	}
}

func isRepoBoundaryChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '.' || b == '-' || b == '_' || b == '/'
}

func isDigestChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func firstDate(values ...string) string {
	for _, v := range values {
		v = strings.TrimSpace(v)
		if len(v) >= len(time.DateOnly) {
			if t, err := time.Parse(time.DateOnly, v[:len(time.DateOnly)]); err == nil {
				return t.Format(time.DateOnly)
			}
		}
	}
	return ""
}

func safeHTTPURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://") {
		return raw
	}
	return ""
}

func relation(version, current string) string {
	if current == "" || !ValidVersion(current) {
		return "newer"
	}
	switch CompareVersion(version, current) {
	case 1:
		return "newer"
	case 0:
		return "current"
	default:
		return "older"
	}
}

func latestStable(releases []AvailableRelease, current string) string {
	for _, r := range releases {
		if r.Prerelease {
			continue
		}
		if relation(r.Version, current) == "newer" {
			return r.Version
		}
		return ""
	}
	return ""
}
