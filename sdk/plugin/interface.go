package plugin

import (
	"context"
	"encoding/json"

	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

// 界面出现的位置。
const (
	// AtSettings 是插件详情的“设置”里，配置项下面。再复杂的配置也放在这里，不占导航。
	AtSettings = "settings"
	// AtApp 是独立的应用，每种观众最多一个，里面用路径分成几页。给管理员的在后台打开，其他的有自己的网页，
	// 入口在聊天窗口和 Host.Link 给出的网址里。
	AtApp = "app"
	// AtOverview 是概览的小组件，由管理员添加。
	AtOverview = "overview.card"
	// AtRobot 是机器人编辑页的一栏，UIRequest.Context 里有 robot。
	AtRobot = "robot.tab"
	// AtToolbar 是聊天窗口输入框旁的工具。它和 AtMessage 都只是一个按钮，点了就用 ActionRun 执行 Act，不用写 Open。
	// 结果里的 Toast 显示给他看，To 打开自己的个人应用里的这个路径，其他的没有作用。
	AtToolbar = "chat.toolbar"
	// AtMessage 是聊天窗口里一条消息的菜单，UIRequest.Context 里有 message（编号）和 text（内容）。
	// 只有本人点了，插件才拿到那一条。
	AtMessage = "message.menu"
)

// ActionRun 是点了 AtToolbar 或 AtMessage 时的 UIRequest.Action。
const ActionRun = "run"

// 界面给谁看。
const (
	// ForAdmin 是后台的管理员。它不代表任何用户，读不到个人数据。
	ForAdmin = "admin"
	// ForUser 是登录了网站的用户，看到的是自己的数据。
	ForUser = "user"
	// ForSite 是同一个网站里所有登录的用户，看到的是同一份。Viewer.Admin 说明是不是网站管理员。
	ForSite = "site"
	// ForRoom 是一个聊天室里的人，看到的是同一份。Viewer.Manage 说明能不能管理这个聊天室。
	// 每次打开和操作都会向网站或聊天平台核对他还在不在里面，网站没有提供核对时不能打开。
	ForRoom = "room"
)

// 界面怎么显示。
const (
	// ViewTree 由 Open 返回组件树。
	ViewTree = "tree"
	// ViewApp 是安装包 web 文件夹里自己写的网页，在隔离的框里运行，通过 Call 与插件往来。
	ViewApp = "app"
)

// UIInfo 是清单里的一个界面。
type UIInfo struct {
	// ID 由小写字母、数字和连字符组成，会出现在地址里。
	ID string `json:"id"`
	At string `json:"at" enum:"settings,app,overview.card,robot.tab,chat.toolbar,message.menu"`
	// Audience 是给谁看，只有 AtApp 四种都行，AtToolbar 和 AtMessage 给用户，其余给管理员。
	Audience string `json:"audience" enum:"admin,user,site,room"`
	// View 是怎么显示，不写时是组件树。
	View string `json:"view,omitempty" enum:"tree,app"`
	// Entry 是 ViewApp 的网页，在 web 文件夹里的位置，不写时是 index.html。
	Entry string `json:"entry,omitempty"`
	Title string `json:"title"`
	// Locales 是标题的其他写法。
	Locales map[string]string `json:"locales,omitempty"`
	Icon    string            `json:"icon,omitempty"`
}

// Viewer 是正在看界面的人，由 MofuBot 认证后填写。
type Viewer struct {
	Audience string `json:"audience" enum:"admin,user,site,room"`
	// SiteID 和 UserID 在 ForAdmin 时为空。UserID 与 Scope.Speaker 相同，命令和界面用的是同一份数据。
	SiteID string `json:"site_id,omitempty"`
	UserID string `json:"user_id,omitempty"`
	Name   string `json:"name,omitempty"`
	// Admin 表示是网站管理员。
	Admin bool `json:"admin,omitempty"`
	// RoomID 和 RoomName 只在 ForRoom 时有，Manage 表示能管理这个聊天室，例如群主和管理员。
	RoomID   string `json:"room_id,omitempty"`
	RoomName string `json:"room_name,omitempty"`
	Manage   bool   `json:"manage,omitempty"`
}

// Route 是界面里的位置，可以收藏、分享和返回。选中的、筛选的和翻到的页都在 Query 里。
type Route struct {
	// Path 以 / 开头。
	Path  string            `json:"path"`
	Query map[string]string `json:"query,omitempty"`
}

// UIRequest 是 ui/open 和 ui/act 的参数。处理需要的都在里面，不要用进程里的变量记住谁选了什么。
type UIRequest struct {
	UI string `json:"ui"`
	// Instance 是这一次打开，关掉再开会变，推送时用它指明更新哪一个。
	Instance string `json:"instance"`
	Viewer   Viewer `json:"viewer"`
	// Lang 是界面的语言，zh、en 或 ja。
	Lang  string `json:"lang"`
	Route Route  `json:"route"`
	// Context 是位置给的内容，见各个 At。
	Context map[string]string `json:"context,omitempty"`
	// Action 和 Args 来自被点的操作，Form 是一起提交的表单。
	Action string         `json:"action,omitempty"`
	Args   map[string]any `json:"args,omitempty"`
	Form   map[string]any `json:"form,omitempty"`
	// Files 是表单里上传的文件，Form 里对应的那一项是它的 ID。需要 uploads 权限。
	Files []Upload `json:"files,omitempty"`
	// Call 的用法见 Scope.Call。
	Call string `json:"call,omitempty"`
}

// Upload 是上传的文件。MofuBot 一天后删掉它，要留下的挪到自己的文件夹。
type Upload struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	// Path 是文件所在的位置。
	Path string `json:"path"`
}

// File 找到表单里 key 这一项上传的文件，没有传时为空。
func (r UIRequest) File(key string) *Upload {
	for i, f := range r.Files {
		if r.Form[key] == f.ID {
			return &r.Files[i]
		}
	}
	return nil
}

// AppRequest 是 app/call 的参数，由独立前端用 host.call 发来。Viewer 由 MofuBot 填写，前端改不了。
type AppRequest struct {
	UI       string `json:"ui"`
	Instance string `json:"instance"`
	Viewer   Viewer `json:"viewer"`
	Lang     string `json:"lang"`
	// Context 是界面所在的地方，和 UIRequest.Context 相同。
	Context map[string]string `json:"context,omitempty"`
	// Method 由插件自己起名，例如 queue/add。Params 不可信，要检查。
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
	// Files 是 Params 里提到的文件，前端用 host.upload 得到编号。需要 uploads 权限。
	Files []Upload `json:"files,omitempty"`
	// Call 的用法见 Scope.Call。
	Call string `json:"call,omitempty"`
}

// Decode 把 Params 读进 v。
func (r AppRequest) Decode(v any) error {
	if len(r.Params) == 0 {
		return nil
	}
	return json.Unmarshal(r.Params, v)
}

// HostLinkParams 是 host/link 的参数，Call 由 SDK 填写。
type HostLinkParams struct {
	UI    string `json:"ui"`
	Route Route  `json:"route"`
	Call  string `json:"call"`
}

// HostLinkResult 是能打开应用的网址。
type HostLinkResult struct {
	URL string `json:"url"`
}

// Param 读取地址里的参数，没有时用 fallback。
func (r UIRequest) Param(name, fallback string) string {
	if v := r.Route.Query[name]; v != "" {
		return v
	}
	return fallback
}

// UICloseParams 是 ui/close 通知的参数。
type UICloseParams struct {
	UI       string `json:"ui"`
	Instance string `json:"instance"`
}

// UIPushParams 是 ui/push 的参数。Instance 和 UI 二选一：前者更新一个，后者更新它所有打开的实例。
type UIPushParams struct {
	Instance string `json:"instance,omitempty"`
	UI       string `json:"ui,omitempty"`
	// SiteID、UserID 和 RoomID 与 UI 一起用，只更新这个人或这个聊天室的，留空时更新所有人的。
	SiteID string `json:"site_id,omitempty"`
	UserID string `json:"user_id,omitempty"`
	RoomID string `json:"room_id,omitempty"`
	// Ops 是局部更新。Reload 让界面自己重新索取，更新多人时用它，免得把一个人的数据推给别人。
	Ops    []ui.Op `json:"ops,omitempty"`
	Reload bool    `json:"reload,omitempty"`
	// Event 是告诉独立前端发生了什么，它用 host.on 接收，Data 是内容。组件树的界面没有它。
	Event string `json:"event,omitempty"`
	Data  any    `json:"data,omitempty"`
}

// UIPushResult 说明更新了几个打开的界面。
type UIPushResult struct {
	Reached int `json:"reached"`
}

// UIHandler 提供一个界面，ID 与 plugin.json 里的相同。
type UIHandler struct {
	ID   string
	Open func(ctx context.Context, r UIRequest) (ui.View, error)
	// Act 执行操作，按 r.Action 区分。返回空的 Reply 表示界面没有变化。
	Act func(ctx context.Context, r UIRequest) (ui.Reply, error)
	// Call 回应独立前端的 host.call，按 r.Method 区分，结果会变成 JSON。里面写成 remote:https://… 或 asset:… 的整段文字，
	// 会换成前端能直接用作图片地址的写法。
	Call func(ctx context.Context, r AppRequest) (any, error)
	// Close 在界面关掉后执行，用来停下为它做的准备。
	Close func(instance string)
}

// Link 返回能打开应用的网址，发给正在说话的人。ui 是清单里给用户、网站或聊天室看的应用，
// 聊天室的应用只能在聊天室里取。只能在处理命令、工具和钩子时使用，没有地址可用时返回错误，这时不提就好。
func (h *Host) Link(ctx context.Context, ui string, to Route) (string, error) {
	in := HostLinkParams{UI: ui, Route: to}
	in.Call, _ = ctx.Value(callKey{}).(string)
	var out HostLinkResult
	err := h.conn.Call(ctx, MethodHostLink, in, &out)
	return out.URL, err
}

// Push 更新已经打开的界面，返回更新了几个。没有人开着时什么也不做。
func (h *Host) Push(ctx context.Context, p UIPushParams) (int, error) {
	var out UIPushResult
	err := h.conn.Call(ctx, MethodUIPush, p, &out)
	return out.Reached, err
}
