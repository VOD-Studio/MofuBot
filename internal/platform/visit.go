package platform

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/protocol"
)

// ErrNoMembers 表示平台不能查谁在群里，或现在没有连上。
var ErrNoMembers = errors.New("这个平台查不到谁在群里")

// StartApp 开头的 /start 参数用来在私聊里打开应用，后面的交给 Resume。
const StartApp = "app-"

// Visitor 是从平台打开应用的人。
type Visitor struct {
	SiteID, Owner, Name, Account string
	// PlatformOwner 是真正点开链接的账号，与是否绑定网站用户无关。
	PlatformOwner string
}

// VisitLink 是宿主签发给私聊本人的应用网址。
type VisitLink struct{ URL, MiniApp string }

// Member 是一个人在群里的情况。
type Member struct {
	In, Manage bool
	// Room 是群名。
	Room string
}

// roster 是能查某个人在不在群里的平台。
type roster interface {
	member(ctx context.Context, room, person string) (in, manage bool, err error)
}

// AccountOf 是平台聊天室所在的账号。
func AccountOf(room string) string { return assistant.PlaceOf("", room) }

// Member 查一个人现在在不在平台上的聊天室里。owner 是绑定的网站用户，或没有绑定的平台账号，写法与 Scope.Speaker 相同。
func (s *Service) Member(ctx context.Context, siteID, room, owner string) (Member, error) {
	r, plain := s.find(room)
	if r == nil {
		return Member{}, ErrNoMembers
	}
	account, _ := r.view()
	list, ok := r.adapter.(roster)
	if !ok || account.SiteID != siteID {
		return Member{}, ErrNoMembers
	}
	people := []string{}
	if person, ok := strings.CutPrefix(owner, account.Kind+":"); ok {
		people = append(people, person)
	} else {
		links, err := s.links(ctx, account.ID)
		if err != nil {
			return Member{}, err
		}
		for _, l := range links {
			if l.Owner == owner {
				people = append(people, l.Person)
			}
		}
	}
	out := Member{}
	for _, person := range people {
		in, manage, err := list.member(ctx, plain, person)
		if err != nil {
			return Member{}, err
		}
		out.In, out.Manage = out.In || in, out.Manage || manage
	}
	if !out.In {
		return Member{}, nil
	}
	err := s.DB.Read.QueryRowContext(ctx, `SELECT name FROM chat_rooms WHERE site_id = ? AND id = ?`, siteID, room).Scan(&out.Room)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return out, err
}

// Direct 表示平台上的聊天室是不是私聊。
func (s *Service) Direct(ctx context.Context, siteID, room string) (direct bool, err error) {
	err = s.DB.Read.QueryRowContext(ctx, `SELECT direct FROM chat_rooms WHERE site_id = ? AND id = ?`, siteID, room).Scan(&direct)
	return direct, err
}

// Start 是打开和机器人私聊的网址，payload 会作为 /start 的参数带来。平台没有这样的网址时为空。
func (s *Service) Start(room, payload string) string {
	r, _ := s.find(room)
	if r == nil {
		return ""
	}
	if o, ok := r.adapter.(opener); ok {
		return o.open(payload)
	}
	return ""
}

// visit 处理从群里点过来打开应用的人，网址只在私聊里给他本人。
func (s *Service) visit(ctx context.Context, r *running, account Account, in protocol.ChatIncoming, payload string) error {
	person := in.Message.Sender.ID
	if !in.Room.Direct || person == "" || (account.Kind == "telegram" && in.Room.ID != person) {
		return nil
	}
	owner, err := s.owner(ctx, account.ID, person)
	if err != nil {
		return err
	}
	platformOwner := account.Kind + ":" + person
	if owner == "" {
		owner = platformOwner
	}
	var link VisitLink
	if s.Resume != nil {
		link = s.Resume(Visitor{SiteID: account.SiteID, Owner: owner, Name: clip(in.Message.Sender.Name, 80), Account: account.ID, PlatformOwner: platformOwner}, payload)
	}
	if link.URL == "" {
		s.say(ctx, r, in, "这个链接过期了，回群里再点一次吧")
		return nil
	}
	text := "点下面打开。这个链接只给你用，10 分钟内有效，不要转发。"
	if account.Kind == "telegram" && link.MiniApp != "" {
		s.say(ctx, r, in, text, button{Text: "在 Telegram 中打开", URL: link.MiniApp, WebApp: true}, button{Text: "在浏览器中打开", URL: link.URL})
	} else {
		s.say(ctx, r, in, text, button{Text: "打开 ↗", URL: link.URL})
	}
	return nil
}
