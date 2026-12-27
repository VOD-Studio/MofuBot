package plugin

import (
	"context"

	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

// 界面出现的位置。
const (
	// AtSettings 是插件详情的“设置”里，配置项下面。再复杂的配置也放在这里，不占导航。
	AtSettings = "settings"
	// AtApp 是独立的应用，每种观众最多一个，里面用路径分成几页。
	AtApp = "app"
	// AtOverview 是概览的小组件，由管理员添加。
	AtOverview = "overview.card"
	// AtRobot 是机器人编辑页的一栏，UIRequest.Context 里有 robot。
	AtRobot = "robot.tab"
	// AtToolbar 是聊天窗口输入框旁的工具。
	AtToolbar = "chat.toolbar"
	// AtMessage 是聊天窗口里一条消息的菜单，UIRequest.Context 里有 message。
	AtMessage = "message.menu"
)

// 界面给谁看。
const (
	// ForAdmin 是后台的管理员。它不代表任何用户，读不到个人数据。
	ForAdmin = "admin"
	// ForUser 是登录了网站的用户，看到的是自己的数据。
	ForUser = "user"
)

// UIInfo 是清单里的一个界面。
type UIInfo struct {
	// ID 由小写字母、数字和连字符组成，会出现在地址里。
	ID string `json:"id"`
	At string `json:"at" enum:"settings,app,overview.card,robot.tab,chat.toolbar,message.menu"`
	// Audience 是给谁看，只有 AtApp 两种都行，AtToolbar 和 AtMessage 给用户，其余给管理员。
	Audience string `json:"audience" enum:"admin,user"`
	// View 是怎么显示，现在只有组件树，可以不写。
	View  string `json:"view,omitempty" enum:"tree"`
	Title string `json:"title"`
	// Locales 是标题的其他写法。
	Locales map[string]string `json:"locales,omitempty"`
	Icon    string            `json:"icon,omitempty"`
}

// Viewer 是正在看界面的人，由 MofuBot 认证后填写。
type Viewer struct {
	Audience string `json:"audience" enum:"admin,user"`
	// SiteID 和 UserID 在 ForAdmin 时为空。UserID 与 Scope.Speaker 相同，命令和界面用的是同一份数据。
	SiteID string `json:"site_id,omitempty"`
	UserID string `json:"user_id,omitempty"`
	Name   string `json:"name,omitempty"`
	// Admin 表示是网站管理员。
	Admin bool `json:"admin,omitempty"`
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
	// SiteID 和 UserID 与 UI 一起用，只更新这个人的，留空时更新所有人的。
	SiteID string `json:"site_id,omitempty"`
	UserID string `json:"user_id,omitempty"`
	// Ops 是局部更新。Reload 让界面自己重新索取，更新多人时用它，免得把一个人的数据推给别人。
	Ops    []ui.Op `json:"ops,omitempty"`
	Reload bool    `json:"reload,omitempty"`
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
	// Close 在界面关掉后执行，用来停下为它做的准备。
	Close func(instance string)
}

// Push 更新已经打开的界面，返回更新了几个。没有人开着时什么也不做。
func (h *Host) Push(ctx context.Context, p UIPushParams) (int, error) {
	var out UIPushResult
	err := h.conn.Call(ctx, MethodUIPush, p, &out)
	return out.Reached, err
}
