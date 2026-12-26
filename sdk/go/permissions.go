package mofubot

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/VOD-Studio/mofubot/protocol"
)

// GrantState 是网站保存的授权，网站原样存取即可。
type GrantState struct {
	protocol.Grants
	// Request 是还没有答复的申请。
	Request *protocol.GrantRequest `json:"request,omitempty"`
}

// Permissions 让站长决定 MofuBot 能用哪些标记了 Grant 的功能。
//
// 每次执行都会重新读取授权，收回之后立刻失效，不依赖 MofuBot 是否收到。
type Permissions struct {
	// Load 与 Save 存取授权，从未保存过时 Load 返回零值。
	Load func(context.Context) (GrantState, error)
	Save func(context.Context, GrantState) error
	// Allow 判断提出要求的人自己有没有这项权限，没有时返回错误。
	// 他是 Caller.User，在聊天室里则是发出 Caller.Asker 那条消息的人，由网站查出。
	Allow func(context.Context, Caller, protocol.Function) error
	// Owner 判断请求是否来自站长，用网站自己的登录状态。只有站长能打开授权页面。
	Owner func(*http.Request) bool
	// OnRequest 在收到新的申请后调用，可以用来通知站长，留空时只显示在授权页面里。
	OnRequest func(context.Context, protocol.GrantRequest) error
}

func (p *Permissions) complete() bool {
	return p.Load != nil && p.Save != nil && p.Allow != nil && p.Owner != nil
}

// authorize 确认站长同意 MofuBot 使用这项功能，提出要求的人也有这项权限。
func (c *Client) authorize(ctx context.Context, caller Caller, f protocol.Function) error {
	if caller.User == nil && caller.Asker == nil {
		return &protocol.Error{Code: "login_required", Message: "这项功能只在有人要求时使用"}
	}
	state, err := c.opts.Permissions.Load(ctx)
	if err != nil {
		return err
	}
	if !state.Allows(f.Name) {
		return &protocol.Error{Code: "not_granted", Message: "站长没有授权使用这项功能"}
	}
	return c.opts.Permissions.Allow(ctx, caller, f)
}

// SyncGrants 把授权告诉 MofuBot。不经过 PermissionsHandler 修改授权后调用。
func (c *Client) SyncGrants(ctx context.Context) error {
	if c.opts.Permissions == nil {
		return nil
	}
	state, err := c.opts.Permissions.Load(ctx)
	if err != nil {
		return err
	}
	if state.Functions == nil {
		state.Functions = []string{}
	}
	return c.do(ctx, http.MethodPut, "/v1/site/grants", state.Grants, nil)
}

// requested 保存收到的申请，等站长答复。
func (c *Client) requested(ctx context.Context, request protocol.GrantRequest) error {
	p := c.opts.Permissions
	if err := c.changeGrants(ctx, func(s *GrantState) error { s.Request = &request; return nil }); err != nil || p.OnRequest == nil {
		return err
	}
	return p.OnRequest(ctx, request)
}

func (c *Client) changeGrants(ctx context.Context, change func(*GrantState) error) error {
	c.grants.Lock()
	defer c.grants.Unlock()
	state, err := c.opts.Permissions.Load(ctx)
	if err != nil {
		return err
	}
	if err := change(&state); err != nil {
		return err
	}
	return c.opts.Permissions.Save(ctx, state)
}

// grantable 是授权页面上的一项功能。
type grantable struct {
	Name        string        `json:"name"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Group       string        `json:"group,omitempty"`
	Risk        protocol.Risk `json:"risk"`
}

func (c *Client) grantable() []grantable {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := []grantable{}
	for _, f := range c.functions {
		if f.Grant {
			out = append(out, grantable{f.Name, f.Title, f.Description, f.Group, f.Risk})
		}
	}
	return out
}

// PermissionsHandler 是 <mofubot-permissions> 标签使用的接口，挂在网站自己的地址下，例如 /mofubot/permissions。
// 只接受 Permissions.Owner 认可的同源请求。
func (c *Client) PermissionsHandler() http.Handler {
	reply := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(w http.ResponseWriter, status int, code, message string) {
		reply(w, status, protocol.ErrorResponse{Error: protocol.Error{Code: code, Message: message}})
	}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := c.opts.Permissions
		if p == nil {
			fail(w, http.StatusNotFound, "unavailable", "网站没有启用授权")
			return
		}
		if !p.Owner(r) {
			fail(w, http.StatusForbidden, "forbidden", "只有站长可以修改授权")
			return
		}
		items := c.grantable()
		switch r.Method {
		case http.MethodGet:
		case http.MethodPut:
			var in protocol.Grants
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
				fail(w, http.StatusBadRequest, "invalid_request", "请求无效")
				return
			}
			known := func(name string) bool {
				return slices.ContainsFunc(items, func(f grantable) bool { return f.Name == name })
			}
			in.Functions = slices.DeleteFunc(in.Functions, func(name string) bool { return !known(name) })
			if err := c.changeGrants(r.Context(), func(s *GrantState) error {
				s.All, s.Functions = in.All, in.Functions
				if s.Request != nil && s.Request.ID == in.Answered {
					s.Answered, s.Request = in.Answered, nil
				}
				return nil
			}); err != nil {
				c.opts.Logger.Error("保存授权失败", "error", err)
				fail(w, http.StatusInternalServerError, "internal", "没有保存成功")
				return
			}
			// 网站执行时按自己保存的核对，MofuBot 暂时连不上也不影响收回，重新连接时会再提交。
			if err := c.SyncGrants(r.Context()); err != nil {
				c.opts.Logger.Warn("没有把授权告诉 MofuBot", "error", err)
			}
		default:
			w.Header().Set("Allow", "GET, PUT")
			fail(w, http.StatusMethodNotAllowed, "method_not_allowed", "只支持 GET 和 PUT")
			return
		}
		state, err := p.Load(r.Context())
		if err != nil {
			c.opts.Logger.Error("读取授权失败", "error", err)
			fail(w, http.StatusInternalServerError, "internal", "没有读取成功")
			return
		}
		if state.Functions == nil {
			state.Functions = []string{}
		}
		reply(w, http.StatusOK, struct {
			GrantState
			Available []grantable `json:"available"`
		}{state, items})
	})
	return http.NewCrossOriginProtection().Handler(h)
}

var errNoPermissions = errors.New("登记需要站长授权的功能之前，先在 Options.Permissions 里填写 Load、Save、Allow 和 Owner")
