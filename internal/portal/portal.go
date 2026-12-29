// Package portal 让用户、网站和聊天室里的人打开插件的应用：登录、核对聊天室、给出网址。
//
// 应用是 MofuBot 上的网页，与后台分开。登录靠网站签发的身份或聊天平台上的本人换来的一次性登录码，
// 浏览器只拿到限时的会话。
package portal

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/broker"
	"github.com/VOD-Studio/mofubot/internal/platform"
	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/protocol"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	// 窗口拿到登录码马上就用；平台上的要等本人点开。
	codeTTL     = time.Minute
	linkTTL     = 10 * time.Minute
	sessionTTL  = 4 * time.Hour
	maxEntries  = 10_000
	roomTimeout = 10 * time.Second
	// roomFresh 之内不再问网站，连着点几下不会都去问。被移出的人最多还能看这么久。
	roomFresh = 10 * time.Second
	maxLinks  = 5000
	keepLink  = 7 * 24 * time.Hour
	maxPath   = 2 << 10
	// Hash 是网站页面地址里的标记，聊天窗口看到它就去打开应用。
	Hash = "mofubot-app"
	// StartPrefix 开头的是从群里点过来、要在私聊里打开的应用。
	StartPrefix = platform.StartApp
)

var (
	// ErrNoRooms 表示没有办法核对谁在聊天室里。
	ErrNoRooms = errors.New("网站还不能说明谁在聊天室里，这里打不开应用")
	// ErrNoAccess 表示不在聊天室里。
	ErrNoAccess = errors.New("你不在这个聊天室里")
	// ErrNoAddress 表示没有可以给出的网址。
	ErrNoAddress = errors.New("现在没有能打开应用的地址")
)

// Person 是登录的人。
type Person struct {
	SiteID string
	// Owner 与 Scope.Speaker 相同：网站用户是 user:<id>，没有绑定的平台账号是 telegram:<id>。
	Owner string
	Name  string
	// Admin 表示是网站管理员。
	Admin bool
	// Token 是换来会话的身份令牌的编号，网站撤销它时会话一起失效。
	Token string
	// Account 是从哪个平台账号过来的，从网站过来时为空。
	Account string
	// Back 是离开应用时回到的页面。
	Back string
}

// Room 是核对过的聊天室。
type Room struct {
	ID, Name string
	Manage   bool
}

type entry[T any] struct {
	value   T
	expires time.Time
}

type checked struct {
	room Room
	err  error
}

// target 是群里的网址要打开的应用。
type target struct{ siteID, path string }

// Service 保存登录状态。只在内存里：重启后要重新打开。
type Service struct {
	Sites     *site.Service
	Broker    *broker.Broker
	Platforms *platform.Service
	Plugins   *plugin.Manager
	// Address 是 MofuBot 自己的公开网址，不以 / 结尾。没有写时聊天平台上不能打开应用。
	Address string
	// Fresh 替换 roomFresh，供测试使用。
	Fresh time.Duration

	mu       sync.Mutex
	codes    map[[32]byte]entry[Person]
	sessions map[[32]byte]entry[Person]
	rooms    map[string]entry[checked]
	links    map[string]entry[target]
}

func put[K comparable, T any](m *map[K]entry[T], key K, v T, ttl time.Duration, most int) {
	now := time.Now()
	if *m == nil {
		*m = map[K]entry[T]{}
	}
	if len(*m) >= most {
		for k, e := range *m {
			if !now.Before(e.expires) {
				delete(*m, k)
			}
		}
		// 都还没过期时随便去掉一个，免得占满内存。
		for k := range *m {
			if len(*m) < most {
				break
			}
			delete(*m, k)
		}
	}
	(*m)[key] = entry[T]{v, now.Add(ttl)}
}

func token() (string, [32]byte) {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	v := hex.EncodeToString(raw)
	return v, sha256.Sum256([]byte(v))
}

// Code 签发一次性登录码，窗口用它打开应用。
func (s *Service) Code(p Person) string { return s.code(p, codeTTL) }

func (s *Service) code(p Person, ttl time.Duration) string {
	v, key := token()
	s.mu.Lock()
	defer s.mu.Unlock()
	put(&s.codes, key, p, ttl, maxEntries)
	return v
}

// Exchange 用登录码换取会话，每个登录码只能使用一次。
func (s *Service) Exchange(code string) (string, bool) {
	key := sha256.Sum256([]byte(code))
	v, session := token()
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.codes[key]
	delete(s.codes, key)
	if !ok || !time.Now().Before(e.expires) {
		return "", false
	}
	put(&s.sessions, session, e.value, sessionTTL, maxEntries)
	return v, true
}

// Find 找到会话是谁的。
func (s *Service) Find(session string) (Person, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.sessions[sha256.Sum256([]byte(session))]
	return e.value, ok && time.Now().Before(e.expires)
}

// End 结束一个会话。
func (s *Service) End(session string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, sha256.Sum256([]byte(session)))
}

// Revoke 结束用这些身份令牌登录的会话，网站在用户退出或被封禁时撤销令牌。
func (s *Service) Revoke(siteID string, tokens []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range []map[[32]byte]entry[Person]{s.codes, s.sessions} {
		for k, e := range m {
			if e.value.SiteID == siteID && e.value.Token != "" && slices.Contains(tokens, e.value.Token) {
				delete(m, k)
			}
		}
	}
}

// Room 核对一个人现在能不能看聊天室。
func (s *Service) Room(ctx context.Context, p Person, id string) (Room, error) {
	key := p.SiteID + "\n" + p.Owner + "\n" + id
	s.mu.Lock()
	e, ok := s.rooms[key]
	s.mu.Unlock()
	if ok && time.Now().Before(e.expires) {
		return e.value.room, e.value.err
	}
	ctx, cancel := context.WithTimeout(ctx, roomTimeout)
	defer cancel()
	room, err := s.ask(ctx, p, id)
	if err == nil || errors.Is(err, ErrNoAccess) {
		s.mu.Lock()
		put(&s.rooms, key, checked{room, err}, cmp.Or(s.Fresh, roomFresh), maxEntries)
		s.mu.Unlock()
	}
	return room, err
}

func (s *Service) ask(ctx context.Context, p Person, id string) (Room, error) {
	if strings.HasPrefix(id, assistant.ExternalPrefix) {
		m, err := s.Platforms.Member(ctx, p.SiteID, id, p.Owner)
		switch {
		case errors.Is(err, platform.ErrNoMembers):
			return Room{}, ErrNoRooms
		case err != nil:
			return Room{}, err
		case !m.In:
			return Room{}, ErrNoAccess
		}
		return Room{ID: id, Name: m.Room, Manage: m.Manage}, nil
	}
	user, ok := strings.CutPrefix(p.Owner, "user:")
	if !ok {
		return Room{}, ErrNoAccess
	}
	current, err := s.Sites.Get(ctx, p.SiteID)
	if err != nil {
		return Room{}, err
	}
	if !current.Hello.Rooms {
		return Room{}, ErrNoRooms
	}
	found, err := s.Broker.Room(ctx, p.SiteID, protocol.RoomRequest{RoomID: id, UserID: user})
	if err != nil {
		return Room{}, err
	}
	if found.Error != nil {
		return Room{}, fmt.Errorf("%w: %s", site.ErrInvalid, found.Error.Message)
	}
	if !found.Access {
		return Room{}, ErrNoAccess
	}
	return Room{ID: id, Name: found.Name, Manage: found.Manage}, nil
}

// Path 是应用在外壳里的位置，写在网址的 # 后面。room 为空时是用户或网站的应用。
func Path(pluginID, ui, room string, to sdk.Route) string {
	out := "/" + pluginID + "/" + ui
	if room != "" {
		out += "~" + url.PathEscape(room)
	}
	if to.Path != "/" {
		out += (&url.URL{Path: to.Path}).EscapedPath()
	}
	q := url.Values{}
	for k, v := range to.Query {
		q.Set(k, v)
	}
	if len(q) > 0 {
		out += "?" + q.Encode()
	}
	return out
}

// ParsePath 解析应用路径（/插件/界面[~聊天室]/...），返回插件编号、界面编号与可选聊天室编号。
func ParsePath(raw string) (pluginID, uiID, room string, ok bool) {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "#")
	pathPart, _, _ := strings.Cut(raw, "?")
	pathPart = strings.TrimPrefix(pathPart, "/")
	parts := strings.SplitN(pathPart, "/", 3)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", false
	}
	pluginID = parts[0]
	uiPart, roomPart, hasRoom := strings.Cut(parts[1], "~")
	if uiPart == "" {
		return "", "", "", false
	}
	if hasRoom {
		decoded, err := url.PathUnescape(roomPart)
		if err != nil || decoded == "" {
			return "", "", "", false
		}
		room = decoded
	}
	return pluginID, uiPart, room, true
}

// Link 给出能打开应用的网址。人在网站上时经过网站的页面，由那里的聊天窗口用本人的身份登录；
// 在聊天平台上时，私聊里直接给本人的登录网址，群里给出到私聊去打开的网址。
func (s *Service) Link(ctx context.Context, id string, info sdk.UIInfo, to sdk.Route, who sdk.Scope) (string, error) {
	room := ""
	if info.Audience == sdk.ForRoom {
		if room = strings.TrimPrefix(who.Owner, "room:"); !who.Room || room == "" {
			return "", fmt.Errorf("%w: 聊天室的应用要在聊天室里取", ErrNoAddress)
		}
	}
	path := Path(id, info.ID, room, to)
	if len(path) > maxPath {
		return "", fmt.Errorf("%w: 地址太长", ErrNoAddress)
	}
	if at := strings.TrimPrefix(who.Owner, "room:"); strings.HasPrefix(at, assistant.ExternalPrefix) {
		return s.outside(ctx, at, path, who)
	}
	current, err := s.Sites.Get(ctx, who.SiteID)
	if err != nil {
		return "", err
	}
	home, err := url.Parse(current.Hello.URL)
	if err != nil || home.Host == "" {
		return "", ErrNoAddress
	}
	home.Fragment = ""
	return cmp.Or(home.String(), "/") + "#" + Hash + "=" + url.QueryEscape(path), nil
}

func (s *Service) outside(ctx context.Context, room, path string, who sdk.Scope) (string, error) {
	if s.Address == "" {
		return "", fmt.Errorf("%w：没有设置 MOFUBOT_PUBLIC_URL", ErrNoAddress)
	}
	direct, err := s.Platforms.Direct(ctx, who.SiteID, room)
	if err != nil {
		return "", err
	}
	if direct && who.Speaker != "" {
		return s.Login(platform.Visitor{SiteID: who.SiteID, Owner: who.Speaker, Name: who.UserName, Account: platform.AccountOf(room)}, path), nil
	}
	payload := StartPrefix + rand.Text()
	address := s.Platforms.Start(room, payload)
	if address == "" {
		return "", ErrNoAddress
	}
	s.mu.Lock()
	put(&s.links, payload, target{who.SiteID, path}, keepLink, maxLinks)
	s.mu.Unlock()
	return address, nil
}

// Login 是平台上的本人打开应用的网址，只能用一次。
func (s *Service) Login(v platform.Visitor, path string) string {
	code := s.code(Person{SiteID: v.SiteID, Owner: v.Owner, Name: v.Name, Account: v.Account}, linkTTL)
	return s.Address + "/app/#" + url.Values{"login": {code}, "to": {path}}.Encode()
}

// Resume 见 platform.Service.Resume。
func (s *Service) Resume(v platform.Visitor, payload string) string {
	s.mu.Lock()
	e, ok := s.links[payload]
	s.mu.Unlock()
	if !ok || e.value.siteID != v.SiteID || !time.Now().Before(e.expires) || s.Address == "" {
		return ""
	}
	return s.Login(v, e.value.path)
}

// Viewer 是登录的人看用户或网站的应用时的身份。
func (p Person) Viewer(audience string) sdk.Viewer {
	return sdk.Viewer{Audience: audience, SiteID: p.SiteID, UserID: p.Owner, Name: p.Name, Admin: p.Admin}
}

// In 是他在一个聊天室里的身份。
func (p Person) In(room Room) sdk.Viewer {
	v := p.Viewer(sdk.ForRoom)
	v.RoomID, v.RoomName, v.Manage = room.ID, room.Name, room.Manage
	return v
}
