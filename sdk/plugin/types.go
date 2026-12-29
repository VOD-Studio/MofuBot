// Package plugin 用于编写 MofuBot 插件。
//
// 插件是由 MofuBot 启动的独立程序，通过标准输入输出收发按行分隔的 JSON-RPC 2.0
// 消息，因此可以用任何语言编写；本包是 Go 语言的封装。约定见 README.md。
package plugin

import (
	"encoding/json"

	"github.com/VOD-Studio/mofubot/internal/llm"
)

// ProtocolVersion 是插件协议版本，不兼容的变化才会递增。
const ProtocolVersion = 1

// MofuBot 调用插件的方法。
const (
	MethodInitialize = "initialize"
	MethodTool       = "tool/call"
	MethodCommand    = "command/run"
	MethodBefore     = "hook/before"
	MethodContext    = "hook/context"
	MethodAfter      = "hook/after"
	MethodGenerate   = "model/generate"
	MethodEmbed      = "model/embed"
	// MethodPage 在管理员打开插件带来的页面时索取内容，MethodAct 在点了页面里的按钮后调用。
	MethodPage = "page/open"
	MethodAct  = "page/act"
	// MethodUIOpen 索取一个界面，MethodUIAct 执行里面的操作，MethodUIClose 是界面关掉后的通知。
	MethodUIOpen  = "ui/open"
	MethodUIAct   = "ui/act"
	MethodUIClose = "ui/close"
	// MethodAppCall 是独立前端用 host.call 发来的请求。
	MethodAppCall = "app/call"
	// MethodState 按需索取插件维护的角色状态快照，宿主按 ValidUntil 缓存。
	MethodState = "state/snapshot"
	// MethodDecide 在决定是否参与聊天之前征询插件的行为建议。
	MethodDecide = "hook/decide"
	// MethodVoice 在语音合成前征询语音演绎插件的本次演绎建议。
	MethodVoice = "hook/voice"
	// MethodEventDeliver 宿主向插件投递异步事件，不阻塞对话主链路。
	MethodEventDeliver = "event/deliver"
	// MethodScheduleFire 宿主持久化定时任务到点后唤醒插件执行。
	MethodScheduleFire = "schedule/fire"
	// MethodServiceCall 宿主代其他已授权插件调用本插件公开的服务方法。
	MethodServiceCall = "service/call"
	// MethodHealth 让插件检查自己依赖的数据来源。
	MethodHealth = "health/check"
	// MethodMessage 在 MofuBot 理会一条聊天室消息之前先交给插件看，MethodMember 是群成员有变化，
	// MethodPress 是有人点了插件发出的按钮。
	MethodMessage = "hook/message"
	MethodMember  = "hook/member"
	MethodPress   = "hook/press"
)

// 插件调用 MofuBot 的方法。
const (
	// MethodDelta 是通知，携带 model/generate 的流式增量。
	MethodDelta        = "model/delta"
	MethodHostGenerate = "host/generate"
	MethodHostSearch   = "host/search"
	MethodHostRender   = "host/render"
	// 以下三个需要 storage 权限。
	MethodStorageGet   = "storage/get"
	MethodStorageList  = "storage/list"
	MethodStorageWrite = "storage/write"
	// MethodUIPush 更新已经打开的界面。
	MethodUIPush = "ui/push"
	// MethodHostLink 要一个能打开应用的网址。
	MethodHostLink = "host/link"
	// MethodHostStatePublish 发布或清除插件自己命名空间下的角色状态，不需要额外权限。
	MethodHostStatePublish = "host/state.publish"
	// MethodHostStateQuery 查询当前角色在各插件中的活跃状态，需要 state.read 权限。
	MethodHostStateQuery = "host/state.query"
	// MethodHostMoodGet 读取宿主维护的动态心情，需要 mood.read 权限。
	MethodHostMoodGet = "host/mood.get"
	// MethodHostMoodNudge 向宿主提出温和的心情影响建议，需要 mood.nudge 权限。
	MethodHostMoodNudge = "host/mood.nudge"
	// MethodHostEventEmit 向订阅方发出插件命名空间事件（plugin.<id>.<name>）。
	MethodHostEventEmit = "host/event.emit"
	// 以下三个需要 schedule 权限。
	MethodHostScheduleSet    = "host/schedule.set"
	MethodHostScheduleDelete = "host/schedule.delete"
	MethodHostScheduleList   = "host/schedule.list"
	// 以下五个需要 notify 权限。
	MethodHostNotifySend        = "host/notify.send"
	MethodHostNotifySubscribe   = "host/notify.subscribe"
	MethodHostNotifyUnsubscribe = "host/notify.unsubscribe"
	MethodHostNotifyPublish     = "host/notify.publish"
	MethodHostNotifyOptOut      = "host/notify.optout"
	// MethodHostServiceCall 调用其他插件公开的服务方法，需要 service.call 或 service.call:<id> 权限。
	MethodHostServiceCall = "host/service.call"
	// MethodHostCallHold 让一次调用在返回以后继续有效，MethodHostCallRelease 表示做完了。
	MethodHostCallHold    = "host/call.hold"
	MethodHostCallRelease = "host/call.release"
	// 以下四个需要 chat.read 权限。
	MethodHostChatRooms    = "host/chat.rooms"
	MethodHostChatPeople   = "host/chat.people"
	MethodHostChatMessages = "host/chat.messages"
	MethodHostChatMedia    = "host/chat.media"
	// 以下三个需要 chat.send 权限。
	MethodHostChatSend   = "host/chat.send"
	MethodHostChatEdit   = "host/chat.edit"
	MethodHostChatDelete = "host/chat.delete"
	// MethodHostChatModerate 需要 chat.moderate 权限。
	MethodHostChatModerate = "host/chat.moderate"
)

// MofuBot 提供的能力，插件离不开时写进 Manifest.Requires，也可在 InitializeParams.Features 中软探测。
const (
	FeatureStorage = "storage/1"
	// FeatureTree 是用组件树显示界面。
	FeatureTree = "ui.tree/1"
	// FeatureApp 是安装包里带着自己的前端，以及给网站和聊天室看的应用。
	FeatureApp      = "ui.app/1"
	FeatureState    = "state/1"
	FeatureBehavior = "behavior/1"
	FeatureVoice    = "voice/1"
	FeatureEvents   = "events/1"
	FeatureSchedule = "schedule/1"
	FeatureNotify   = "notify/1"
	FeatureServices = "services/1"
	// FeatureBackground 是返回以后继续做，FeatureHealth 是检查数据来源。
	FeatureBackground = "background/1"
	FeatureHealth     = "health/1"
	// FeatureChat 是看聊天平台上的消息、发消息和按钮，FeatureModeration 是管群。
	FeatureChat       = "chat/1"
	FeatureModeration = "moderation/1"
)

// 可以申请的权限。插件进程能自己联网和读写文件，权限只约束经过 MofuBot 的请求。
const (
	// PermissionStorage 保存自己的数据。
	PermissionStorage = "storage"
	// PermissionUsers 读取存在插件里的全部用户的数据，没有它时只能读写正在使用的人自己的。
	PermissionUsers = "users.read"
	// PermissionModels 使用后台配置的模型。
	PermissionModels = "models"
	// PermissionSearch 检索网站的公开内容。
	PermissionSearch = "search"
	// PermissionRender 把网页渲染成图片。
	PermissionRender = "render"
	// PermissionUploads 在界面里接收上传的文件。
	PermissionUploads = "uploads"
	// PermissionStateRead 读取其他插件发布的角色状态摘要。
	PermissionStateRead = "state.read"
	// PermissionMoodRead 读取宿主维护的角色动态心情。
	PermissionMoodRead = "mood.read"
	// PermissionMoodNudge 向宿主提交有界的心情影响建议。
	PermissionMoodNudge = "mood.nudge"
	// PermissionVoiceDirect 在语音合成前提供语气、重音与声音事件演绎建议。
	PermissionVoiceDirect = "voice.direct"
	// PermissionEventsLifecycle 订阅插件与角色生命周期事件及已授权的插件间事件。
	PermissionEventsLifecycle = "events.lifecycle"
	// PermissionEventsChat 订阅聊天消息、提及、回复与语音等对话事件。
	PermissionEventsChat = "events.chat"
	// PermissionSchedule 注册、查询与取消宿主持久化定时任务。
	PermissionSchedule = "schedule"
	// PermissionNotify 向已绑定或已订阅的聊天室与用户发送受控主动通知。
	PermissionNotify = "notify"
	// PermissionServiceCall 调用其他插件公开的服务方法（也可按最小权限写为 service.call:<plugin-id>）。
	PermissionServiceCall = "service.call"
	// PermissionChatRead 看聊天室里的每条消息、附件和成员变化。
	PermissionChatRead = "chat.read"
	// PermissionChatSend 在聊天平台上的聊天室和私聊里发消息，并接住按钮。
	PermissionChatSend = "chat.send"
	// PermissionChatModerate 删别人的消息、禁言、踢出和封禁。
	PermissionChatModerate = "chat.moderate"
)

// 可以声明的钩子。
const (
	// HookBefore 在回答前执行，可以改写用户的话或直接给出回答。聊天室里只在有人找 MofuBot 说话时执行。
	HookBefore = "before"
	// HookContext 为这一轮补充背景信息。
	HookContext = "context"
	// HookAfter 在回答保存后执行，聊天室里是发出之后。
	HookAfter = "after"
	// HookState 按需返回角色状态快照（支持宿主 TTL 缓存），适合无定时器的惰性计算插件。
	HookState = "state"
	// HookDecide 在决定是否参与聊天前返回行为建议，仅需检查本条消息时声明。
	HookDecide = "decide"
	// HookVoice 在语音合成前返回供应商无关的演绎建议（受宿主安全、冷却与配额门控）。
	HookVoice = "voice"
	// HookMessage 在 MofuBot 理会消息之前先看到它，HookMember 收到群成员的变化，都需要 chat.read 权限。
	HookMessage = "message"
	HookMember  = "member"
	// HookPress 接住插件发出的按钮，需要 chat.send 权限。
	HookPress = "press"
)

// 对话场景，写在 Scope.Scene 里。
const (
	SceneOverheard = "overheard"
	SceneMentioned = "mentioned"
	SceneDirect    = "direct"
	SceneWidget    = "widget"
	SceneComment   = "comment"
	SceneProactive = "proactive"
)

// Manifest 是插件目录中的 plugin.json。
type Manifest struct {
	// ID 由小写字母、数字和连字符组成，安装后不能改变。
	ID string `json:"id"`
	// Name 和 Description 用英文，其他语言写在 Locales 里。
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
	// Locales 是名称和说明的其他写法，键是 zh、ja 这样的语言代码。
	Locales  map[string]ManifestText `json:"locales,omitempty"`
	Author   string                  `json:"author,omitempty"`
	Homepage string                  `json:"homepage,omitempty"`
	// Icon 是后台里的图标名称，没有这个图标时用首字母代替。
	Icon string `json:"icon,omitempty"`
	// MinMofuBot 是能运行它的最低 MofuBot 版本，留空表示都可以。
	MinMofuBot string `json:"min_mofubot,omitempty"`
	// Network 是会联系的域名，空列表表示不联网，省略表示没有说明。只用来告诉管理员，不作限制。
	Network []string `json:"network,omitzero"`
	// Protocol 是插件使用的协议版本。
	Protocol int `json:"protocol"`
	// Requires 是离不开的能力，例如 storage/1。缺少任何一项时装不了，并告诉管理员缺什么。
	Requires []string `json:"requires,omitempty"`
	// Permissions 是申请的权限，写了就只能用列出来的。省略时可以用 models、search 和 render。
	Permissions []Permission `json:"permissions,omitzero"`
	// DataVersion 是存储里数据格式的版本，改了格式就加一，需要 storage 权限。
	DataVersion int `json:"data_version,omitempty"`
	// Command 是启动命令，以 ./ 开头的程序相对插件目录查找。
	Command []string `json:"command"`
	// Platforms 按“系统/架构”覆盖 Command，用于同一个安装包支持多种平台。
	Platforms map[string][]string `json:"platforms,omitempty"`
	// Config 是可以在后台填写的配置项。
	Config []ConfigField `json:"config,omitempty"`
	// Pages 是插件给后台增加的页面。
	Pages []PageInfo `json:"pages,omitempty"`
	// UI 是插件的界面，出现在哪里、给谁看都写在里面。没有界面的插件不用写。
	UI []UIInfo `json:"ui,omitempty"`
	// Channels 是插件支持的渠道列表（如 site、telegram、qq、weixin、api 等）。省略或包含 "*" 时表示全渠道通用。
	Channels []string `json:"channels,omitempty"`
	// Previews 是市场里的预览图，最多 8 张。
	Previews []Preview `json:"previews,omitempty"`
}

// Preview 是一张预览图。
type Preview struct {
	// Src 是安装包里 web 文件夹的图片，写成 asset:previews/home.webp。插件目录里写图片的网址。
	Src string `json:"src"`
	// Title 用英文说明是哪一页，其他语言写在 Locales 里。
	Title   string            `json:"title"`
	Locales map[string]string `json:"locales,omitempty"`
	// Phone 表示是手机上的样子，显示得窄一些。
	Phone bool `json:"phone,omitempty"`
}

// Permission 是插件申请的一项权限。
type Permission struct {
	ID string `json:"id"`
	// Reason 用英文说明为什么要，安装前给管理员看。
	Reason  string            `json:"reason,omitempty"`
	Locales map[string]string `json:"locales,omitempty"`
	// Optional 表示管理员可以不给，有没有给看 InitializeParams.Granted。
	Optional bool `json:"optional,omitempty"`
}

// ManifestText 是名称和说明的一种写法，没有写的沿用英文。
type ManifestText struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
}

// ConfigField 是一个配置项。
type ConfigField struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Type 为 text、secret、number、boolean 或 select。secret 加密保存且不会再次显示。
	Type string `json:"type"`
	// Help 收在标题旁的问号里，点开才看到。
	Help string `json:"help,omitempty"`
	// Note 一直显示在配置项下面，用来写不看会出错的提醒。
	Note     string               `json:"note,omitempty"`
	Locales  map[string]FieldText `json:"locales,omitempty"`
	Required bool                 `json:"required,omitempty"`
	Default  any                  `json:"default,omitempty"`
	Options  []string             `json:"options,omitempty"`
}

// FieldText 是配置项文字的一种写法，没有写的沿用英文。
type FieldText struct {
	Label string `json:"label,omitempty"`
	Help  string `json:"help,omitempty"`
	Note  string `json:"note,omitempty"`
}

// PageInfo 是插件给后台增加的一个页面。
type PageInfo struct {
	// ID 由小写字母、数字和连字符组成，会出现在地址里。
	ID    string `json:"id"`
	Title string `json:"title"`
	// Locales 是标题的其他写法。
	Locales map[string]string `json:"locales,omitempty"`
	// Icon 是后台图标的名称，不认识的显示成拼图。
	Icon string `json:"icon,omitempty"`
}

// InitializeParams 是启动后的第一个请求。
type InitializeParams struct {
	Protocol int            `json:"protocol"`
	Host     string         `json:"host"`
	Config   map[string]any `json:"config"`
	// DataDir 供插件保存自己的数据，升级和停用后保留。能用存储时优先用存储，升级失败时会跟着换回去。
	DataDir string `json:"data_dir"`
	// Features 是这个 MofuBot 提供的能力。
	Features []string `json:"features,omitempty"`
	// Granted 是可以使用的权限。
	Granted []string `json:"granted,omitempty"`
	// MigrateFrom 不为空时，存储里还是这个版本的数据，插件要先改成清单里写的版本再返回。
	// 返回错误时数据恢复原样。这期间可以指定 StorageRef.Owner，读写所有人的数据。
	MigrateFrom *int `json:"migrate_from,omitempty"`
}

// Capabilities 是插件提供的能力，作为 initialize 的结果返回。
type Capabilities struct {
	Tools    []ToolInfo    `json:"tools,omitempty"`
	Commands []CommandInfo `json:"commands,omitempty"`
	Hooks    []string      `json:"hooks,omitempty"`
	Models   []ModelInfo   `json:"models,omitempty"`
	Events   []string      `json:"events,omitempty"`
	Services []ServiceInfo `json:"services,omitempty"`
	// Health 表示可以检查依赖的数据来源。
	Health bool `json:"health,omitempty"`
}

// ToolInfo 描述一个交给模型使用的工具。
type ToolInfo struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// Locales 是标题的其他写法。
	Locales map[string]string `json:"locales,omitempty"`
	// Description 只给模型看，不需要翻译。
	Description string `json:"description"`
	// Parameters 是 JSON Schema，留空表示没有参数。
	Parameters json.RawMessage `json:"parameters,omitempty"`
	// ReadOnly 表示没有副作用。
	ReadOnly bool `json:"read_only,omitempty"`
	// OwnData 表示只改动 Scope.Speaker 自己存在插件里的数据，例如备忘。
	// 两者都没有的工具每次执行前都要用户在窗口里同意，聊天室里没有地方询问，因此不提供。
	OwnData bool `json:"own_data,omitempty"`
	// Admin 表示只有网站管理员可以使用。
	Admin bool `json:"admin,omitempty"`
}

// CommandInfo 描述一个以 / 开头的命令。命令由用户在窗口或聊天室里直接输入，不经过模型。
type CommandInfo struct {
	// Name 和 Description 用英文。
	Name        string `json:"name"`
	Description string `json:"description"`
	// Locales 是说明的其他写法，聊天里的命令列表优先用 zh。
	Locales map[string]string `json:"locales,omitempty"`
	// Aliases 是也能使用、但不列出的名称。执行时插件收到的仍是 Name。
	Aliases []string `json:"aliases,omitempty"`
	Admin   bool     `json:"admin,omitempty"`
}

// ModelInfo 描述一种模型来源，启用后出现在后台的来源种类中。
type ModelInfo struct {
	ID             string `json:"id"`
	Label          string `json:"label"`
	Help           string `json:"help,omitempty"`
	DefaultBaseURL string `json:"default_base_url,omitempty"`
}

// Scope 说明当前是谁在哪里对话。用户的登录凭据不会交给插件。
type Scope struct {
	SiteID         string `json:"site_id"`
	ConversationID string `json:"conversation_id"`
	// Channel 说明当前交互发生在哪个渠道：site、telegram、qq、weixin、api 等。
	Channel string `json:"channel,omitempty"`
	// Platform 是平台渠道的类型（如 telegram、qq、weixin），在网站渠道下与 Channel 相同或为空。
	Platform string `json:"platform,omitempty"`
	// Owner 是用户在该网站内的稳定标识，在聊天室里是聊天室。
	Owner string `json:"owner"`
	// Speaker 是说话的人，保存个人数据时用它区分。聊天室里没有具体的人时为空。
	Speaker string `json:"speaker,omitempty"`
	// Room 表示在聊天室里，结果所有人都能看到。
	Room bool `json:"room,omitempty"`
	// RoomID 是聊天室编号，不在聊天室里时为空。
	RoomID string `json:"room_id,omitempty"`
	// Direct 表示私聊。
	Direct bool `json:"direct,omitempty"`
	// Comments 表示评论区。
	Comments bool   `json:"comments,omitempty"`
	UserName string `json:"user_name,omitempty"`
	Admin    bool   `json:"admin,omitempty"`
	// Persona 是人设显示名；PersonaID 是稳定的人设编号，改名后不变。
	Persona   string `json:"persona"`
	PersonaID string `json:"persona_id,omitempty"`
	// Scene 说明当前交互场景，见 SceneOverheard 等常量。
	Scene string `json:"scene,omitempty"`
	Text  string `json:"text"`
	// CleanText 是去掉前导 @提及 后的正文，没有变化时与 Text 相同。
	CleanText string `json:"clean_text,omitempty"`
	// Lang 是语言代码，如 zh、en、ja。
	Lang string `json:"lang,omitempty"`
	// Call 代表这一次调用，读写这个人、聊天室、角色或网站的数据时带上，调用结束后失效，host/call.hold 可以延长。Go 里不用管它。
	Call string `json:"call,omitempty"`
	// Message 是聊天室里引起这次调用的消息，需要 chat.read 权限。
	Message *ChatMessage `json:"message,omitempty"`
}

// ToolParams 是 tool/call 的参数。
type ToolParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
	Scope     Scope           `json:"scope"`
}

// CommandParams 是 command/run 的参数。
type CommandParams struct {
	Name  string `json:"name"`
	Args  string `json:"args"`
	Scope Scope  `json:"scope"`
}

// File 是工具或命令附带的文件，原始大小不超过 10 MB。
type File struct {
	Name string `json:"name"`
	// Data 是 base64 编码的 data URL，例如 "data:text/plain;base64,..."。
	Data string `json:"data"`
}

// Result 是工具或命令的结果。
type Result struct {
	Text string `json:"text"`
	// Image 是附带在回答中的图片（data URL），最长 4 MB，超过时不会发出。
	Image string `json:"image,omitempty"`
	// File 是附带在回答中的文件，原始大小不超过 10 MB。
	File *File `json:"file,omitempty"`
}

// HookParams 是钩子的参数，Reply 只在 hook/after 中有值。
type HookParams struct {
	Scope Scope  `json:"scope"`
	Reply string `json:"reply,omitempty"`
}

// BeforeResult 是 hook/before 的结果，两项都为空时不做改变。
type BeforeResult struct {
	// Text 替换交给模型的用户消息，对话记录仍保存原文。
	Text string `json:"text,omitempty"`
	// Reply 直接作为回答，不再调用模型。
	Reply string `json:"reply,omitempty"`
}

// 模型调用的类型与 MofuBot 内部一致，字段说明见 internal/llm。
type (
	Request    = llm.Request
	Response   = llm.Response
	Message    = llm.Message
	Part       = llm.Part
	Role       = llm.Role
	ToolCall   = llm.ToolCall
	ToolResult = llm.ToolResult
	ToolSpec   = llm.ToolSpec
	Usage      = llm.Usage
	Delta      = llm.Delta
)

// 消息角色。
const (
	RoleUser      = llm.RoleUser
	RoleAssistant = llm.RoleAssistant
	RoleTool      = llm.RoleTool
)

// ProviderConfig 是后台为模型来源填写的接口信息。
type ProviderConfig struct {
	BaseURL string            `json:"base_url,omitempty"`
	APIKey  string            `json:"api_key,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Options map[string]any    `json:"options,omitempty"`
}

// GenerateParams 是 model/generate 的参数。
type GenerateParams struct {
	Kind     string         `json:"kind"`
	Provider ProviderConfig `json:"provider"`
	Request  Request        `json:"request"`
	// Stream 用于标识这次调用的增量通知。
	Stream string `json:"stream"`
}

// DeltaParams 是 model/delta 通知的参数。
type DeltaParams struct {
	Stream string `json:"stream"`
	Delta  Delta  `json:"delta"`
}

// EmbedParams 是 model/embed 的参数。
type EmbedParams struct {
	Kind     string         `json:"kind"`
	Provider ProviderConfig `json:"provider"`
	Model    string         `json:"model"`
	Inputs   []string       `json:"inputs"`
}

// HostGenerateParams 让 MofuBot 用后台配置的模型完成一次调用。
type HostGenerateParams struct {
	SiteID string `json:"site_id,omitempty"`
	System string `json:"system,omitempty"`
	Prompt string `json:"prompt"`
	// Images 是要看的图片，写成 data URL，最多 4 张，每张不超过 1 MB。没有能看图的模型时返回 CodeUnsupported。
	Images []string `json:"images,omitempty"`
}

// HostSearchParams 检索某个网站的公开内容。
type HostSearchParams struct {
	SiteID string `json:"site_id"`
	Query  string `json:"query"`
	Limit  int    `json:"limit,omitempty"`
}

// HostRenderParams 把 HTML 渲染成图片，高度随内容而定。
type HostRenderParams struct {
	HTML string `json:"html"`
	// Width 是页面宽度，默认为 1200，最大为 2000。
	Width int `json:"width,omitempty"`
}

// Hit 是一条检索结果。
type Hit struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	Excerpt string `json:"excerpt"`
}

// PageParams 是 page/open 和 page/act 的参数。
type PageParams struct {
	Page string `json:"page"`
	// Lang 是后台正在用的语言，zh、en 或 ja。页面里的文字由插件按它写好。
	Lang string `json:"lang"`
	// Action 和 Value 来自被点的按钮，打开页面时为空。
	Action string `json:"action,omitempty"`
	Value  string `json:"value,omitempty"`
	// Fields 是按钮所在那一块里填写的内容。
	Fields map[string]any `json:"fields,omitempty"`
}

// Page 是页面的内容。样子由后台决定，在深色、手机上都能看，插件只给文字、数字和按钮。
type Page struct {
	Sections []Section `json:"sections"`
	// Refresh 是多少秒后重新索取内容，0 表示不自动刷新，最短 5 秒。
	Refresh int `json:"refresh,omitempty"`
	// Notice 是按钮执行后的一句提示。
	Notice string `json:"notice,omitempty"`
}

// Section 是页面里的一块，用到哪些就写哪些，按下面的顺序显示。
type Section struct {
	// Wide 让这一块占满剩下的宽度，适合长列表。
	Wide bool `json:"wide,omitempty"`
	// Image 是 data:image/ 开头的图片，最长 4 MB。
	Image    string    `json:"image,omitempty"`
	Title    string    `json:"title,omitempty"`
	Text     string    `json:"text,omitempty"`
	Stats    []Stat    `json:"stats,omitempty"`
	Progress *Progress `json:"progress,omitempty"`
	// Numbered 给列表加上序号。
	Numbered bool   `json:"numbered,omitempty"`
	Items    []Item `json:"items,omitempty"`
	// Fields 是表单，Default 是现在的值。点这一块里的按钮时一起交给插件。
	Fields  []ConfigField `json:"fields,omitempty"`
	Buttons []Button      `json:"buttons,omitempty"`
}

// Stat 是一个数字和它的说明。
type Stat struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Progress 是进度条，Value 在 0 到 1 之间，Start 和 End 写在两端。
type Progress struct {
	Value float64 `json:"value"`
	Start string  `json:"start,omitempty"`
	End   string  `json:"end,omitempty"`
}

// Item 是列表里的一行。
type Item struct {
	Title string `json:"title"`
	Text  string `json:"text,omitempty"`
	Tag   *Tag   `json:"tag,omitempty"`
	// Buttons 只显示图标，Label 用作说明。
	Buttons []Button `json:"buttons,omitempty"`
}

// Tag 是一行后面的状态，Tone 为 mint、lemon、lilac、pink 或 sky。
type Tag struct {
	Text string `json:"text"`
	Tone string `json:"tone,omitempty"`
}

// Button 点下后调用 page/act。
type Button struct {
	Action string `json:"action"`
	Value  string `json:"value,omitempty"`
	Label  string `json:"label"`
	// Primary 是这一块里最主要的按钮。
	Primary bool `json:"primary,omitempty"`
	// Icon 是列表里的图标，默认是叉。
	Icon string `json:"icon,omitempty"`
	// Confirm 不为空时，先用它问一遍再执行。
	Confirm string `json:"confirm,omitempty"`
}
