// Package platform 让 MofuBot 出现在网站以外的聊天平台上，每个账号可以有自己的人设。
//
// 每个平台只实现收发消息的 adapter。人设、记忆、发言方式和权限都由 chat 处理，与网站的聊天室相同。
package platform

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/broker"
	"github.com/VOD-Studio/mofubot/internal/chat"
	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/internal/secret"
	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

// ErrInvalid 表示平台设置不合法。
var ErrInvalid = errors.New("平台设置无效")

// ErrRefused 表示平台拒绝了请求，说明可以直接给管理员看。
var ErrRefused = errors.New("平台没有接受")

// keep 是读取设置时密钥的占位，原样提交表示不修改。
const keep = "••••••"

// 谁可以私聊。
const (
	DirectAll = "all"
	// DirectLinked 只回复绑定了网站账号的人。
	DirectLinked = "linked"
	DirectNone   = "none"
)

// Profile 的取值。
const (
	ProfileOn  = "on"
	ProfileOff = "off"
)

// Field 是接入一个平台要填写的一项。
type Field struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Help  string `json:"help"`
	// Secret 的内容保存后不再显示。
	Secret   bool `json:"secret"`
	Optional bool `json:"optional"`
}

// Kind 是一种可以接入的平台。
type Kind struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Brief 用几个字说明能在哪里聊，列出平台时使用。
	Brief string `json:"brief"`
	Help  string `json:"help"`
	// Steps 是接入前在平台上要做的事。
	Steps  []string `json:"steps"`
	Fields []Field  `json:"fields"`
	// Scan 表示用手机扫码接入，不需要填写。
	Scan bool `json:"scan"`
	// Key 表示由 MofuBot 生成密钥，交给外部程序使用。
	Key       bool      `json:"key"`
	Abilities abilities `json:"abilities"`

	open func(s *Service, a Account) adapter
}

var kinds = []Kind{
	{
		ID: "telegram", Label: "Telegram", Brief: "私聊和群", Help: "私聊和群都能用，不需要公网地址。",
		Steps: []string{"在 Telegram 里打开 @BotFather", "发送 /newbot，跟着取名字", "把它给的令牌贴到下面"},
		Fields: []Field{
			{ID: "token", Label: "令牌", Help: "形如 123456:ABC-DEF", Secret: true},
			{ID: "base_url", Label: "接口地址", Help: "服务器不能直接访问 Telegram 时，填写你的反向代理地址", Optional: true},
		},
		open: func(s *Service, a Account) adapter { return s.telegramAccount(a) },
	},
	{
		ID: "qq", Label: "QQ", Brief: "私聊，群里要 @", Help: "使用 QQ 开放平台的官方机器人。",
		Steps: []string{"在 q.qq.com 注册并创建机器人，申请群聊和单聊权限", "在「开发设置」里把服务器地址加入 IP 白名单", "复制 AppID 和 AppSecret 填在下面"},
		Fields: []Field{
			{ID: "app_id", Label: "AppID"},
			{ID: "app_secret", Label: "AppSecret", Secret: true},
		},
		open: func(_ *Service, a Account) adapter { return newQQ(a.Config) },
	},
	{
		ID: "weixin", Label: "微信", Brief: "私聊", Help: "用微信扫码授权，只支持私聊。", Steps: []string{}, Fields: []Field{}, Scan: true,
		open: func(s *Service, a Account) adapter { return newWeixin(a.Config, s.Version) },
	},
	{
		ID: "api", Label: "对外接口", Brief: "接自己的程序", Help: "让自己写的程序或其他聊天软件的机器人用密钥收发消息。", Steps: []string{}, Fields: []Field{}, Key: true,
		open: func(s *Service, a Account) adapter { return &api{id: a.ID, broker: s.Broker} },
	},
}

// Kinds 列出可以接入的平台。
func Kinds() []Kind {
	list := slices.Clone(kinds)
	for i := range list {
		list[i].Abilities = list[i].open(&Service{}, Account{}).abilities()
	}
	return list
}

func kind(id string) *Kind {
	if i := slices.IndexFunc(kinds, func(k Kind) bool { return k.ID == id }); i >= 0 {
		return &kinds[i]
	}
	return nil
}

// Account 是一个平台账号。
type Account struct {
	ID     string `json:"id"`
	SiteID string `json:"site_id"`
	Kind   string `json:"kind"`
	// Name 由管理员填写，用来区分同一平台的多个账号。
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	// Direct 是谁可以私聊。
	Direct string `json:"direct"`
	Groups bool   `json:"groups"`
	// Paused 只由 PauseTelegram 改变，普通保存不改变它。
	Paused bool `json:"paused,omitempty"`
	// Stickers 与 Remember 决定是否收集这里的表情、记住聊过的事。
	Stickers bool `json:"stickers"`
	Remember bool `json:"remember"`
	// DayMessages 与 DayPictures 是每人每天最多回应的消息数和画的图数，0 表示不限。
	DayMessages int `json:"day_messages"`
	DayPictures int `json:"day_pictures"`
	// PersonaID 为空时跟着网站，PersonaSince 是换成它的时间。
	PersonaID    string    `json:"persona_id"`
	PersonaSince time.Time `json:"-"`
	// Profile 决定平台上的名字、头像和简介是否跟着机器人，为 ProfileOn 或 ProfileOff。
	// 空表示新接入的账号还没有决定，连上后没有自己写过资料的才跟着。
	Profile string `json:"profile"`
	// Hidden 是不放进命令菜单的命令，照样能用。
	Hidden []string `json:"hidden"`
	// Config 的含义由平台决定，读取时密钥已经隐去。
	Config    map[string]string `json:"config"`
	CreatedAt time.Time         `json:"created_at"`

	// manager 是代建它的账号，只在新增时使用。
	manager string
}

// managerKey 是 Config 里代建它的账号，不显示在后台。
const managerKey = "manager"

// 连接情况。
const (
	stateOff        = "off"
	stateConnecting = "connecting"
	stateOnline     = "online"
	stateError      = "error"
)

// Status 是账号的连接情况。
type Status struct {
	State string `json:"state"`
	// Name 是它在平台上的名字。
	Name string `json:"name"`
	Hint string `json:"hint"`
	// Error 是最近一次断开的原因，连上之后清空。
	Error string `json:"error"`
	// Bot 是它在平台上现在的资料，平台不提供时为空。
	Bot *Bot `json:"bot,omitempty"`
}

// Bot 是机器人在平台上的资料。
type Bot struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	About    string `json:"about"`
	Avatar   string `json:"avatar"`
	// ReadsAll 表示群里的话都看得到，不只是 @ 它和回复它的。
	ReadsAll bool `json:"reads_all"`
	// OwnMenu 表示管理员在平台上自己写过命令菜单，MofuBot 不去改它。
	OwnMenu bool `json:"own_menu"`
	// Problem 是资料没有换成功的原因。
	Problem string `json:"problem"`
}

// View 是后台看到的平台账号。
type View struct {
	Account
	Status Status  `json:"status"`
	Links  []Link  `json:"links"`
	Alerts []Alert `json:"alerts,omitempty"`
	// Managed 表示由另一个机器人代建，令牌可以自动更换。
	Managed bool `json:"managed"`
}

// running 是一个正在使用的账号。
type running struct {
	adapter adapter
	cancel  context.CancelFunc
	done    chan struct{}

	mu      sync.Mutex
	account Account
	status  Status
	// told 记录提醒过谁去绑定，避免每句话都提醒。
	told map[string]time.Time
}

func (r *running) view() (Account, Status) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.account, r.status
}

// Service 管理平台账号，并把消息交给 chat。
type Service struct {
	DB    *store.DB
	Box   *secret.Box
	Sites *site.Service
	Chat  *chat.Service
	// Settings 用来得知网站的人设。
	Settings *settings.Service
	// Broker 只用于对外接口的消息队列，以账号编号区分。
	Broker  *broker.Broker
	Version string
	// WeixinURL 覆盖微信扫码接口的地址，默认使用官方的。
	WeixinURL string
	// Resume 给出从群里点过来的人打开应用的网址，payload 是 Start 用的那一段，过期时为空。
	Resume func(v Visitor, payload string) VisitLink
	// Backoff 是第一次重连前的等待时间，默认 2 秒。
	Backoff time.Duration
	// Tap 把插件的按钮交给插件，Moved 告诉插件群成员的变化。
	Tap   func(ctx context.Context, p plugin.PressParams) plugin.PressResult
	Moved func(ctx context.Context, p plugin.MemberParams)
	// OnState 在平台账号上线或断线时通知宿主，不能阻塞。
	OnState func(siteID, accountID, kind, name string, online bool)

	// reloading 保证同时只有一次启停。
	reloading sync.Mutex
	mu        sync.Mutex
	ctx       context.Context
	running   map[string]*running
	codes     map[string]code
	asks      map[string]asked
	logins    map[string]*login
	births    map[string]*birth
}

var _ chat.Outlet = (*Service)(nil)

// Run 连接全部启用的平台，直到 ctx 取消。
func (s *Service) Run(ctx context.Context) {
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
	if err := s.Reload(ctx); err != nil {
		slog.Error("连接聊天平台失败", "error", err)
	}
	<-ctx.Done()
	s.mu.Lock()
	list := slices.Collect(maps.Values(s.running))
	s.mu.Unlock()
	for _, r := range list {
		<-r.done
	}
}

// Reload 按当前设置启动、停止或重启平台账号。网站停用或删除之后也要调用。
func (s *Service) Reload(ctx context.Context) error {
	s.reloading.Lock()
	defer s.reloading.Unlock()
	list, err := s.accounts(ctx, `p.enabled = 1 AND EXISTS (SELECT 1 FROM sites WHERE id = p.site_id AND enabled = 1)`)
	if err != nil {
		return err
	}
	wanted := map[string]Account{}
	for _, a := range list {
		wanted[a.ID] = a
	}
	s.mu.Lock()
	root := s.ctx
	var stopped []*running
	for id, r := range s.running {
		now, _ := r.view()
		if a, ok := wanted[id]; ok && reflect.DeepEqual(a.Config, now.Config) {
			r.mu.Lock()
			r.account = a // 名称、权限和人设不影响连接
			r.mu.Unlock()
			r.refresh()
			delete(wanted, id)
			continue
		}
		r.cancel()
		stopped = append(stopped, r)
		delete(s.running, id)
	}
	s.mu.Unlock()
	for _, r := range stopped {
		<-r.done // 同一个账号不能有两个连接
	}
	if root == nil {
		return nil // 还没有开始运行
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running == nil {
		s.running = map[string]*running{}
	}
	for id, a := range wanted {
		runCtx, cancel := context.WithCancel(root)
		r := &running{adapter: kind(a.Kind).open(s, a), cancel: cancel, done: make(chan struct{}), account: a, status: Status{State: stateConnecting}, told: map[string]time.Time{}}
		s.running[id] = r
		go func() {
			defer close(r.done)
			s.maintain(runCtx, r)
		}()
	}
	return nil
}

// refresher 是会把资料和菜单同步到平台上的账号。
type refresher interface{ refresh() }

func (r *running) refresh() {
	if a, ok := r.adapter.(refresher); ok {
		a.refresh()
	}
}

// Refresh 在机器人的资料变化后调用，让各个平台马上跟着换。
func (s *Service) Refresh() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.running {
		r.refresh()
	}
}

const (
	firstBackoff = 2 * time.Second
	maxBackoff   = 5 * time.Minute
)

// maintain 保持一个账号的连接，断开后逐渐拉长间隔重试。各账号互不影响。
func (s *Service) maintain(ctx context.Context, r *running) {
	first := s.Backoff
	if first <= 0 {
		first = firstBackoff
	}
	backoff := first
	for ctx.Err() == nil {
		connected := time.Time{}
		err := s.connect(ctx, r, func() { connected = time.Now() })
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			err = errors.New("连接已经断开")
		}
		if !connected.IsZero() && time.Since(connected) > time.Minute {
			backoff = first
		}
		delay := backoff
		if _, ok := errors.AsType[permanentError](err); ok {
			delay = maxBackoff
		}
		backoff = min(backoff*2, maxBackoff)
		account, _ := r.view()
		slog.Warn(fmt.Sprintf("连接断开，%s后重试", span(delay)), "platform", kind(account.Kind).Label, "name", account.Name, "account", account.ID, "error", err)
		r.mu.Lock()
		wasOnline := r.status.State == stateOnline
		r.status.State, r.status.Error = stateError, clip(err.Error(), 300)
		r.mu.Unlock()
		if wasOnline && s.OnState != nil {
			s.OnState(account.SiteID, account.ID, account.Kind, account.Name, false)
		}
		wait(ctx, delay)
	}
}

// span 是日志里的一段时间。
func span(d time.Duration) string {
	if d >= time.Minute {
		return fmt.Sprintf("%d 分钟", int(d.Round(time.Minute)/time.Minute))
	}
	return fmt.Sprintf("%d 秒", max(int(d.Round(time.Second)/time.Second), 1))
}

func (s *Service) connect(ctx context.Context, r *running, connected func()) (err error) {
	defer func() {
		// 平台返回的内容不可信，一个平台出错不能影响其他平台和网站。
		if v := recover(); v != nil {
			err = fmt.Errorf("处理平台消息时崩溃: %v", v)
		}
	}()
	account, _ := r.view()
	state, err := s.state(ctx, account.ID)
	if err != nil {
		return err
	}
	return r.adapter.run(ctx, host{
		state: state,
		ready: func(name, hint string) {
			connected()
			r.mu.Lock()
			becameOnline := r.status.State != stateOnline
			if becameOnline {
				slog.Info("连上了", "platform", kind(account.Kind).Label, "name", account.Name, "account", account.ID)
			}
			r.status.State, r.status.Error = stateOnline, ""
			if name != "" || hint != "" {
				r.status.Name, r.status.Hint = name, hint
			}
			r.mu.Unlock()
			if becameOnline && s.OnState != nil {
				s.OnState(account.SiteID, account.ID, account.Kind, account.Name, true)
			}
		},
		save: func(v any) {
			if err := s.saveState(ctx, account.ID, v); err != nil && ctx.Err() == nil {
				slog.Warn("保存平台状态失败", "platform", account.Kind, "error", err)
			}
		},
		receive: func(ctx context.Context, in protocol.ChatIncoming, full *plugin.ChatMessage) error {
			return s.receive(ctx, r, in, full)
		},
		tap: func(ctx context.Context, room, message string, person plugin.ChatPerson, data string) plugin.PressResult {
			return s.tap(ctx, r, room, message, person, data)
		},
		moved: func(ctx context.Context, room string, change plugin.MemberParams) { s.moved(ctx, r, room, change) },
		press: func(ctx context.Context, room, person, handle, data string) error {
			return s.press(ctx, r, room, person, handle, data)
		},
		commands: func(ctx context.Context, direct, managers bool) ([]protocol.ChatCommand, error) {
			now, _ := r.view()
			return s.commands(ctx, now, direct, managers)
		},
		renameRoom: func(ctx context.Context, room, name string) error {
			_, err := s.DB.Write.ExecContext(ctx, `UPDATE chat_rooms SET name = ? WHERE site_id = ? AND id = ?`, clip(name, 80), account.SiteID, roomID(account.ID, room))
			return err
		},
		look: func(ctx context.Context) (look, error) {
			now, _ := r.view()
			p, err := s.Chat.Persona(ctx, now.SiteID, roomID(now.ID, ""))
			return look{Profile: now.Profile, Name: p.Name, About: p.Greeting, Avatar: p.Avatar, Hidden: now.Hidden}, err
		},
		decide: func(ctx context.Context, profile string) error {
			if _, err := s.DB.Write.ExecContext(ctx, `UPDATE platforms SET profile = ? WHERE id = ? AND profile = ''`, profile, account.ID); err != nil {
				return err
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.account.Profile == "" {
				r.account.Profile = profile
			}
			return nil
		},
		bot: func(b Bot) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.status.Bot = &b
		},
		managed: func(id int64, username string) { go s.born(ctx, r, id, username) },
	})
}

func (s *Service) commands(ctx context.Context, a Account, direct, managers bool) ([]protocol.ChatCommand, error) {
	list, err := s.Chat.Menu(ctx, a.SiteID, protocol.ChatCommandsRequest{Room: protocol.ChatRoom{ID: roomID(a.ID, ""), Direct: direct}}, managers)
	if err != nil || !direct || a.Direct == DirectNone {
		return list, err
	}
	current, err := s.Sites.Get(ctx, a.SiteID)
	if err != nil || current.Hello.Name == "" {
		return list, err
	}
	return append(list, protocol.ChatCommand{
		Name: "bind", Description: "绑定" + current.Hello.Name + "的账号",
		Locales: map[string]string{"en": "Link your " + current.Hello.Name + " account", "ja": current.Hello.Name + "のアカウントと連携します"},
	}), nil
}

// Menu 列出账号上能用的命令，私聊和群里的合在一起。只有网站管理员能用的不会出现在平台的菜单里，也不列出。
func (s *Service) Menu(ctx context.Context, siteID, id string) ([]protocol.ChatCommand, error) {
	a, err := s.account(ctx, siteID, id)
	if err != nil {
		return nil, err
	}
	out := []protocol.ChatCommand{}
	for _, scope := range menuScopes {
		list, err := s.commands(ctx, *a, scope.direct, scope.managers)
		if err != nil {
			return nil, err
		}
		for _, c := range list {
			if !c.Admin && !slices.ContainsFunc(out, func(v protocol.ChatCommand) bool { return v.Name == c.Name }) {
				out = append(out, c)
			}
		}
	}
	return out, nil
}

func (s *Service) state(ctx context.Context, id string) (json.RawMessage, error) {
	var sealed string
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT state FROM platforms WHERE id = ?`, id).Scan(&sealed); err != nil || sealed == "" {
		return nil, err
	}
	raw, err := s.Box.Open(sealed)
	return json.RawMessage(raw), err
}

func (s *Service) saveState(ctx context.Context, id string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.DB.Write.ExecContext(ctx, `UPDATE platforms SET state = ? WHERE id = ?`, s.Box.Seal(string(raw)), id)
	return err
}

func roomID(account, room string) string { return chat.ExternalPrefix + account + ":" + room }

func (s *Service) find(id string) (r *running, room string) {
	account, room, _ := strings.Cut(strings.TrimPrefix(id, chat.ExternalPrefix), ":")
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running[account], room
}

const maxText = 8000

// receive 把平台上的一条消息交给 chat。
func (s *Service) receive(ctx context.Context, r *running, in protocol.ChatIncoming, full *plugin.ChatMessage) error {
	account, _ := r.view()
	if account.Paused {
		return nil
	}
	room, person := in.Room.ID, in.Message.Sender.ID
	if room == "" || (person == "" && !in.Message.Deleted) {
		return fmt.Errorf("%w: 需要聊天室和发言者的编号", ErrInvalid)
	}
	if in.Room.Direct && account.Direct == DirectNone {
		return nil // 绑定也停
	}
	edited := full != nil && full.Edited
	if !in.Message.Deleted && !in.Message.Sender.Automated {
		// 改以前的消息不是新的要求，私聊里改成命令也不执行。群里只会作废被人看到的验证码，照常处理。
		if !edited || !in.Room.Direct {
			if handled, err := s.command(ctx, r, account, in); handled || err != nil {
				return err
			}
		}
		if !in.Room.Direct && !account.Groups {
			return nil
		}
		if in.Room.Direct && account.Direct != DirectAll {
			owner, err := s.owner(ctx, account.ID, person)
			if err != nil {
				return err
			}
			if owner == "" && edited {
				return nil
			}
			if owner == "" {
				return s.invite(ctx, r, room, person)
			}
		}
	}
	in.Room.ID, in.Room.Comments = roomID(account.ID, room), false
	in.Room.Name = clip(in.Room.Name, 80)
	// 只有接入网站可以标明对端群归属和网站的功能限制。
	in.Peer, in.FunctionNotes = "", ""
	// 不同平台的编号可能相同，加上平台避免认成同一个人。
	in.Message.Sender = protocol.ChatSender{ID: account.Kind + ":" + person, Name: clip(in.Message.Sender.Name, 80), Automated: in.Message.Sender.Automated}
	if in.Message.Sender.Name == "" {
		in.Message.Sender.Name = "用户 " + tail(person)
	}
	in.Message.Text = clip(in.Message.Text, maxText)
	if full != nil {
		full.ID, full.RoomName, full.Direct = in.Message.ID, in.Room.Name, in.Room.Direct
		full.GroupID = roomID(account.ID, cmp.Or(full.GroupID, room))
		full.Sender.ID, full.Sender.Name = in.Message.Sender.ID, in.Message.Sender.Name
		if f := full.Forward; f != nil && f.ID != "" {
			f.ID = account.Kind + ":" + f.ID
		}
	}
	current, err := s.Sites.Get(ctx, account.SiteID)
	if err != nil {
		return err
	}
	if err := s.Chat.ReceiveFull(ctx, current, in, full); err != nil {
		if errors.Is(err, chat.ErrInvalid) && account.Kind != "api" {
			// 再领取一次也还是这样，略过它才能收到后面的。
			slog.Warn("略过无法处理的平台消息", "platform", account.Kind, "error", err)
			return nil
		}
		return err
	}
	return nil
}

// Reach 见 chat.Outlet。
func (s *Service) Reach(id string) chat.Reach {
	r, room := s.find(id)
	if r == nil {
		account, _, _ := strings.Cut(strings.TrimPrefix(id, chat.ExternalPrefix), ":")
		var a Account
		var since int64
		if err := s.DB.Read.QueryRow(`SELECT kind, name, persona_id, persona_since, remember FROM platforms WHERE id = ?`, account).Scan(&a.Kind, &a.Name, &a.PersonaID, &since, &a.Remember); err != nil {
			return chat.Reach{Platform: "其他平台"}
		}
		return chat.Reach{Platform: label(a), Persona: a.PersonaID, PersonaSince: moment(since), Remember: a.Remember}
	}
	account, status := r.view()
	can := r.adapter.abilities()
	return chat.Reach{Platform: label(account), Online: !account.Paused && status.State == stateOnline && r.adapter.reachable(room), Pictures: can.Pictures, Voice: can.Voice, Files: can.Files, Persona: account.PersonaID, PersonaSince: account.PersonaSince, Stickers: account.Stickers, Remember: account.Remember}
}

// label 是告诉模型和后台的平台名称。对外接口用管理员取的名字，它说明了消息从哪里来。
func label(a Account) string {
	if k := kind(a.Kind); k != nil && !k.Key {
		return k.Label
	}
	return a.Name
}

// Send 见 chat.Outlet。
func (s *Service) Send(ctx context.Context, siteID string, out protocol.ChatOutgoing) error {
	return s.SendRich(ctx, siteID, out, false, false, nil)
}

// SendRich 见 chat.RichOutlet，支持富文本、关闭链接预览与网址按钮。
func (s *Service) SendRich(ctx context.Context, siteID string, out protocol.ChatOutgoing, rich, noPreview bool, replyButtons [][]assistant.ReplyButton) error {
	r, room := s.find(out.RoomID)
	if r == nil {
		return broker.ErrOffline
	}
	account, status := r.view()
	if account.SiteID != siteID || status.State != stateOnline {
		return broker.ErrOffline
	}
	if account.Paused {
		return errPaused
	}
	full := out.RoomID
	out.RoomID = room
	if out.Typing {
		if _, err := r.adapter.send(ctx, outgoing{ChatOutgoing: out}); err != nil {
			slog.Debug("显示正在输入失败", "platform", account.Kind, "error", err)
		}
		return nil // 只是一个提示，不影响后面的消息
	}
	var buttons [][]button
	if r.adapter.abilities().Buttons {
		for _, row := range replyButtons {
			var line []button
			for _, b := range row {
				if b.Text != "" && b.URL != "" {
					line = append(line, button{Text: clip(b.Text, 60), URL: b.URL})
				}
			}
			if len(line) > 0 {
				buttons = append(buttons, line)
			}
		}
	} else {
		for _, row := range replyButtons {
			for _, b := range row {
				if b.Text != "" && b.URL != "" {
					if out.Text != "" {
						out.Text += "\n"
					}
					out.Text += b.Text + "：" + b.URL
				}
			}
		}
	}
	text, names, err := s.names(ctx, account, full, out.Text, nil)
	if err != nil {
		return err
	}
	out.Text = text
	parts := split(out.Text)
	for i, text := range parts {
		part := out
		part.Text = text
		if i > 0 {
			part = protocol.ChatOutgoing{ID: fmt.Sprintf("%s_%d", out.ID, i), RoomID: room, Text: text}
		}
		msg := outgoing{ChatOutgoing: part, names: names, rich: rich, noPreview: noPreview}
		if i == len(parts)-1 {
			msg.buttons = buttons
		}
		id, err := r.adapter.send(ctx, msg)
		if err != nil {
			return err
		}
		if err := s.remember(ctx, siteID, full, id, msg); err != nil {
			return err
		}
	}
	return nil
}

// names 把文字里的 @ 换成平台自己的编号，并找出他们的名字。known 是调用方已经知道的。
func (s *Service) names(ctx context.Context, account Account, room, text string, known []plugin.ChatPerson) (string, map[string]string, error) {
	names := map[string]string{}
	prefix := account.Kind + ":"
	for _, m := range mentioned.FindAllStringSubmatch(text, -1) {
		var name string
		if i := slices.IndexFunc(known, func(p plugin.ChatPerson) bool { return p.ID == m[1] }); i >= 0 {
			name = known[i].Name
		} else if err := s.DB.Read.QueryRowContext(ctx, `SELECT sender_name FROM chat_messages WHERE site_id = ? AND room_id = ? AND sender_id = ? ORDER BY seq DESC LIMIT 1`, account.SiteID, room, m[1]).Scan(&name); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", nil, err
		}
		names[strings.TrimPrefix(m[1], prefix)] = name
	}
	return strings.ReplaceAll(text, "<@"+prefix, "<@"), names, nil
}

// maxPiece 是一条消息的字数，各平台的上限不同，取都能发出的长度。
const maxPiece = 1500

// split 把太长的文字分成几条，尽量在换行处断开。至少返回一条。
func split(text string) (out []string) {
	for utf8.RuneCountInString(text) > maxPiece {
		head := string([]rune(text)[:maxPiece])
		if i := strings.LastIndex(head, "\n"); i > len(head)/2 {
			head = head[:i]
		}
		out, text = append(out, head), strings.TrimPrefix(text[len(head):], "\n")
	}
	return append(out, text)
}

// remember 把发出去的话记进聊天室。网站会转交 MofuBot 自己的发言，平台不会。
func (s *Service) remember(ctx context.Context, siteID, room, id string, out outgoing) error {
	if id == "" {
		id = out.ID
	}
	var direct bool
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT direct FROM chat_rooms WHERE site_id = ? AND id = ?`, siteID, room).Scan(&direct); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil // 绑定的回复等，不属于聊天记录
		}
		return err
	}
	current, err := s.Sites.Get(ctx, siteID)
	if err != nil {
		return err
	}
	text := out.plain()
	switch {
	case out.Sticker != "":
		text = "［表情包］"
	case out.Image != "":
		text = "［图片］"
	case out.File != nil:
		label := "［文件：" + protocol.CleanFileName(out.File.Name) + "］"
		if text != "" {
			text += "\n" + label
		} else {
			text = label
		}
	}
	return s.Chat.Receive(ctx, current, protocol.ChatIncoming{Room: protocol.ChatRoom{ID: room, Direct: direct}, Message: protocol.ChatMessage{
		ID: id, Sender: protocol.ChatSender{ID: "mofubot", Name: "MofuBot", Self: true}, Text: text, ReplyTo: out.ReplyTo,
	}})
}

// Owner 见 chat.Outlet。
func (s *Service) Owner(ctx context.Context, room, person string) string {
	r, _ := s.find(room)
	if r == nil {
		return ""
	}
	account, _ := r.view()
	owner, err := s.owner(ctx, account.ID, strings.TrimPrefix(person, account.Kind+":"))
	if err != nil {
		slog.Warn("读取绑定的账号失败", "error", err)
	}
	return owner
}

// accounts 返回符合条件的账号，包含密钥。
func (s *Service) accounts(ctx context.Context, where string, args ...any) ([]Account, error) {
	return store.Query(ctx, s.DB.Read, func(rows *sql.Rows) (a Account, err error) {
		var sealed, hidden string
		var created, since int64
		if err = rows.Scan(&a.ID, &a.SiteID, &a.Kind, &a.Name, &a.Enabled, &a.Direct, &a.Groups, &a.Paused, &a.Stickers, &a.Remember, &a.DayMessages, &a.DayPictures, &a.PersonaID, &since, &a.Profile, &hidden, &sealed, &created); err != nil {
			return a, err
		}
		if kind(a.Kind) == nil {
			return a, fmt.Errorf("不认识的平台 %q", a.Kind)
		}
		a.CreatedAt, a.PersonaSince = time.Unix(created, 0).UTC(), moment(since)
		if err = json.Unmarshal([]byte(hidden), &a.Hidden); err != nil {
			return a, err
		}
		raw, err := s.Box.Open(sealed)
		if err != nil {
			return a, err
		}
		return a, json.Unmarshal([]byte(raw), &a.Config)
	}, `SELECT p.id, p.site_id, p.kind, p.name, p.enabled, p.direct, p.groups, p.paused, p.stickers, p.remember, p.day_messages, p.day_pictures, p.persona_id, p.persona_since, p.profile, p.hidden, p.config, p.created_at FROM platforms p WHERE `+where+` ORDER BY p.created_at, p.id`, args...)
}

func (s *Service) account(ctx context.Context, siteID, id string) (*Account, error) {
	list, err := s.accounts(ctx, `p.site_id = ? AND p.id = ?`, siteID, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, store.ErrNotFound
	}
	return &list[0], nil
}

// moment 读出保存的时间，0 表示没有。
func moment(unix int64) time.Time {
	if unix == 0 {
		return time.Time{}
	}
	return time.Unix(unix, 0).UTC()
}

// List 列出网站的平台账号，密钥已经隐去。
func (s *Service) List(ctx context.Context, siteID string) ([]View, error) {
	return s.views(ctx, `p.site_id = ?`, siteID)
}

// All 列出全部网站的平台账号，密钥已经隐去。
func (s *Service) All(ctx context.Context) ([]View, error) { return s.views(ctx, `1 = 1`) }

func (s *Service) views(ctx context.Context, where string, args ...any) ([]View, error) {
	list, err := s.accounts(ctx, where, args...)
	if err != nil {
		return nil, err
	}
	out := make([]View, len(list))
	for i, a := range list {
		if out[i], err = s.view(ctx, a); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) view(ctx context.Context, a Account) (View, error) {
	v := View{Account: a, Status: Status{State: stateOff}}
	s.mu.Lock()
	r := s.running[a.ID]
	s.mu.Unlock()
	if r != nil {
		_, v.Status = r.view()
		if a.Kind == "api" && v.Status.State == stateOnline && !r.adapter.reachable("") {
			v.Status.State = stateConnecting // 等程序来取消息
		}
	}
	config := map[string]string{}
	for _, f := range kind(a.Kind).Fields {
		config[f.ID] = a.Config[f.ID]
		if f.Secret && config[f.ID] != "" {
			config[f.ID] = keep
		}
	}
	v.Config, v.Managed = config, a.Config[managerKey] != ""
	var err error
	v.Links, err = s.links(ctx, a.ID)
	if err == nil && a.Kind == "telegram" {
		v.Alerts, err = s.telegramAlerts(ctx, a.ID)
	}
	return v, err
}

// Save 新增或修改账号。key 只在新增对外接口时返回，之后无法再次查看。
func (s *Service) Save(ctx context.Context, siteID string, in Account) (v *View, key string, err error) {
	k := kind(in.Kind)
	in.Name = strings.TrimSpace(in.Name)
	switch {
	case k == nil:
		return nil, "", fmt.Errorf("%w: 不支持这个平台", ErrInvalid)
	case in.Name == "" || utf8.RuneCountInString(in.Name) > 40:
		return nil, "", fmt.Errorf("%w: 名称必须为 1-40 字", ErrInvalid)
	case in.Direct != DirectAll && in.Direct != DirectLinked && in.Direct != DirectNone:
		return nil, "", fmt.Errorf("%w: 私聊范围不正确", ErrInvalid)
	case in.DayMessages < 0 || in.DayMessages > maxDaily || in.DayPictures < 0 || in.DayPictures > maxDaily:
		return nil, "", fmt.Errorf("%w: 每人每天最多需为 0-%d", ErrInvalid, maxDaily)
	case in.Profile != "" && in.Profile != ProfileOn && in.Profile != ProfileOff:
		return nil, "", fmt.Errorf("%w: 资料的选项不正确", ErrInvalid)
	case len(in.Hidden) > 200:
		return nil, "", fmt.Errorf("%w: 最多隐藏 200 个命令", ErrInvalid)
	}
	in.SiteID = siteID
	config := map[string]string{}
	if in.manager != "" {
		config[managerKey] = in.manager
	}
	if in.ID != "" {
		old, err := s.account(ctx, siteID, in.ID)
		if err != nil {
			return nil, "", err
		}
		if old.Kind != in.Kind {
			return nil, "", fmt.Errorf("%w: 不能改成另一个平台", ErrInvalid)
		}
		config = old.Config
		in.Profile = cmp.Or(in.Profile, old.Profile)
		if in.PersonaSince, err = s.since(ctx, *old, in.PersonaID); err != nil {
			return nil, "", err
		}
	} else if k.Scan {
		return nil, "", fmt.Errorf("%w: 这个平台需要扫码接入", ErrInvalid)
	}
	before := maps.Clone(config)
	for _, f := range k.Fields {
		value := strings.TrimSpace(in.Config[f.ID])
		if f.Secret && value == keep {
			value = config[f.ID]
		}
		if value == "" && !f.Optional {
			return nil, "", fmt.Errorf("%w: 需要填写%s", ErrInvalid, f.Label)
		}
		if f.ID == "base_url" && value != "" && !strings.HasPrefix(value, "https://") && !strings.HasPrefix(value, "http://") {
			return nil, "", fmt.Errorf("%w: %s必须以 http:// 或 https:// 开头", ErrInvalid, f.Label)
		}
		config[f.ID] = value
	}
	if in.ID == "" {
		in.ID = store.NewID("pf")
		if k.Key {
			key, config["key"] = newKey(in.ID)
		}
	}
	in.Config = config
	if v, err = s.write(ctx, in, !maps.Equal(before, config)); err != nil {
		return nil, "", err
	}
	return v, key, nil
}

// since 返回账号换成人设 id 之后，从什么时候起是这个人设。网站本来就是这个人设时接着算，聊天记录里的名字没有变。
func (s *Service) since(ctx context.Context, old Account, id string) (time.Time, error) {
	if id == old.PersonaID || id == "" {
		return old.PersonaSince, nil
	}
	now, from := old.PersonaID, old.PersonaSince
	if now == "" {
		config, err := s.Settings.Get(ctx, old.SiteID)
		if err != nil {
			return time.Time{}, err
		}
		now, from = cmp.Or(config.PersonaID, persona.Default().ID), config.PersonaSince
	}
	if now == id {
		return from, nil
	}
	return time.Now(), nil
}

// ReplacePersona 把用着旧人设的账号都换成新的，id 为空时跟着网站。
func (s *Service) ReplacePersona(ctx context.Context, old, id string) error {
	list, err := s.accounts(ctx, `p.persona_id = ? AND p.persona_id <> ''`, old)
	if err != nil || len(list) == 0 {
		return err
	}
	for _, a := range list {
		since, err := s.since(ctx, a, id)
		if err != nil {
			return err
		}
		if _, err := s.DB.Write.ExecContext(ctx, `UPDATE platforms SET persona_id = ?, persona_since = ? WHERE id = ?`, id, max(since.Unix(), 0), a.ID); err != nil {
			return err
		}
	}
	return s.Reload(ctx)
}

// write 保存账号并立即生效。changed 表示换了平台账号，收到哪里了等状态要重新开始。
func (s *Service) write(ctx context.Context, a Account, changed bool) (*View, error) {
	raw, err := json.Marshal(a.Config)
	if err != nil {
		return nil, err
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now()
	}
	hidden, err := json.Marshal(append([]string{}, a.Hidden...))
	if err != nil {
		return nil, err
	}
	if _, err := s.DB.Write.ExecContext(ctx, `INSERT INTO platforms (id, site_id, kind, name, enabled, direct, groups, stickers, remember, day_messages, day_pictures, persona_id, persona_since, profile, hidden, config, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, enabled = excluded.enabled, direct = excluded.direct, groups = excluded.groups, stickers = excluded.stickers, remember = excluded.remember, day_messages = excluded.day_messages, day_pictures = excluded.day_pictures, persona_id = excluded.persona_id, persona_since = excluded.persona_since, profile = excluded.profile, hidden = excluded.hidden, config = excluded.config, state = CASE WHEN ? THEN '' ELSE state END`,
		a.ID, a.SiteID, a.Kind, a.Name, a.Enabled, a.Direct, a.Groups, a.Stickers, a.Remember, a.DayMessages, a.DayPictures, a.PersonaID, max(a.PersonaSince.Unix(), 0), a.Profile, string(hidden), s.Box.Seal(string(raw)), a.CreatedAt.Unix(), changed); err != nil {
		return nil, err
	}
	if err := s.Reload(ctx); err != nil {
		return nil, err
	}
	saved, err := s.account(ctx, a.SiteID, a.ID)
	if err != nil {
		return nil, err
	}
	v, err := s.view(ctx, *saved)
	return &v, err
}

// Delete 断开并删除账号，以及它的聊天室、聊天记录和记忆。
func (s *Service) Delete(ctx context.Context, siteID, id string) error {
	if err := store.MustAffect(s.DB.Write.ExecContext(ctx, `DELETE FROM platforms WHERE site_id = ? AND id = ?`, siteID, id)); err != nil {
		return err
	}
	if err := s.Reload(ctx); err != nil {
		return err
	}
	prefix := roomID(id, "")
	return s.DB.Tx(ctx, func(tx *sql.Tx) error {
		for _, query := range []string{
			`DELETE FROM chat_rooms WHERE site_id = ? AND substr(id, 1, ?) = ?`, // 消息随聊天室删除
			`DELETE FROM learned WHERE site_id = ? AND substr(room_id, 1, ?) = ?`,
			`DELETE FROM room_memories WHERE site_id = ? AND substr(room_id, 1, ?) = ?`,
		} {
			if _, err := tx.ExecContext(ctx, query, siteID, len(prefix), prefix); err != nil {
				return err
			}
		}
		return nil
	})
}

// RotateKey 更换对外接口的密钥，旧的立即失效。
func (s *Service) RotateKey(ctx context.Context, siteID, id string) (string, error) {
	a, err := s.account(ctx, siteID, id)
	if err != nil {
		return "", err
	}
	if !kind(a.Kind).Key {
		return "", fmt.Errorf("%w: 这个平台不使用密钥", ErrInvalid)
	}
	key, sum := newKey(id)
	a.Config["key"] = sum
	_, err = s.write(ctx, *a, false)
	return key, err
}

const keyPrefix = "mfp_"

// newKey 生成密钥，只保存它的摘要。
func newKey(id string) (key, sum string) {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	key = keyPrefix + strings.TrimPrefix(id, "pf_") + "_" + hex.EncodeToString(b)
	return key, digest(key)
}

func digest(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func (s *Service) byKey(key string) (*running, error) {
	id, _, _ := strings.Cut(strings.TrimPrefix(key, keyPrefix), "_")
	s.mu.Lock()
	r := s.running["pf_"+id]
	s.mu.Unlock()
	if r != nil {
		if a, _ := r.view(); a.Kind == "api" && subtle.ConstantTimeCompare([]byte(a.Config["key"]), []byte(digest(key))) == 1 {
			return r, nil
		}
	}
	return nil, site.ErrUnauthorized
}

// Accept 接收外部程序转交的一条消息。
func (s *Service) Accept(ctx context.Context, key string, in protocol.ChatIncoming) error {
	r, err := s.byKey(key)
	if err != nil {
		return err
	}
	if in.Message.Sender.Self {
		return nil // 发出去的话已经记下了
	}
	return s.receive(ctx, r, in, nil)
}

// Poll 让外部程序领取 MofuBot 要说的话。
func (s *Service) Poll(ctx context.Context, key string, wait time.Duration, limit int) ([]protocol.Event, error) {
	r, err := s.byKey(key)
	if err != nil {
		return nil, err
	}
	a, _ := r.view()
	return s.Broker.Poll(ctx, a.ID, wait, limit), nil
}
