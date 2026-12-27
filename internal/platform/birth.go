package platform

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/store"
)

// birth 是一个等着在 Telegram 上确认的新机器人，由已经连上的机器人代建。
type birth struct {
	siteID, manager, username string
	account                   Account
	started                   time.Time

	// 以下由 Service.mu 保护。
	found int64  // 建好的机器人
	other string // 建好的用户名和填的不一样，等管理员认领
	view  *View
	err   string
}

const birthLife = 30 * time.Minute

// 代建的进展，其他的见 login。
const birthOther = "other"

// Birth 是代建机器人的进展。
type Birth struct {
	ID    string `json:"id"`
	State string `json:"state"`
	// Link 在 Telegram 里打开，点一次确认就建好，只在开始时返回。
	Link string `json:"link,omitempty"`
	// Other 是刚建好、但和填写的不一样的用户名。
	Other string `json:"other,omitempty"`
	// Error 是建好以后没有接上的原因。
	Error    string `json:"error,omitempty"`
	Platform *View  `json:"platform,omitempty"`
}

var botUsername = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{1,27}_bot$`)

// StartBirth 开始代建一个 Telegram 机器人。
func (s *Service) StartBirth(ctx context.Context, siteID, username string, a Account) (*Birth, error) {
	if _, err := s.Sites.Get(ctx, siteID); err != nil {
		return nil, err
	}
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	a.Name = strings.TrimSpace(a.Name)
	switch {
	case !botUsername.MatchString(username):
		return nil, fmt.Errorf("%w: 用户名用字母开头，只能有字母、数字和下划线，以 _bot 结尾，最多 32 个字符", ErrInvalid)
	case a.Name == "" || len([]rune(a.Name)) > 40:
		return nil, fmt.Errorf("%w: 名称必须为 1-40 字", ErrInvalid)
	}
	id, t, name := s.midwife(siteID)
	if t == nil {
		return nil, fmt.Errorf("%w: 还没有连上的 Telegram 机器人，第一个要用 BotFather 建", ErrInvalid)
	}
	if err := t.manage(ctx); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRefused, err)
	}
	b := &Birth{ID: store.NewID("birth"), State: loginWaiting}
	b.Link = "https://t.me/newbot/" + name + "/" + username + "?name=" + url.QueryEscape(a.Name)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.births == nil {
		s.births = map[string]*birth{}
	}
	for k, v := range s.births {
		if time.Since(v.started) > birthLife {
			delete(s.births, k)
		}
	}
	a.ID, a.Kind, a.Enabled, a.Profile = "", "telegram", true, ProfileOn
	s.births[b.ID] = &birth{siteID: siteID, manager: id, username: username, account: a, started: time.Now()}
	return b, nil
}

// midwife 找一个能代建的机器人，优先用同一个网站的，其次按编号。后台按同样的顺序显示由谁代建。
func (s *Service) midwife(siteID string) (id string, t *telegram, username string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range slices.Sorted(maps.Keys(s.running)) {
		r := s.running[k]
		a, status := r.view()
		v, ok := r.adapter.(*telegram)
		if !ok || status.State != stateOnline || t != nil && a.SiteID != siteID {
			continue
		}
		id, t, username = k, v, strings.TrimPrefix(status.Name, "@")
		if a.SiteID == siteID {
			break
		}
	}
	return id, t, username
}

// PollBirth 查询代建的进展。accept 表示用户名和填的不一样的那个也是管理员自己建的，接上它。
func (s *Service) PollBirth(ctx context.Context, siteID, id string, accept bool) (*Birth, error) {
	s.mu.Lock()
	b := s.births[id]
	if b == nil || b.siteID != siteID || (b.view == nil && time.Since(b.started) > birthLife) {
		s.mu.Unlock()
		return &Birth{ID: id, State: loginExpired}, nil
	}
	found := b.found
	if b.other != "" && !accept {
		defer s.mu.Unlock()
		return &Birth{ID: id, State: birthOther, Other: b.other}, nil
	}
	b.other = ""
	r := s.running[b.manager]
	s.mu.Unlock()
	if accept && found != 0 {
		s.raise(context.WithoutCancel(ctx), r, b, found)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := &Birth{ID: id, State: loginWaiting, Error: b.err, Platform: b.view}
	if b.view != nil {
		out.State = loginDone
	}
	return out, nil
}

// born 在机器人代建的账号建好或换了令牌后执行。任何人都能让它代建，因此只接上正在等的那一个。
func (s *Service) born(ctx context.Context, r *running, id int64, username string) {
	manager, _ := r.view()
	if known, err := s.renew(ctx, r, id); err != nil || known {
		if err != nil && ctx.Err() == nil {
			slog.Warn("没有换成新的 Telegram 令牌", "bot", username, "error", err)
		}
		return
	}
	s.mu.Lock()
	var mine *birth
	for _, b := range s.births {
		if b.manager == manager.ID && b.view == nil && time.Since(b.started) < birthLife && strings.EqualFold(b.username, username) {
			mine, b.found, b.other = b, id, ""
			break
		}
	}
	if mine == nil {
		for _, b := range s.births {
			if b.manager == manager.ID && b.found == 0 {
				b.found, b.other = id, username
			}
		}
	}
	s.mu.Unlock()
	if mine != nil {
		s.raise(ctx, r, mine, id)
	}
}

// raise 取得令牌并接上刚建好的机器人。
func (s *Service) raise(ctx context.Context, r *running, b *birth, id int64) {
	view, err := func() (*View, error) {
		t := parent(r)
		if t == nil {
			return nil, fmt.Errorf("%w: 代建它的机器人没有连上", ErrInvalid)
		}
		token, err := t.childToken(ctx, id, false)
		if err != nil {
			return nil, err
		}
		a := b.account
		manager, _ := r.view()
		a.manager, a.Config = manager.ID, map[string]string{"token": token, "base_url": manager.Config["base_url"]}
		if a.Groups {
			// 还没有进过群，现在打开马上生效。
			if err := newTelegram(a.Config).readAll(ctx, true); err != nil {
				slog.Warn("没有打开新机器人的群消息", "error", err)
			}
		}
		v, _, err := s.Save(ctx, b.siteID, a)
		return v, err
	}()
	s.mu.Lock()
	defer s.mu.Unlock()
	b.view, b.err = view, ""
	if err != nil {
		slog.Warn("没有接上新建的 Telegram 机器人", "error", err)
		b.err = err.Error()
	}
}

func parent(r *running) *telegram {
	if r == nil {
		return nil
	}
	t, _ := r.adapter.(*telegram)
	return t
}

// tokenOwner 是令牌开头的机器人编号。
func tokenOwner(token string) string {
	id, _, _ := strings.Cut(token, ":")
	return id
}

// renew 在代建的机器人换了令牌后更新账号，known 表示它已经接入。
func (s *Service) renew(ctx context.Context, r *running, id int64) (known bool, err error) {
	manager, _ := r.view()
	list, err := s.accounts(ctx, `p.kind = 'telegram'`)
	if err != nil {
		return false, err
	}
	for _, a := range list {
		if tokenOwner(a.Config["token"]) != strconv.FormatInt(id, 10) || a.Config[managerKey] != manager.ID {
			continue
		}
		token, err := parent(r).childToken(ctx, id, false)
		if err != nil || token == a.Config["token"] {
			return true, err
		}
		a.Config["token"] = token
		_, err = s.write(ctx, a, false)
		return true, err
	}
	return false, nil
}

// RotateToken 给代建的机器人换一把令牌，旧的马上失效。
func (s *Service) RotateToken(ctx context.Context, siteID, id string) (*View, error) {
	a, err := s.account(ctx, siteID, id)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	r := s.running[a.Config[managerKey]]
	s.mu.Unlock()
	bot, err := strconv.ParseInt(tokenOwner(a.Config["token"]), 10, 64)
	t := parent(r)
	if t == nil || err != nil {
		return nil, fmt.Errorf("%w: 代建它的机器人没有连上，换不了。可以在 BotFather 里换好，再把新的令牌填进来", ErrInvalid)
	}
	token, err := t.childToken(ctx, bot, true)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRefused, err)
	}
	a.Config["token"] = token
	return s.write(ctx, *a, false)
}

// online 返回正在使用的 Telegram 账号。
func (s *Service) online(ctx context.Context, siteID, id string) (*telegram, error) {
	if _, err := s.account(ctx, siteID, id); err != nil {
		return nil, err
	}
	s.mu.Lock()
	r := s.running[id]
	s.mu.Unlock()
	if t := parent(r); t != nil {
		if _, status := r.view(); status.State == stateOnline {
			return t, nil
		}
	}
	return nil, fmt.Errorf("%w: 它还没有连上，连上以后再改", ErrInvalid)
}

// SetReadsAll 决定 Telegram 群里的话是不是都看得到。
func (s *Service) SetReadsAll(ctx context.Context, siteID, id string, on bool) error {
	t, err := s.online(ctx, siteID, id)
	if err != nil {
		return err
	}
	if err := t.readAll(ctx, on); err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	return nil
}

// TakeMenu 用 MofuBot 的命令菜单代替管理员在 BotFather 写的。
func (s *Service) TakeMenu(ctx context.Context, siteID, id string) error {
	t, err := s.online(ctx, siteID, id)
	if err != nil {
		return err
	}
	if err := t.takeMenu(ctx); err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	return nil
}
