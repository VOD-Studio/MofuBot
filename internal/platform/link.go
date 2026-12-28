package platform

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
)

// Link 是平台上的人与网站用户的对应关系。
type Link struct {
	Person string `json:"person"`
	Name   string `json:"name"`
	// Handle 是平台上的用户名，不含 @，可能为空。
	Handle string `json:"handle"`
	// Owner 是网站用户，写法与长期记忆相同。OwnerName 是他在网站上的名字，旧的绑定没有。
	Owner     string    `json:"owner"`
	OwnerName string    `json:"owner_name"`
	CreatedAt time.Time `json:"created_at"`
}

// code 是一个还没有使用的验证码，由网站用户本人取得。
type code struct {
	siteID, owner, name string
	expires             time.Time
}

// asked 是一次等着在平台上点头的绑定。验证码可能是别人发来的，因此要先让本人看到绑的是谁。
type asked struct {
	code
	person, personName, nonce string
}

const (
	codeLife = 10 * time.Minute

	yes = "绑定"
	no  = "不是我"
	// startLink 是 /start 的参数，从群里的按钮过来时使用。
	startLink = "bind"
)

// Linkable 实现 chat.Outlet。
func (s *Service) Linkable(ctx context.Context, siteID string) (exists bool, err error) {
	err = s.DB.Read.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM platforms WHERE site_id = ? AND enabled = 1 AND direct <> 'none')`, siteID).Scan(&exists)
	return exists, err
}

// Invite 见 chat.Outlet。
func (s *Service) Invite(ctx context.Context, current *site.Site, user protocol.ChatSender) (string, error) {
	if exists, err := s.Linkable(ctx, current.ID); err != nil || !exists {
		return "", err
	}
	if page := current.LinkPage(""); page != "" {
		return "在这里挑一个平台绑定：" + page, nil
	}
	channels, err := s.Channels(ctx, current, user.ID)
	if err != nil {
		return "", err
	}
	where := []string{}
	for _, c := range channels {
		if c.Available {
			where = append(where, c.Platform+" 的"+c.Name)
		}
	}
	if len(where) == 0 {
		return "其他平台上的我现在都没有连上，过一会儿再试", nil
	}
	return "10 分钟内私聊 " + strings.Join(where, " 或 ") + "，发送：/bind " + s.issue(current.ID, "user:"+user.ID, user.Name), nil
}

// issue 发给网站用户一个验证码，用来在平台上证明是同一个人。
func (s *Service) issue(siteID, owner, name string) string {
	v := rand.Text()[:8]
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.codes == nil {
		s.codes = map[string]code{}
	}
	for k, c := range s.codes {
		// 每个人只有最新的一个有效。
		if time.Now().After(c.expires) || (c.siteID == siteID && c.owner == owner) {
			delete(s.codes, k)
		}
	}
	s.codes[v] = code{siteID, owner, clip(strings.Join(strings.Fields(name), " "), 80), time.Now().Add(codeLife)}
	return v
}

// redeem 使用一个验证码。
func (s *Service) redeem(siteID, v string) (code, bool) {
	v = strings.ToUpper(v)
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.codes[v]
	if !ok || c.siteID != siteID {
		return code{}, false
	}
	delete(s.codes, v)
	return c, time.Now().Before(c.expires)
}

// Channels 列出网站用户能绑定的平台和已经绑定的账号。
func (s *Service) Channels(ctx context.Context, current *site.Site, userID string) ([]protocol.LinkChannel, error) {
	if userID == "" {
		return nil, fmt.Errorf("%w: 需要 user_id", ErrInvalid)
	}
	accounts, err := s.accounts(ctx, `p.site_id = ? AND p.enabled = 1`, current.ID)
	if err != nil {
		return nil, err
	}
	out := []protocol.LinkChannel{}
	for _, a := range accounts {
		links, err := s.links(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		p, err := s.Chat.Persona(ctx, current.ID, roomID(a.ID, ""))
		if err != nil {
			return nil, err
		}
		c := protocol.LinkChannel{ID: a.ID, Kind: a.Kind, Platform: label(a), Name: p.Name, Avatar: p.Avatar, Available: s.linkable(a) != nil, Links: []protocol.LinkedAccount{}}
		for _, l := range links {
			if l.Owner == "user:"+userID {
				c.Links = append(c.Links, protocol.LinkedAccount{Person: l.Person, Name: l.Name, Handle: l.Handle, CreatedAt: l.CreatedAt})
			}
		}
		if c.Available || len(c.Links) > 0 || a.Direct != DirectNone {
			out = append(out, c)
		}
	}
	return out, nil
}

// linkable 返回现在能绑定的账号，没有连上或不回复私聊时为空。
func (s *Service) linkable(a Account) *running {
	s.mu.Lock()
	r := s.running[a.ID]
	s.mu.Unlock()
	if r == nil || a.Direct == DirectNone {
		return nil
	}
	if _, status := r.view(); status.State != stateOnline {
		return nil
	}
	return r
}

// StartLink 为网站用户开始一次绑定。
func (s *Service) StartLink(ctx context.Context, current *site.Site, in protocol.StartLink) (*protocol.LinkStarted, error) {
	if in.UserID == "" || strings.TrimSpace(in.UserName) == "" {
		return nil, fmt.Errorf("%w: 需要 user_id 和 user_name", ErrInvalid)
	}
	a, err := s.account(ctx, current.ID, in.Channel)
	if err != nil {
		return nil, err
	}
	r := s.linkable(*a)
	if r == nil {
		return nil, fmt.Errorf("%w: 它在那里没有连上，现在不能绑定", ErrInvalid)
	}
	v := s.issue(current.ID, "user:"+in.UserID, in.UserName)
	out := &protocol.LinkStarted{Text: "/bind " + v, ExpiresAt: time.Now().Add(codeLife).UTC()}
	if o, ok := r.adapter.(opener); ok {
		out.URL = o.open(v)
	}
	return out, nil
}

// RemoveLink 解除网站用户自己的一个绑定。
func (s *Service) RemoveLink(ctx context.Context, siteID string, in protocol.RemoveLink) error {
	return store.MustAffect(s.DB.Write.ExecContext(ctx, `DELETE FROM platform_links WHERE platform_id = (SELECT id FROM platforms WHERE id = ? AND site_id = ?) AND person = ? AND owner = ?`, in.Channel, siteID, in.Person, "user:"+in.UserID))
}

var linkCommand = regexp.MustCompile(`^/(绑定|解绑|bind|unbind|start)(?:@\S+)?(?:\s+(\S+))?\s*$`)

// command 处理绑定命令。它们不进入聊天记录，模型看不到验证码。
func (s *Service) command(ctx context.Context, r *running, account Account, in protocol.ChatIncoming) (handled bool, err error) {
	text, person := strings.TrimSpace(in.Message.Text), in.Message.Sender.ID
	if in.Room.Direct && (text == yes || text == no) && s.asking(account.ID, person) {
		return true, s.answer(ctx, r, in.Room.ID, person, "", "", text == yes)
	}
	match := linkCommand.FindStringSubmatch(text)
	if match == nil {
		return false, nil
	}
	name, value := match[1], match[2]
	if !in.Room.Direct {
		if name != "绑定" && name != "bind" || value == "" && !in.Message.Mentioned {
			return false, nil
		}
		reply := "绑定要私聊我"
		if value != "" {
			s.redeem(account.SiteID, value) // 群里的人都看到了，不能再用
			reply = "绑定要私聊我，别人看到的验证码已经作废，重新来一次吧"
		}
		var buttons []button
		if o, ok := r.adapter.(opener); ok {
			if address := o.open(startLink); address != "" {
				buttons = append(buttons, button{Text: "去私聊", URL: address})
			}
		}
		s.say(ctx, r, in, reply, buttons...)
		return true, nil
	}
	switch name {
	case "start":
		if value == "" {
			return false, nil // 第一次打开对话，当作打招呼
		}
		if strings.HasPrefix(value, StartApp) {
			return true, s.visit(ctx, r, account, in, value)
		}
		fallthrough
	case "绑定", "bind":
		current, err := s.Sites.Get(ctx, account.SiteID)
		if err != nil {
			return true, err
		}
		if value == "" || value == startLink {
			s.guide(ctx, r, in, current, "")
			return true, nil
		}
		c, ok := s.redeem(account.SiteID, value)
		if !ok {
			s.guide(ctx, r, in, current, "这个链接用过了，或者过期了。")
			return true, nil
		}
		s.confirm(ctx, r, in, current, c)
	default:
		if err := s.Unlink(ctx, account.SiteID, account.ID, person); err != nil && !errors.Is(err, store.ErrNotFound) {
			return true, err
		}
		s.say(ctx, r, in, "已经解绑")
	}
	return true, nil
}

// guide 告诉平台上的人去哪里绑定，写明是哪个网站。
func (s *Service) guide(ctx context.Context, r *running, in protocol.ChatIncoming, current *site.Site, before string) {
	account, _ := r.view()
	name := current.Title()
	if current.Hello.Name == "" {
		s.say(ctx, r, in, name+"还没有接上，现在没有账号可以绑。")
		return
	}
	if page := current.LinkPage(account.ID); page != "" {
		if before == "" {
			before = "在" + name + "登录后，就能把两边的账号绑在一起。"
		}
		s.say(ctx, r, in, before, button{Text: "绑定" + name + "账号 ↗", URL: page})
		return
	}
	s.say(ctx, r, in, before+"在"+name+"私聊我发送 /bind，就能拿到验证码，再回来发给我。")
}

func askKey(account, person string) string { return account + "\x00" + person }

func (s *Service) asking(account, person string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.asks[askKey(account, person)]
	return ok && time.Now().Before(a.expires)
}

// confirm 请平台上的人核对要绑到哪个账号。
func (s *Service) confirm(ctx context.Context, r *running, in protocol.ChatIncoming, current *site.Site, c code) {
	account, _ := r.view()
	c.expires = time.Now().Add(codeLife)
	a := asked{code: c, person: in.Message.Sender.ID, personName: clip(in.Message.Sender.Name, 80), nonce: rand.Text()[:8]}
	s.mu.Lock()
	if s.asks == nil {
		s.asks = map[string]asked{}
	}
	for k, v := range s.asks {
		if time.Now().After(v.expires) {
			delete(s.asks, k)
		}
	}
	s.asks[askKey(account.ID, a.person)] = a
	s.mu.Unlock()
	text := "要把你的 " + label(account) + " 绑到" + current.Title() + "的 " + cmp.Or(c.name, "这个账号") + " 吗？"
	if r.adapter.abilities().Buttons {
		s.say(ctx, r, in, text, button{Text: yes, Data: "link/yes/" + a.nonce}, button{Text: no, Data: "link/no/" + a.nonce})
		return
	}
	s.say(ctx, r, in, text+"回复“"+yes+"”就绑好。不是你的话，回复“"+no+"”。")
}

// press 处理消息下面的按钮。
func (s *Service) press(ctx context.Context, r *running, room, person, handle, data string) error {
	choice, nonce, ok := strings.Cut(strings.TrimPrefix(data, "link/"), "/")
	if !ok || !strings.HasPrefix(data, "link/") {
		return nil
	}
	return s.answer(ctx, r, room, person, handle, nonce, choice == "yes")
}

// answer 完成或取消一次绑定。nonce 为空表示用文字回答，不为空时要和按钮对应的那一次相同。
func (s *Service) answer(ctx context.Context, r *running, room, person, handle, nonce string, agreed bool) error {
	account, _ := r.view()
	key := askKey(account.ID, person)
	s.mu.Lock()
	a, ok := s.asks[key]
	ok = ok && (nonce == "" || a.nonce == nonce)
	if ok {
		delete(s.asks, key)
	}
	s.mu.Unlock()
	in := protocol.ChatIncoming{Room: protocol.ChatRoom{ID: room, Direct: true}}
	switch {
	case !ok || time.Now().After(a.expires):
		s.say(ctx, r, in, "这次绑定已经过期，发送 /bind 重新来一次吧")
		return nil
	case !agreed:
		s.say(ctx, r, in, "好，没有绑定，这个链接已经作废。")
		return nil
	}
	if _, err := s.DB.Write.ExecContext(ctx, `INSERT INTO platform_links (platform_id, person, name, handle, owner, owner_name, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (platform_id, person) DO UPDATE SET name = excluded.name, handle = excluded.handle, owner = excluded.owner, owner_name = excluded.owner_name, created_at = excluded.created_at`,
		account.ID, person, a.personName, handle, a.owner, a.name, time.Now().Unix()); err != nil {
		return err
	}
	hello := "绑好啦"
	if a.name != "" {
		hello += "，" + a.name
	}
	s.say(ctx, r, in, hello+"。想解除就发 /unbind。")
	return nil
}

// invite 提醒没有绑定的人，同一个人一天最多一次。
func (s *Service) invite(ctx context.Context, r *running, room, person string) error {
	r.mu.Lock()
	again := time.Since(r.told[person]) < 24*time.Hour
	if len(r.told) > 10000 {
		clear(r.told)
	}
	r.told[person] = time.Now()
	siteID := r.account.SiteID
	r.mu.Unlock()
	if again {
		return nil
	}
	current, err := s.Sites.Get(ctx, siteID)
	if err != nil {
		return err
	}
	s.guide(ctx, r, protocol.ChatIncoming{Room: protocol.ChatRoom{ID: room}}, current, "这里要先绑定"+current.Title()+"的账号才能聊天。")
	return nil
}

// say 直接回复一句话，不经过模型，也不进入聊天记录。平台没有按钮时，把网址写在后面。
func (s *Service) say(ctx context.Context, r *running, in protocol.ChatIncoming, text string, buttons ...button) {
	if !r.adapter.abilities().Buttons {
		for _, b := range buttons {
			if b.URL != "" {
				text += "\n" + b.Text + "：" + b.URL
			}
		}
		buttons = nil
	}
	var rows [][]button
	if len(buttons) > 0 {
		rows = [][]button{buttons}
	}
	if _, err := r.adapter.send(ctx, outgoing{ChatOutgoing: protocol.ChatOutgoing{ID: store.NewID("chat"), RoomID: in.Room.ID, Text: text, ReplyTo: in.Message.ID}, buttons: rows}); err != nil {
		slog.Warn("平台消息没有送出", "error", err)
	}
}

// owner 返回平台上的人对应的网站用户，没有绑定时为空。
func (s *Service) owner(ctx context.Context, account, person string) (owner string, err error) {
	err = s.DB.Read.QueryRowContext(ctx, `SELECT owner FROM platform_links WHERE platform_id = ? AND person = ?`, account, person).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return owner, err
}

func (s *Service) links(ctx context.Context, account string) ([]Link, error) {
	return store.Query(ctx, s.DB.Read, func(rows *sql.Rows) (v Link, err error) {
		var created int64
		err = rows.Scan(&v.Person, &v.Name, &v.Handle, &v.Owner, &v.OwnerName, &created)
		v.CreatedAt = time.Unix(created, 0).UTC()
		return v, err
	}, `SELECT person, name, handle, owner, owner_name, created_at FROM platform_links WHERE platform_id = ? ORDER BY created_at DESC`, account)
}

// Unlink 解除一个人的绑定。
func (s *Service) Unlink(ctx context.Context, siteID, account, person string) error {
	return store.MustAffect(s.DB.Write.ExecContext(ctx, `DELETE FROM platform_links WHERE platform_id = (SELECT id FROM platforms WHERE id = ? AND site_id = ?) AND person = ?`, account, siteID, person))
}
