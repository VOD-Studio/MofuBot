// Package grant 向网站的站长申请使用功能的权限。同意与收回都在网站上进行，这里只提出申请。
package grant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/broker"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
)

const (
	maxReason = 200
	// pause 之内站长答复过的申请，对话里不再重复提出，后台不受限制。
	pause = 24 * time.Hour
)

// Service 提出申请，也让机器人在对话里替管理员提出。
type Service struct {
	Sites  *site.Service
	Broker *broker.Broker
}

// Ask 向站长申请使用 names，all 为真时申请全部。新的申请代替还没有答复的。
func (s *Service) Ask(ctx context.Context, siteID string, all bool, names []string, reason string) error {
	missing, err := s.missing(ctx, siteID)
	if err != nil {
		return err
	}
	names = slices.Compact(slices.Sorted(slices.Values(names)))
	for _, name := range names {
		if !slices.ContainsFunc(missing, func(f protocol.Function) bool { return f.Name == name }) {
			return fmt.Errorf("%w: %s 不需要申请，或者已经得到授权", site.ErrInvalid, name)
		}
	}
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) > maxReason {
		return fmt.Errorf("%w: 理由最多 %d 字", site.ErrInvalid, maxReason)
	}
	granted, before, err := s.Sites.Grants(ctx, siteID)
	if err != nil {
		return err
	}
	if all == (len(names) > 0) || (all && granted.All) {
		return fmt.Errorf("%w: 请选择要申请的功能", site.ErrInvalid)
	}
	request := protocol.GrantRequest{ID: store.NewID("grant"), All: all, Functions: names, Reason: reason, RequestedAt: time.Now().UTC().Truncate(time.Second)}
	// 先记下再发出，站长答得再快也对得上。
	if err := s.Sites.SetAsked(ctx, siteID, &site.Asked{GrantRequest: request}); err != nil {
		return err
	}
	if err := s.Broker.AskGrant(siteID, request); err != nil {
		return errors.Join(err, s.Sites.SetAsked(ctx, siteID, before))
	}
	return nil
}

// missing 列出需要授权但还没有得到的功能。
func (s *Service) missing(ctx context.Context, siteID string) ([]protocol.Function, error) {
	granted, _, err := s.Sites.Grants(ctx, siteID)
	if err != nil {
		return nil, err
	}
	all, err := s.Sites.Functions(ctx, siteID)
	return slices.DeleteFunc(all, func(f protocol.Function) bool { return !f.Grant || granted.Allows(f.Name) }), err
}

// Tools 实现 assistant.Extension。只有管理员能让它提出申请，免得别人借它打扰站长。
func (s *Service) Tools(ctx context.Context, t assistant.Scope) []assistant.Tool {
	if !t.Admin {
		return nil
	}
	missing, err := s.missing(ctx, t.SiteID)
	if err != nil || len(missing) == 0 {
		return nil
	}
	names := make([]string, len(missing))
	var list strings.Builder
	for i, f := range missing {
		names[i] = f.Name
		fmt.Fprintf(&list, "\n- %s：%s", f.Name, f.Title)
	}
	parameters, _ := json.Marshal(map[string]any{"type": "object", "properties": map[string]any{
		"functions": map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": names}},
		"all":       map[string]any{"type": "boolean", "description": "对方明确说要全部权限时为 true，此时不填 functions"},
		"reason":    map[string]any{"type": "string", "description": "给站长看的理由，一句话"},
	}})
	return []assistant.Tool{{
		Name: "mofu_request_permission", Title: "申请权限", Parameters: parameters, Icon: protocol.IconWrite, Write: true, AsksItself: true, Extra: true,
		Keywords:    []string{"权限", "授权", "申请"},
		Description: "向网站的站长申请使用下面这些功能，对方要求你申请，或者要你做的事正好缺少权限时使用。站长在网站上同意之后才能用，现在还不能：" + list.String(),
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Functions []string `json:"functions"`
				All       bool     `json:"all"`
				Reason    string   `json:"reason"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", &assistant.ToolError{Status: "error", Message: "参数不正确"}
			}
			if in.All {
				in.Functions = nil
			}
			return s.propose(ctx, t.SiteID, in.All, in.Functions, in.Reason)
		},
	}}
}

func (s *Service) propose(ctx context.Context, siteID string, all bool, names []string, reason string) (string, error) {
	if !all && len(names) == 0 {
		return "", &assistant.ToolError{Status: "error", Message: "需要写明申请哪些功能"}
	}
	_, asked, err := s.Sites.Grants(ctx, siteID)
	if err != nil {
		return "", err
	}
	if asked != nil && (asked.All || (!all && !slices.ContainsFunc(names, func(name string) bool { return !slices.Contains(asked.Functions, name) }))) {
		if asked.Waiting() {
			return "已经申请过了，站长还没有答复，没有再申请一次", nil
		}
		if time.Since(asked.AnsweredAt) < pause {
			return "站长刚刚答复过，没有同意这些功能，没有再申请。需要的话请站长在网站的授权页面里打开", nil
		}
	}
	if runes := []rune(strings.TrimSpace(reason)); len(runes) > maxReason {
		reason = string(runes[:maxReason])
	}
	switch err := s.Ask(ctx, siteID, all, names, reason); {
	case errors.Is(err, broker.ErrOffline), errors.Is(err, site.ErrInvalid):
		return "", &assistant.ToolError{Status: "error", Message: err.Error()}
	case err != nil:
		return "", err
	}
	return "申请已经交给网站，站长在网站上同意之后才能用。现在还没有权限，不要说已经办好", nil
}

// Context 实现 assistant.Extension。
func (*Service) Context(context.Context, assistant.Scope) string { return "" }

// After 实现 assistant.Extension。
func (*Service) After(context.Context, assistant.Scope, string) {}
