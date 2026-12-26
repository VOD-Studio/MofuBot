package shop

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/protocol"
	mofubot "github.com/VOD-Studio/mofubot/sdk/go"
)

// UserCookie 保存当前登录的人。这只是演示，真实网站要用自己的登录状态。
const UserCookie = "demo_user"

// permissions 让店长决定 MofuBot 能不能帮忙管理店铺。真实网站要把授权存进数据库。
func (s *Shop) permissions() *mofubot.Permissions {
	return &mofubot.Permissions{
		Load: func(context.Context) (mofubot.GrantState, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			state := s.grants
			state.Functions = slices.Clone(state.Functions)
			return state, nil
		},
		Save: func(_ context.Context, state mofubot.GrantState) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.grants = state
			return nil
		},
		Allow: func(_ context.Context, caller mofubot.Caller, _ protocol.Function) error {
			if s.who(caller) != Owner {
				return &protocol.Error{Code: "forbidden", Message: "只有店长能让我管理店铺"}
			}
			return nil
		},
		Owner: func(r *http.Request) bool {
			c, err := r.Cookie(UserCookie)
			return err == nil && c.Value == Owner
		},
	}
}

// who 返回提出要求的人。
func (s *Shop) who(caller mofubot.Caller) string {
	switch {
	case caller.User != nil:
		return caller.User.Subject
	case caller.Asker != nil && s.Sender != nil:
		return s.Sender(*caller.Asker)
	}
	return ""
}

func (s *Shop) postNotice(_ context.Context, _ mofubot.Caller, args json.RawMessage) (any, error) {
	var in struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(args, &in); err != nil || strings.TrimSpace(in.Text) == "" {
		return nil, &protocol.Error{Code: "invalid_arguments", Message: "需要 text"}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notices = append(s.notices, strings.TrimSpace(in.Text))
	return map[string]string{"url": "/"}, nil
}

// Notices 返回 MofuBot 发过的公告，新的在后。
func (s *Shop) Notices() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.notices)
}

func (s *Shop) banCustomer(_ context.Context, caller mofubot.Caller, args json.RawMessage) (any, error) {
	var in struct {
		Customer string `json:"customer"`
	}
	if err := json.Unmarshal(args, &in); err != nil || in.Customer == "" || in.Customer == Owner {
		return nil, &protocol.Error{Code: "invalid_arguments", Message: "需要 customer，不能是店长"}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id, expires := newID(), time.Now().Add(5*time.Minute)
	s.pending[id] = pending{callID: caller.CallID, customer: s.who(caller), ban: in.Customer, expires: expires}
	return nil, &mofubot.ConfirmationRequired{Confirmation: protocol.Confirmation{
		ID: id, Title: "停用这位顾客？", Summary: "停用后不能再下单。", Danger: true, ExpiresAt: expires,
		Details: []protocol.ConfirmationDetail{{Label: "顾客", Value: in.Customer}},
	}}
}

// Banned 判断一位顾客是否已停用。
func (s *Shop) Banned(customer string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.banned[customer]
}
