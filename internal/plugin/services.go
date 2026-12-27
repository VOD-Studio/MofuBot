package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	serviceCallTimeout = 10 * time.Second
	maxServiceDepth    = 3
)

func (m *Manager) handleServiceCall(ctx context.Context, caller *instance, raw json.RawMessage) (any, error) {
	var in plugin.HostServiceCallParams
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
	}
	targetID := strings.TrimSpace(in.Target)
	method := strings.TrimSpace(in.Method)
	if targetID == "" || method == "" {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "必须指定目标插件与服务方法"}
	}
	if targetID == caller.manifest.ID {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "服务调用出现循环或层级过深"}
	}

	// 权限校验：允许广义 service.call 或最小权限 service.call:<target>。
	m.mu.Lock()
	perms := granted(caller.manifest, caller.settings.Granted)
	canCall := slices.Contains(perms, plugin.PermissionServiceCall) || slices.Contains(perms, plugin.PermissionServiceCall+":"+targetID)
	var parentChain []string
	var callScope plugin.Scope
	var moodKey string
	if in.Call != "" {
		ac, ok := m.calls[in.Call]
		if !ok || !strings.HasPrefix(in.Call, caller.manifest.ID+"/") {
			m.mu.Unlock()
			return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "这次调用已经结束，或没有带上 call，不知道是谁的数据"}
		}
		parentChain = append([]string{}, ac.serviceChain...)
		callScope = ac.scope
		moodKey = ac.moodKey
	}
	target := m.items[targetID]
	var proc *process
	var hasMethod, usable bool
	if target != nil && target.settings.Enabled && target.state == StateRunning && target.process != nil {
		proc = target.process
		hasMethod = slices.ContainsFunc(target.caps.Services, func(s plugin.ServiceInfo) bool { return s.Name == method })
		usable = true
		if callScope.SiteID != "" {
			usable = m.usable(target, assistant.Scope{
				SiteID: callScope.SiteID, Owner: callScope.Owner,
				Room: callScope.Room, RoomID: callScope.RoomID,
			})
		}
	}
	m.mu.Unlock()

	if !canCall {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: fmt.Sprintf("插件没有 %s 权限", plugin.PermissionServiceCall)}
	}

	nextChain := append(parentChain, caller.manifest.ID)
	if slices.Contains(nextChain, targetID) || len(nextChain) >= maxServiceDepth {
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: "服务调用出现循环或层级过深"}
	}

	if proc == nil || !hasMethod || !usable {
		return nil, &rpc.Error{Code: plugin.CodeServiceUnavailable, Message: fmt.Sprintf("目标插件服务 %s.%s 当前不可用", targetID, method)}
	}

	// 向下游只传递作用域定位信息，不透传调用方的 call token。
	childScope := plugin.Scope{
		SiteID: callScope.SiteID, PersonaID: callScope.PersonaID, Persona: callScope.Persona,
		Room: callScope.Room, RoomID: callScope.RoomID, Direct: callScope.Direct,
		Owner: callScope.Owner, Speaker: callScope.Speaker, Scene: callScope.Scene, Lang: callScope.Lang,
	}
	who, end := m.beginExtended(targetID, childScope, moodKey, callMeta{serviceChain: nextChain})
	defer end()

	callCtx, cancel := context.WithTimeout(ctx, serviceCallTimeout)
	defer cancel()
	var res plugin.HostServiceCallResult
	if err := proc.conn.Call(callCtx, plugin.MethodServiceCall, plugin.ServiceCallParams{
		Method: method,
		Caller: caller.manifest.ID,
		Params: in.Params,
		Scope:  who,
	}, &res); err != nil {
		if errors.Is(err, rpc.ErrClosed) || callCtx.Err() != nil {
			return nil, &rpc.Error{Code: plugin.CodeServiceUnavailable, Message: fmt.Sprintf("目标插件服务 %s.%s 无响应", targetID, method)}
		}
		return nil, err
	}
	return res, nil
}
