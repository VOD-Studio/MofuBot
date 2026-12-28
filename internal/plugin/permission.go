package plugin

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/VOD-Studio/mofubot/internal/pluginstore"
	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

var (
	// features 是插件可以要求或软探测的能力。
	features = []string{
		plugin.FeatureStorage, plugin.FeatureTree, plugin.FeatureApp,
		plugin.FeatureState, plugin.FeatureBehavior, plugin.FeatureVoice,
		plugin.FeatureEvents, plugin.FeatureSchedule, plugin.FeatureNotify, plugin.FeatureServices,
		plugin.FeatureBackground, plugin.FeatureHealth,
		plugin.FeatureChat, plugin.FeatureModeration,
	}
	// basics 是没有写权限的插件能用的，它们在有权限声明之前就可以用。
	basics = []string{plugin.PermissionModels, plugin.PermissionSearch, plugin.PermissionRender}
	known  = append([]string{
		plugin.PermissionStorage, plugin.PermissionUsers, plugin.PermissionUploads,
		plugin.PermissionStateRead, plugin.PermissionMoodRead, plugin.PermissionMoodNudge,
		plugin.PermissionVoiceDirect,
		plugin.PermissionEventsLifecycle, plugin.PermissionEventsChat,
		plugin.PermissionSchedule, plugin.PermissionNotify, plugin.PermissionServiceCall,
		plugin.PermissionChatRead, plugin.PermissionChatSend, plugin.PermissionChatModerate,
	}, basics...)
	// needs 是各个方法需要的权限。
	needs = map[string]string{
		plugin.MethodHostGenerate:          plugin.PermissionModels,
		plugin.MethodHostSearch:            plugin.PermissionSearch,
		plugin.MethodHostRender:            plugin.PermissionRender,
		plugin.MethodStorageGet:            plugin.PermissionStorage,
		plugin.MethodStorageList:           plugin.PermissionStorage,
		plugin.MethodStorageWrite:          plugin.PermissionStorage,
		plugin.MethodHostStateQuery:        plugin.PermissionStateRead,
		plugin.MethodHostMoodGet:           plugin.PermissionMoodRead,
		plugin.MethodHostMoodNudge:         plugin.PermissionMoodNudge,
		plugin.MethodHostScheduleSet:       plugin.PermissionSchedule,
		plugin.MethodHostScheduleDelete:    plugin.PermissionSchedule,
		plugin.MethodHostScheduleList:      plugin.PermissionSchedule,
		plugin.MethodHostNotifySend:        plugin.PermissionNotify,
		plugin.MethodHostNotifySubscribe:   plugin.PermissionNotify,
		plugin.MethodHostNotifyUnsubscribe: plugin.PermissionNotify,
		plugin.MethodHostNotifyPublish:     plugin.PermissionNotify,
		plugin.MethodHostNotifyOptOut:      plugin.PermissionNotify,
		plugin.MethodHostChatRooms:         plugin.PermissionChatRead,
		plugin.MethodHostChatPeople:        plugin.PermissionChatRead,
		plugin.MethodHostChatMessages:      plugin.PermissionChatRead,
		plugin.MethodHostChatMedia:         plugin.PermissionChatRead,
		plugin.MethodHostChatSend:          plugin.PermissionChatSend,
		plugin.MethodHostChatEdit:          plugin.PermissionChatSend,
		plugin.MethodHostChatDelete:        plugin.PermissionChatSend,
		plugin.MethodHostChatModerate:      plugin.PermissionChatModerate,
	}
)

// isKnownPermission 判断权限标识是否受当前版本支持，允许按最小权限写为 service.call:<plugin-id>。
func isKnownPermission(id string) bool {
	if slices.Contains(known, id) {
		return true
	}
	if target, ok := strings.CutPrefix(id, plugin.PermissionServiceCall+":"); ok {
		return idPattern.MatchString(target)
	}
	return false
}

func validatePermissions(m *plugin.Manifest) error {
	for _, f := range m.Requires {
		if !slices.Contains(features, f) {
			return fmt.Errorf("%w: 插件需要 %s，这个版本的 MofuBot 还没有", ErrInvalid, f)
		}
	}
	seen := map[string]bool{}
	for _, p := range m.Permissions {
		if p.ID == "" || seen[p.ID] {
			return fmt.Errorf("%w: 权限的 id 为空或重复：%q", ErrInvalid, p.ID)
		}
		seen[p.ID] = true
		if !p.Optional && !isKnownPermission(p.ID) {
			return fmt.Errorf("%w: 插件需要权限 %s，这个版本的 MofuBot 还没有", ErrInvalid, p.ID)
		}
	}
	if m.DataVersion < 0 || m.DataVersion > 0 && !seen[plugin.PermissionStorage] {
		return fmt.Errorf("%w: 写了 data_version 就要申请 storage 权限", ErrInvalid)
	}
	return nil
}

// granted 是插件现在可以使用的权限，optional 是管理员给了的可选权限。
func granted(m *plugin.Manifest, optional []string) []string {
	if m.Permissions == nil {
		return basics
	}
	out := []string{}
	for _, p := range m.Permissions {
		if isKnownPermission(p.ID) && (!p.Optional || slices.Contains(optional, p.ID)) {
			out = append(out, p.ID)
		}
	}
	return out
}

// more 列出新版比现在多要的，包括新联系的网站。原来没有说明会联系哪些网站时不比较。
func more(old, next *plugin.Manifest, optional []string) []string {
	had, out := granted(old, optional), []string{}
	for _, id := range granted(next, nil) {
		if !slices.Contains(had, id) {
			out = append(out, id)
		}
	}
	if old.Network != nil {
		for _, host := range next.Network {
			if !slices.Contains(old.Network, host) {
				out = append(out, host)
			}
		}
		if next.Network == nil {
			out = append(out, "没有说明会联系哪些网站")
		}
	}
	return out
}

// permitted 判断插件能不能调用一个方法。
func (m *Manager) permitted(i *instance, method string) error {
	need := needs[method]
	m.mu.Lock()
	defer m.mu.Unlock()
	if need == "" || slices.Contains(granted(i.manifest, i.settings.Granted), need) {
		return nil
	}
	return &rpc.Error{Code: rpc.CodeInvalidParams, Message: fmt.Sprintf("插件没有 %s 权限", need)}
}

type callMeta struct {
	causationID  string
	eventDepth   int
	eventChain   []string
	serviceChain []string
}

type activeCall struct {
	scope   plugin.Scope
	moodKey string
	callMeta
}

// begin 登记一次调用，插件凭 Scope.Call 读写这个人的数据。调用结束后要执行 end。
func (m *Manager) begin(id string, out plugin.Scope) (_ plugin.Scope, end func()) {
	return m.beginCall(id, out, "")
}

func (m *Manager) beginCall(id string, out plugin.Scope, moodKey string) (_ plugin.Scope, end func()) {
	return m.beginExtended(id, out, moodKey, callMeta{})
}

func (m *Manager) beginExtended(id string, out plugin.Scope, moodKey string, meta callMeta) (_ plugin.Scope, end func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i := m.items[id]; i == nil || !slices.Contains(granted(i.manifest, i.settings.Granted), plugin.PermissionChatRead) {
		out.Message = nil
	}
	m.next++
	// 编号带上插件的标识，别的插件拿去也用不了。
	key := fmt.Sprintf("%s/%d", id, m.next)
	out.Call = key
	m.calls[key] = activeCall{scope: out, moodKey: moodKey, callMeta: meta}
	return out, func() {
		m.mu.Lock()
		delete(m.calls, key)
		m.mu.Unlock()
	}
}

func (m *Manager) storage(ctx context.Context, i *instance, method string, raw json.RawMessage) (any, error) {
	id := i.manifest.ID
	m.mu.Lock()
	access := pluginstore.Access{
		Users: slices.Contains(granted(i.manifest, i.settings.Granted), plugin.PermissionUsers), Migrating: i.migrating,
		Find: func(call string) (plugin.Scope, bool) {
			m.mu.Lock()
			defer m.mu.Unlock()
			c, ok := m.calls[call]
			return c.scope, ok && strings.HasPrefix(call, id+"/")
		},
	}
	m.mu.Unlock()
	return m.Data.Serve(ctx, id, access, method, raw)
}

// allowOptional 只留下插件申请过的可选权限。
func allowOptional(manifest *plugin.Manifest, list []string) []string {
	out := []string{}
	for _, p := range manifest.Permissions {
		if p.Optional && slices.Contains(list, p.ID) {
			out = append(out, p.ID)
		}
	}
	slices.SortFunc(out, cmp.Compare[string])
	return out
}
