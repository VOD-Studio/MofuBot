package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/internal/models"
	outlets "github.com/VOD-Studio/mofubot/internal/platform"
	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	// watchTimeout 是看一条消息最长多久，这期间同一个机器人的消息都等着。
	watchTimeout = 2 * time.Second
	pressTimeout = 10 * time.Second
	// maxLook 与 maxLookSize 限制交给识图模型的图片。
	maxLook     = 4
	maxLookSize = 1 << 20
)

// Rooms 是聊天平台上的聊天室，见 platform.Service。
type Rooms interface {
	Rooms(ctx context.Context, p plugin.ChatRoomsParams) ([]plugin.ChatRoom, error)
	People(ctx context.Context, p plugin.ChatPeopleParams) ([]plugin.ChatPerson, error)
	Media(ctx context.Context, room plugin.RoomRef, ref string, w io.Writer) error
	Say(ctx context.Context, p plugin.ChatSendParams) (plugin.ChatSent, error)
	Edit(ctx context.Context, p plugin.ChatEditParams) error
	Erase(ctx context.Context, room plugin.RoomRef, ids []string, own bool) error
	Punish(ctx context.Context, p plugin.ChatModerateParams) error
	Manages(ctx context.Context, room, person string) bool
}

// History 见 chat.Service.History。
type History func(ctx context.Context, p plugin.ChatMessagesParams) ([]plugin.ChatMessage, error)

func roomScope(r plugin.RoomRef) assistant.Scope {
	return assistant.Scope{SiteID: r.SiteID, Owner: "room:" + r.RoomID, Room: true, RoomID: r.RoomID}
}

// source 补上引起这次调用的消息：模型用工具时只知道它的编号，发言的人能不能管理也可能还没有查过。
func (m *Manager) source(ctx context.Context, id string, s assistant.Scope) assistant.Scope {
	m.mu.Lock()
	i := m.items[id]
	allowed := i != nil && slices.Contains(granted(i.manifest, i.settings.Granted), plugin.PermissionChatRead)
	m.mu.Unlock()
	if !allowed || !s.Room || s.Comments || m.History == nil {
		return s
	}
	if s.Message == nil && s.MessageID != "" {
		list, err := m.History(ctx, plugin.ChatMessagesParams{Room: plugin.RoomRef{SiteID: s.SiteID, RoomID: s.RoomID}, IDs: []string{s.MessageID}})
		if err != nil || len(list) == 0 {
			return s
		}
		s.Message = &list[0]
	}
	if v := s.Message; v != nil && !v.Direct && !v.Sender.Manage && m.Rooms != nil && strings.HasPrefix(s.RoomID, assistant.ExternalPrefix) && m.Rooms.Manages(ctx, s.RoomID, v.Sender.ID) {
		copied := *v
		copied.Sender.Manage = true
		s.Message = &copied
	}
	return s
}

// listeners 按先后列出声明了钩子、又有权限的插件。能管群的在前，它们处理掉的消息别的插件就不用看了。
func (m *Manager) listeners(hook, permission string, usable func(i *instance) bool) (out []active) {
	first := map[string]bool{}
	m.mu.Lock()
	for id, i := range m.items {
		allowed := granted(i.manifest, i.settings.Granted)
		if i.process == nil || !slices.Contains(i.process.caps.Hooks, hook) || !slices.Contains(allowed, permission) || !usable(i) {
			continue
		}
		first[id] = slices.Contains(allowed, plugin.PermissionChatModerate)
		out = append(out, active{id, chatName(i.manifest), m, i.process})
	}
	m.mu.Unlock()
	slices.SortFunc(out, func(a, b active) int {
		if first[a.id] != first[b.id] {
			if first[a.id] {
				return -1
			}
			return 1
		}
		return strings.Compare(a.id, b.id)
	})
	return out
}

func (m *Manager) watchers(s assistant.Scope) []active {
	return m.listeners(plugin.HookMessage, plugin.PermissionChatRead, func(i *instance) bool { return m.usable(i, s) })
}

// Reads 判断有没有插件能读这里的消息。查历史、订阅事件的插件不一定注册了消息钩子。
func (m *Manager) Reads(room plugin.RoomRef) bool {
	s := roomScope(room)
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, i := range m.items {
		if i.process != nil && m.usable(i, s) && slices.Contains(granted(i.manifest, i.settings.Granted), plugin.PermissionChatRead) {
			return true
		}
	}
	return false
}

// Watch 实现 chat.Watcher。插件出错或太慢时当作没有处理。
func (m *Manager) Watch(ctx context.Context, s assistant.Scope, message plugin.ChatMessage) bool {
	for _, a := range m.watchers(s) {
		if m.breakerOpen(a.id, time.Now()) {
			continue
		}
		who, end := m.beginCall(a.id, m.ScopeOf(s), s.MoodKey)
		var out plugin.MessageResult
		err := a.call(ctx, watchTimeout, plugin.MethodMessage, plugin.MessageParams{Scope: who, Message: message}, &out)
		end()
		m.recordHookResult(a.id, err, time.Now())
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("插件没有看完聊天室的消息", "plugin", a.id, "error", err)
			}
			continue
		}
		if out.Handled {
			return true
		}
	}
	return false
}

// Moved 把群成员的变化告诉插件。
func (m *Manager) Moved(ctx context.Context, p plugin.MemberParams) {
	s := roomScope(p.Room)
	for _, a := range m.listeners(plugin.HookMember, plugin.PermissionChatRead, func(i *instance) bool { return m.usable(i, s) }) {
		who, end := m.beginCall(a.id, m.ScopeOf(s), "")
		p.Scope = who
		if err := a.call(ctx, hookTimeout, plugin.MethodMember, p, nil); err != nil && ctx.Err() == nil {
			slog.Warn("插件没有处理群成员的变化", "plugin", a.id, "error", err)
		}
		end()
	}
}

// buttonOwner 是按钮里代表插件的几个字，平台限制按钮带的内容，放不下完整的标识。
func buttonOwner(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:4])
}

// Pressed 把按钮交给发出它的插件。
//
// 按钮可能发在私聊里，例如请管理员处理的举报，这时不管使用范围里写了哪些聊天室，只看插件在这个渠道开没开。
func (m *Manager) Pressed(ctx context.Context, p plugin.PressParams) plugin.PressResult {
	owner, data, _ := strings.Cut(p.Data, "/")
	p.Data = data
	list := m.listeners(plugin.HookPress, plugin.PermissionChatSend, func(i *instance) bool {
		return buttonOwner(i.manifest.ID) == owner && m.reaches(i, p.Room)
	})
	if len(list) == 0 {
		return plugin.PressResult{Toast: "这个按钮现在用不了"}
	}
	a := list[0]
	s := roomScope(p.Room)
	s.Speaker = assistant.Speaker{ID: p.Person.ID, Name: p.Person.Name}
	who, end := m.beginCall(a.id, m.ScopeOf(s), "")
	defer end()
	p.Scope = who
	var out plugin.PressResult
	if err := a.call(ctx, pressTimeout, plugin.MethodPress, p, &out); err != nil {
		slog.Warn("插件没有处理按钮", "plugin", a.id, "error", err)
		return plugin.PressResult{Toast: "没有成功，过一会儿再试"}
	}
	return out
}

// reaches 判断插件在聊天室所在的渠道开没开，不看具体是哪个聊天室。由调用方持有 mu。
func (m *Manager) reaches(i *instance, r plugin.RoomRef) bool {
	ch, _ := m.channelAndPlatform(roomScope(r))
	if !supportsChannel(i.manifest.Channels, ch) {
		return false
	}
	return (len(i.settings.Sites) == 0 || slices.Contains(i.settings.Sites, r.SiteID)) && !m.off[assistant.PlaceOf(r.SiteID, r.RoomID)][i.manifest.ID]
}

func refusedCall(code int, format string, args ...any) error {
	return &rpc.Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// chatError 换成插件认得出的错误。
func chatError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, outlets.ErrUnsupported):
		return refusedCall(plugin.CodeUnsupported, "%s", err)
	case errors.Is(err, outlets.ErrTooLarge):
		return refusedCall(plugin.CodeTooLarge, "%s", err)
	case errors.Is(err, outlets.ErrRefused):
		return refusedCall(plugin.CodeRefused, "%s", err)
	case errors.Is(err, outlets.ErrInvalid):
		return refusedCall(rpc.CodeInvalidParams, "%s", err)
	case errors.Is(err, store.ErrNotFound):
		return refusedCall(rpc.CodeInvalidParams, "没有这个聊天室")
	}
	return err
}

// inside 检查插件能不能用在这个聊天室。
func (m *Manager) inside(i *instance, r plugin.RoomRef) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.SiteID == "" || r.RoomID == "" {
		return refusedCall(rpc.CodeInvalidParams, "需要写明是哪个聊天室")
	}
	if !m.usable(i, roomScope(r)) {
		return refusedCall(plugin.CodeRefused, "插件的使用范围不包括这个聊天室")
	}
	return nil
}

func claim(id string, list [][]plugin.ChatButton) error {
	for _, row := range list {
		for i, b := range row {
			if len(b.Data) > plugin.MaxButtonData {
				return refusedCall(rpc.CodeInvalidParams, "按钮的 data 最多 %d 字节", plugin.MaxButtonData)
			}
			if b.Data != "" {
				row[i].Data = "p/" + buttonOwner(id) + "/" + b.Data
			}
		}
	}
	return nil
}

func (m *Manager) handleChat(ctx context.Context, i *instance, method string, raw json.RawMessage) (any, error) {
	if m.Rooms == nil {
		return nil, refusedCall(plugin.CodeUnsupported, "没有接入聊天平台")
	}
	out, err := m.serveChat(ctx, i, method, raw)
	return out, chatError(err)
}

func (m *Manager) serveChat(ctx context.Context, i *instance, method string, raw json.RawMessage) (any, error) {
	read := func(v any) error {
		if err := json.Unmarshal(raw, v); err != nil {
			return refusedCall(rpc.CodeInvalidParams, "%s", err)
		}
		return nil
	}
	switch method {
	case plugin.MethodHostChatRooms:
		var in plugin.ChatRoomsParams
		if err := read(&in); err != nil {
			return nil, err
		}
		list, err := m.Rooms.Rooms(ctx, in)
		m.mu.Lock()
		defer m.mu.Unlock()
		return slices.DeleteFunc(list, func(r plugin.ChatRoom) bool { return !m.usable(i, roomScope(r.RoomRef)) }), err
	case plugin.MethodHostChatPeople:
		var in plugin.ChatPeopleParams
		if err := errors.Join(read(&in), m.inside(i, in.Room)); err != nil {
			return nil, err
		}
		return m.Rooms.People(ctx, in)
	case plugin.MethodHostChatMessages:
		var in plugin.ChatMessagesParams
		if err := errors.Join(read(&in), m.inside(i, in.Room)); err != nil {
			return nil, err
		}
		return m.History(ctx, in)
	case plugin.MethodHostChatMedia:
		var in plugin.ChatMediaParams
		if err := errors.Join(read(&in), m.inside(i, in.Room)); err != nil {
			return nil, err
		}
		return m.keep(ctx, i.manifest.ID, in)
	case plugin.MethodHostChatSend:
		var in plugin.ChatSendParams
		if err := errors.Join(read(&in), m.inside(i, in.Room), claim(i.manifest.ID, in.Buttons)); err != nil {
			return nil, err
		}
		return m.Rooms.Say(ctx, in)
	case plugin.MethodHostChatEdit:
		var in plugin.ChatEditParams
		if err := errors.Join(read(&in), m.inside(i, in.Room), claim(i.manifest.ID, in.Buttons)); err != nil {
			return nil, err
		}
		return struct{}{}, m.Rooms.Edit(ctx, in)
	case plugin.MethodHostChatDelete:
		var in plugin.ChatDeleteParams
		if err := errors.Join(read(&in), m.inside(i, in.Room)); err != nil {
			return nil, err
		}
		return struct{}{}, m.Rooms.Erase(ctx, in.Room, in.MessageIDs, true)
	case plugin.MethodHostChatModerate:
		var in plugin.ChatModerateParams
		if err := errors.Join(read(&in), m.inside(i, in.Room)); err != nil {
			return nil, err
		}
		return struct{}{}, m.moderate(ctx, i, in)
	}
	return nil, refusedCall(rpc.CodeMethodNotFound, "不支持的方法 %s", method)
}

// moderate 执行管群的动作，每一次都写进插件的日志，管理员查得到是谁被怎么处理了。
func (m *Manager) moderate(ctx context.Context, i *instance, in plugin.ChatModerateParams) error {
	what := map[string]string{plugin.ModerateDelete: "删除消息", plugin.ModerateMute: "禁言", plugin.ModerateUnmute: "解除禁言", plugin.ModerateKick: "移出群", plugin.ModerateBan: "封禁", plugin.ModerateUnban: "解除封禁"}[in.Action]
	if what == "" || in.Seconds < 0 {
		return refusedCall(rpc.CodeInvalidParams, "不认识的动作 %q，或时长不对", in.Action)
	}
	who, err := in.Person, error(nil)
	if in.Action == plugin.ModerateDelete {
		who = fmt.Sprintf("%d 条", len(in.MessageIDs))
		err = m.Rooms.Erase(ctx, in.Room, in.MessageIDs, false)
	} else {
		err = m.Rooms.Punish(ctx, in)
	}
	if err != nil {
		i.logs.Note("%s没有成功，%s，在 %s：%s", what, who, in.Room.RoomID, err)
		return err
	}
	i.logs.Note("%s，%s，在 %s", what, who, in.Room.RoomID)
	return nil
}

// keep 把附件存成插件读得到的文件，和界面里上传的放在一起，一天后删掉。
func (m *Manager) keep(ctx context.Context, id string, in plugin.ChatMediaParams) (plugin.Upload, error) {
	if in.Ref == "" {
		return plugin.Upload{}, refusedCall(plugin.CodeUnsupported, "这个附件取不到")
	}
	dir := m.uploads(id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return plugin.Upload{}, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return plugin.Upload{}, err
	}
	defer func() { _ = root.Close() }()
	sweep(root)
	out := plugin.Upload{ID: store.NewID("file"), Name: plainName(in.Name)}
	name := out.ID + plainExt(out.Name)
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return plugin.Upload{}, err
	}
	err = m.Rooms.Media(ctx, in.Room, in.Ref, f)
	if info, stat := f.Stat(); stat == nil {
		out.Size = info.Size()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		_ = root.Remove(name)
		return plugin.Upload{}, err
	}
	out.Path = filepath.Join(dir, name)
	return out, nil
}

// see 让识图模型看图回答。
func (m *Manager) see(ctx context.Context, in plugin.HostGenerateParams) (any, error) {
	if len(in.Images) > maxLook {
		return nil, refusedCall(rpc.CodeInvalidParams, "一次最多看 %d 张图片", maxLook)
	}
	parts := []llm.Part{}
	for _, image := range in.Images {
		if !strings.HasPrefix(image, "data:image/") || len(image) > maxLookSize*4/3+100 {
			return nil, refusedCall(rpc.CodeInvalidParams, "图片要写成 data URL，每张不超过 1 MB")
		}
		parts = append(parts, llm.Part{Image: image})
	}
	if !m.Models.SupportsVision(ctx, models.TaskVision) {
		return nil, refusedCall(plugin.CodeUnsupported, "没有配置能看图的模型")
	}
	resp, err := m.Models.Generate(ctx, models.Call{Task: models.TaskVision, SiteID: in.SiteID, Quick: true},
		llm.Request{System: in.System, Messages: []llm.Message{{Role: llm.RoleUser, Parts: append(parts, llm.Part{Text: in.Prompt})}}}, nil)
	if err != nil {
		return nil, err
	}
	return plugin.Result{Text: resp.Message.Text()}, nil
}
