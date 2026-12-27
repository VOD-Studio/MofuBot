package pluginstore

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

// Access 说明插件的这次读写能碰到谁的数据。
type Access struct {
	// Find 用 Scope.Call 找到正在处理的调用，已经结束或不属于这个插件时返回 false。
	Find func(call string) (plugin.Scope, bool)
	// Users 表示可以读取所有人的数据。
	Users bool
	// Migrating 表示正在更新数据格式，可以指定归属。
	Migrating bool
}

func (a Access) owner(ref plugin.StorageRef) (o plugin.Owner, err error) {
	switch ref.Scope {
	case plugin.PerPlugin:
		return o, nil
	case plugin.PerSite, plugin.PerRoom, plugin.PerUser, plugin.PerPersona:
	default:
		return o, invalid("没有 %q 这种归属", ref.Scope)
	}
	if ref.Owner != nil {
		if !a.Migrating {
			return o, invalid("只有更新数据格式时才能指定归属")
		}
		return *ref.Owner, nil
	}
	s, ok := a.Find(ref.Call)
	if !ok {
		return o, invalid("这次调用已经结束，或没有带上 call，不知道是谁的数据")
	}
	if s.SiteID == "" {
		return o, invalid("后台的管理员不属于哪个网站，也不是哪个用户，只能读写插件自己的数据")
	}
	o.SiteID = s.SiteID
	switch ref.Scope {
	case plugin.PerRoom:
		if !s.Room {
			return o, invalid("不在聊天室里")
		}
		o.ID = s.Owner
	case plugin.PerUser:
		if s.Speaker == "" {
			return o, invalid("不知道是谁在说话")
		}
		o.ID = s.Speaker
	case plugin.PerPersona:
		if s.PersonaID == "" {
			return o, invalid("不知道当前是哪个人设")
		}
		o.ID = s.PersonaID
	}
	return o, nil
}

// Serve 处理插件发来的 storage/* 请求。
func (s *Store) Serve(ctx context.Context, id string, a Access, method string, raw json.RawMessage) (any, error) {
	out, err := s.serve(ctx, id, a, method, raw)
	switch {
	case errors.Is(err, plugin.ErrConflict):
		return nil, &rpc.Error{Code: plugin.CodeConflict, Message: err.Error()}
	case errors.Is(err, ErrInvalid):
		return nil, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
	}
	return out, err
}

func (s *Store) serve(ctx context.Context, id string, a Access, method string, raw json.RawMessage) (any, error) {
	switch method {
	case plugin.MethodStorageGet:
		var in plugin.StorageGetParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, invalid("%s", err)
		}
		o, err := a.owner(in.StorageRef)
		if err != nil {
			return nil, err
		}
		e, err := s.Get(ctx, id, in.Scope, o, in.Collection, in.Key)
		return plugin.StorageGetResult{Entry: e}, err
	case plugin.MethodStorageList:
		var in plugin.StorageListParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, invalid("%s", err)
		}
		if in.All {
			if in.Scope == plugin.PerUser && !a.Users && !a.Migrating {
				return nil, invalid("读取所有人的数据需要 %s 权限", plugin.PermissionUsers)
			}
			return s.List(ctx, id, nil, in)
		}
		o, err := a.owner(in.StorageRef)
		if err != nil {
			return nil, err
		}
		return s.List(ctx, id, &o, in)
	case plugin.MethodStorageWrite:
		var in plugin.StorageWriteParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, invalid("%s", err)
		}
		o, err := a.owner(in.StorageRef)
		if err != nil {
			return nil, err
		}
		return struct{}{}, s.Write(ctx, id, in.Scope, o, in.Writes)
	}
	return nil, &rpc.Error{Code: rpc.CodeMethodNotFound, Message: "不支持的方法 " + method}
}
