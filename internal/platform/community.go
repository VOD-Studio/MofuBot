package platform

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

var (
	// ErrUnsupported 表示这个平台做不了。
	ErrUnsupported = errors.New("这个平台做不了")
	// ErrTooLarge 表示文件超过了平台允许下载的大小。
	ErrTooLarge = errors.New("文件太大")
)

// community 是能管群、改消息和按需取附件的平台。编号都用平台自己的写法。
type community interface {
	// group 是聊天室所在的群，private 是和一个人私聊的聊天室，direct 判断聊天室是不是私聊。
	group(room string) string
	private(person string) string
	direct(room string) bool
	// people 列出群主和管理员，person 不为空时只查这个人，不在群里时返回空。
	people(ctx context.Context, room, person string) ([]plugin.ChatPerson, error)
	// manages 判断一个人能不能管理，管理员的名单会留一会儿。
	manages(ctx context.Context, room, person string) (bool, error)
	rights(ctx context.Context, room string) (plugin.ChatRights, error)
	edit(ctx context.Context, id string, out outgoing) error
	// erase 删除消息，已经不在的不算错误。
	erase(ctx context.Context, room string, ids []string) error
	// punish 执行除删消息以外的动作。wipes 表示他说过的话也一起消失了。
	punish(ctx context.Context, room, person, action string, seconds int64) (wipes bool, err error)
	fetch(ctx context.Context, ref string, w io.Writer) error
}

const (
	// maxPost 是插件一次能发的字数，要能放进一条消息。
	maxPost    = 4000
	maxButtons = 100
	maxErase   = 100
)

// at 找到聊天室所在的账号。
func (s *Service) at(ref plugin.RoomRef) (*running, Account, string, error) {
	r, room := s.find(ref.RoomID)
	if r == nil {
		return nil, Account{}, "", fmt.Errorf("%w：只能用在聊天平台上连着的聊天室", ErrUnsupported)
	}
	account, _ := r.view()
	if account.SiteID != ref.SiteID || room == "" {
		return nil, Account{}, "", store.ErrNotFound
	}
	return r, account, room, nil
}

func (s *Service) communityAt(ref plugin.RoomRef) (community, Account, string, error) {
	r, account, room, err := s.at(ref)
	if err != nil {
		return nil, account, "", err
	}
	c, ok := r.adapter.(community)
	if !ok {
		return nil, account, "", ErrUnsupported
	}
	return c, account, room, nil
}

// Manages 见 chat.Outlet。
func (s *Service) Manages(ctx context.Context, room, person string) bool {
	r, plain := s.find(room)
	if r == nil {
		return false
	}
	c, ok := r.adapter.(community)
	if !ok {
		return false
	}
	account, _ := r.view()
	manages, err := c.manages(ctx, plain, strings.TrimPrefix(person, account.Kind+":"))
	if err != nil {
		slog.Warn("查不到谁是群管理员", "platform", account.Kind, "error", err)
	}
	return manages
}

// Rooms 列出平台上的聊天室，不是平台上的不列。
func (s *Service) Rooms(ctx context.Context, p plugin.ChatRoomsParams) ([]plugin.ChatRoom, error) {
	where, args := `r.comments = 0`, []any{}
	if p.Room != nil {
		where, args = `r.site_id = ? AND r.id = ?`, []any{p.Room.SiteID, p.Room.RoomID}
	}
	list, err := store.Query(ctx, s.DB.Read, func(rows *sql.Rows) (v plugin.ChatRoom, err error) {
		return v, rows.Scan(&v.SiteID, &v.RoomID, &v.Name, &v.Direct)
	}, `SELECT r.site_id, r.id, r.name, r.direct FROM chat_rooms r JOIN platforms p ON p.site_id = r.site_id AND substr(r.id, 1, length(p.id) + 10) = 'platform:' || p.id || ':'
		WHERE `+where+` ORDER BY r.active_at DESC LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	out := []plugin.ChatRoom{}
	for _, v := range list {
		reach := s.Reach(v.RoomID)
		v.Platform, v.Online, v.GroupID = reach.Platform, reach.Online, v.RoomID
		if r, room := s.find(v.RoomID); r != nil {
			account, _ := r.view()
			v.Buttons = r.adapter.abilities().Buttons
			if c, ok := r.adapter.(community); ok {
				v.Moderation, v.GroupID = !v.Direct, roomID(account.ID, c.group(room))
				if p.Rights && p.Room != nil && v.Moderation {
					rights, err := c.rights(ctx, room)
					if err != nil {
						return nil, err
					}
					v.Rights = &rights
				}
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// People 见 plugin.ChatPeopleParams。
func (s *Service) People(ctx context.Context, p plugin.ChatPeopleParams) ([]plugin.ChatPerson, error) {
	c, account, room, err := s.communityAt(p.Room)
	if err != nil {
		return nil, err
	}
	list, err := c.people(ctx, room, strings.TrimPrefix(p.ID, account.Kind+":"))
	for i := range list {
		list[i].ID = account.Kind + ":" + list[i].ID
	}
	return list, err
}

// Media 把附件写进 w。
func (s *Service) Media(ctx context.Context, room plugin.RoomRef, ref string, w io.Writer) error {
	c, _, _, err := s.communityAt(room)
	if err != nil {
		return err
	}
	if _, ok := c.(*telegram); ok {
		if err := s.telegramMediaOwner(ctx, room, ref); err != nil {
			return err
		}
	}
	return c.fetch(ctx, ref, w)
}

func rows(list [][]plugin.ChatButton) (out [][]button, err error) {
	n := 0
	for _, row := range list {
		line := []button{}
		for _, b := range row {
			n++
			switch {
			case strings.TrimSpace(b.Text) == "" || (b.Data == "") == (b.URL == ""):
				return nil, fmt.Errorf("%w: 按钮要有文字，data 和 url 写一项", ErrInvalid)
			case b.URL != "" && !strings.HasPrefix(b.URL, "https://"):
				return nil, fmt.Errorf("%w: 按钮只能打开 https 网址", ErrInvalid)
			}
			line = append(line, button{Text: clip(b.Text, 60), URL: b.URL, Data: b.Data})
		}
		if len(line) > 0 {
			out = append(out, line)
		}
	}
	if n > maxButtons {
		return nil, fmt.Errorf("%w: 按钮最多 %d 个", ErrInvalid, maxButtons)
	}
	return out, nil
}

func checkPost(text string) (string, error) {
	text = strings.TrimSpace(text)
	if n := utf8.RuneCountInString(text); n == 0 || n > maxPost {
		return "", fmt.Errorf("%w: 文字需为 1-%d 字", ErrInvalid, maxPost)
	}
	return text, nil
}

// Say 替插件发一条消息，按钮的 Data 已经写明是哪个插件的。
func (s *Service) Say(ctx context.Context, p plugin.ChatSendParams) (plugin.ChatSent, error) {
	r, account, room, err := s.at(p.Room)
	if err != nil {
		return plugin.ChatSent{}, err
	}
	if account.Paused {
		return plugin.ChatSent{}, errPaused
	}
	if c, ok := r.adapter.(*telegram); ok && p.Person == "" && p.ReplyTo != "" && !c.direct(room) {
		if err := s.telegramReplyOwner(ctx, p.Room, p.ReplyTo); err != nil {
			return plugin.ChatSent{}, err
		}
	}
	text, err := checkPost(p.Text)
	if err != nil {
		return plugin.ChatSent{}, err
	}
	buttons, err := rows(p.Buttons)
	if err != nil {
		return plugin.ChatSent{}, err
	}
	if len(buttons) > 0 && !r.adapter.abilities().Buttons {
		return plugin.ChatSent{}, fmt.Errorf("%w：不支持按钮", ErrUnsupported)
	}
	if p.Person != "" {
		c, ok := r.adapter.(community)
		if !ok {
			return plugin.ChatSent{}, ErrUnsupported
		}
		room, p.ReplyTo = c.private(strings.TrimPrefix(p.Person, account.Kind+":")), ""
	}
	if _, status := r.view(); status.State != stateOnline || !r.adapter.reachable(room) {
		return plugin.ChatSent{}, fmt.Errorf("%w：%s现在没有连上", ErrRefused, label(account))
	}
	full := roomID(account.ID, room)
	text, names, err := s.names(ctx, account, full, text, p.Mentions)
	if err != nil {
		return plugin.ChatSent{}, err
	}
	out := outgoing{ChatOutgoing: protocol.ChatOutgoing{ID: store.NewID("chat"), RoomID: room, Text: text, ReplyTo: p.ReplyTo}, names: names, buttons: buttons, rich: p.Markdown, noPreview: p.NoPreview}
	id, err := r.adapter.send(ctx, out)
	if err != nil {
		return plugin.ChatSent{}, err
	}
	id = cmp.Or(id, out.ID)
	return plugin.ChatSent{Room: plugin.RoomRef{SiteID: account.SiteID, RoomID: full}, MessageID: id}, s.remember(ctx, account.SiteID, full, id, out)
}

// Edit 修改 MofuBot 自己发的一条消息，平台不让改别人的。
func (s *Service) Edit(ctx context.Context, p plugin.ChatEditParams) error {
	c, account, room, err := s.communityAt(p.Room)
	if err != nil {
		return err
	}
	text, err := checkPost(p.Text)
	if err != nil {
		return err
	}
	buttons, err := rows(p.Buttons)
	if err != nil {
		return err
	}
	text, names, err := s.names(ctx, account, p.Room.RoomID, text, p.Mentions)
	if err != nil {
		return err
	}
	out := outgoing{ChatOutgoing: protocol.ChatOutgoing{RoomID: room, Text: text}, names: names, buttons: buttons, rich: p.Markdown, noPreview: p.NoPreview}
	if err := c.edit(ctx, p.MessageID, out); err != nil {
		return err
	}
	return s.Chat.Correct(ctx, account.SiteID, p.Room.RoomID, p.MessageID, out.plain())
}

// Erase 删除消息。own 表示只能删 MofuBot 自己发的，否则只能用在群里，而且删不了群主和管理员说的。
func (s *Service) Erase(ctx context.Context, ref plugin.RoomRef, ids []string, own bool) error {
	c, account, room, err := s.communityAt(ref)
	if err != nil {
		return err
	}
	if len(ids) == 0 || len(ids) > maxErase {
		return fmt.Errorf("%w: 一次要删 1-%d 条", ErrInvalid, maxErase)
	}
	switch direct := c.direct(room); {
	case own && !direct: // 私聊里不一定有记录，也没有别人的话要保护
		if mine, err := s.Chat.Own(ctx, account.SiteID, ref.RoomID, ids); err != nil {
			return err
		} else if !mine {
			return fmt.Errorf("%w：只能删自己发的消息", ErrRefused)
		}
	case !own && direct:
		return fmt.Errorf("%w：只能用在群里", ErrUnsupported)
	case !own:
		if err := s.erasable(ctx, c, account, room, ids); err != nil {
			return err
		}
	}
	if err := c.erase(ctx, room, ids); err != nil {
		return err
	}
	return s.Chat.Remove(ctx, account.SiteID, ref.RoomID, ids)
}

// erasable 检查要删的消息里有没有群主和管理员说的，和处罚一样现查，查不到时也不删。没有记录的消息不知道是谁说的，例如进群的提示，由平台决定。
func (s *Service) erasable(ctx context.Context, c community, account Account, room string, ids []string) error {
	rooms, err := s.group(ctx, c, account, room)
	if err != nil {
		return err
	}
	senders, err := s.Chat.Senders(ctx, account.SiteID, rooms, ids)
	if err != nil {
		return err
	}
	for _, id := range senders {
		if err := s.touchable(ctx, c, room, strings.TrimPrefix(id, account.Kind+":")); err != nil {
			return err
		}
	}
	return nil
}

// touchable 检查能不能对这个人动手。现查一次，不用留着的名单，查不到时也不动手。
func (s *Service) touchable(ctx context.Context, c community, room, person string) error {
	list, err := c.people(ctx, room, person)
	if err != nil {
		return err
	}
	if len(list) > 0 && (list[0].Manage || list[0].Self) {
		return fmt.Errorf("%w：不能处罚群主、管理员和机器人自己", ErrRefused)
	}
	return nil
}

// group 列出同一个群里有过记录的聊天室，分话题的群有好几个。
func (s *Service) group(ctx context.Context, c community, account Account, room string) ([]string, error) {
	group := roomID(account.ID, c.group(room))
	return store.Query(ctx, s.DB.Read, func(r *sql.Rows) (id string, err error) { return id, r.Scan(&id) },
		`SELECT id FROM chat_rooms WHERE site_id = ? AND (id = ? OR substr(id, 1, ?) = ?)`, account.SiteID, group, len(group)+1, group+"/")
}

// Punish 禁言、踢出、封禁一个人，或解除。群主、管理员和自己动不了。
func (s *Service) Punish(ctx context.Context, p plugin.ChatModerateParams) error {
	c, account, room, err := s.communityAt(p.Room)
	if err != nil {
		return err
	}
	if account.Paused && p.Action != plugin.ModerateUnmute && p.Action != plugin.ModerateUnban {
		return errPaused
	}
	person := strings.TrimPrefix(p.Person, account.Kind+":")
	switch {
	case c.direct(room):
		return fmt.Errorf("%w：只能用在群里", ErrUnsupported)
	case person == "":
		return fmt.Errorf("%w: 需要写明是谁", ErrInvalid)
	}
	if p.Action != plugin.ModerateUnmute && p.Action != plugin.ModerateUnban {
		if err := s.touchable(ctx, c, room, person); err != nil {
			return err
		}
	}
	wipes, err := c.punish(ctx, room, person, p.Action, p.Seconds)
	if err != nil || !wipes {
		return err
	}
	list, err := s.group(ctx, c, account, room)
	if err != nil {
		return err
	}
	for _, id := range list {
		if err := s.Chat.Forget(ctx, account.SiteID, id, account.Kind+":"+person); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) tap(ctx context.Context, r *running, room, message string, person plugin.ChatPerson, data string) plugin.PressResult {
	if s.Tap == nil {
		return plugin.PressResult{}
	}
	account, _ := r.view()
	if account.Paused {
		return plugin.PressResult{Toast: "机器人已紧急暂停", Alert: true}
	}
	p := plugin.PressParams{Room: plugin.RoomRef{SiteID: account.SiteID, RoomID: roomID(account.ID, room)}, MessageID: message, Data: data}
	p.GroupID, p.Person = p.Room.RoomID, person
	if c, ok := r.adapter.(community); ok {
		p.GroupID = roomID(account.ID, c.group(room))
		if !c.direct(room) {
			manages, err := c.manages(ctx, room, person.ID)
			if err != nil {
				slog.Warn("查不到谁是群管理员", "platform", account.Kind, "error", err)
			}
			p.Person.Manage = manages
		}
	}
	p.Person.ID = account.Kind + ":" + person.ID
	return s.Tap(ctx, p)
}

func (s *Service) moved(ctx context.Context, r *running, room string, p plugin.MemberParams) {
	account, _ := r.view()
	if s.Moved == nil || !account.Groups || account.Paused && (p.Change == plugin.MemberJoined || p.Change == plugin.MemberAnnounced) {
		return
	}
	p.Room = plugin.RoomRef{SiteID: account.SiteID, RoomID: roomID(account.ID, room)}
	p.RoomName = clip(p.RoomName, 80)
	for _, v := range []*plugin.ChatPerson{&p.Person, &p.By} {
		if v.ID != "" {
			v.ID, v.Name = account.Kind+":"+v.ID, clip(v.Name, 80)
		}
	}
	s.Moved(ctx, p)
}
