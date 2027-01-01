// Package protocol 定义网站接入 MofuBot 的协议类型。
//
// 连接方向固定：网站主动请求 MofuBot。MofuBot 不访问网站，只把调用请求放进
// 网站的事件队列，由网站轮询取走、校验权限、执行并回传结果。
// 本包只依赖标准库，SDK 与服务端共用。协议正文见同目录 README.md。
package protocol

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Version 是协议主版本。主版本不同的双方不能通信。
const Version = 1

// 单次请求的数量与大小上限，双方都按此校验。
const (
	MaxDocumentsPerPush = 100
	MaxDocumentBody     = 512 << 10
	MaxManifestEntries  = 100_000
	MaxFunctions        = 2000
	MaxPollWait         = 30 * time.Second
	MaxResultContent    = 256 << 10
	// MaxSongAudio 是网站提供的原曲大小上限，约合 8 分钟的 320 kbps MP3。
	MaxSongAudio = 20 << 20
	// MaxFileSize 是聊天消息中单个文件的原始大小上限。
	MaxFileSize = 10 << 20
	// MaxChatFiles 是单条聊天消息或单轮回复可以附带的文件数量上限。
	MaxChatFiles = 4
	// MaxIdentityTTL 限制用户身份令牌的有效期，过长的令牌会被拒绝。
	MaxIdentityTTL = 15 * time.Minute
)

// Hello 是网站启动时的登记信息，重复提交会覆盖旧值。
type Hello struct {
	ProtocolVersion int    `json:"protocol_version"`
	Name            string `json:"name"`
	URL             string `json:"url"`
	Description     string `json:"description,omitempty"`
	Locale          string `json:"locale,omitempty"`
	// Origins 是允许嵌入聊天窗口的页面来源，例如 https://example.com。
	Origins []string `json:"origins"`
	// IdentityKeys 用于校验网站签发的用户身份。私钥只留在网站。
	IdentityKeys []IdentityKey `json:"identity_keys,omitempty"`
	// Cards 是聊天室里能以卡片显示的内容种类，例如歌曲、帖子。
	Cards []CardKind `json:"cards,omitempty"`
	// Voice 表示网站的聊天室可以播放语音消息。
	Voice bool `json:"voice,omitempty"`
	// Files 表示网站的聊天室支持收发文件。
	Files bool `json:"files,omitempty"`
	// ChatActions 表示聊天室里的人可以让 MofuBot 代办事情，由网站在聊天室里请本人确认。
	ChatActions bool `json:"chat_actions,omitempty"`
	// ChatProcess 表示网站的聊天室能显示回答过程，并按编号更新已经发出的发言，见 ChatOutgoing.Process。
	ChatProcess bool `json:"chat_process,omitempty"`
	// ChatControls 表示对方能在聊天室里让回答停下、答复 ChatProcess.Approval，见 ChatStop 与 ChatDecision。
	// 要和 ChatProcess 一起使用。没有它时，需要同意的操作在聊天室里一律不做。
	ChatControls bool `json:"chat_controls,omitempty"`
	// ChatQueue 表示网站能显示哪些消息在排队等回应，见 ChatOutgoing.Queue 与 ChatNext。要和 ChatProcess 一起使用。
	// 没有它时，同一个人在回答期间补充的话会打断这次回答，和前面的一起重新考虑。
	ChatQueue bool `json:"chat_queue,omitempty"`
	// Songs 表示有人点歌时，网站能提供原曲供 MofuBot 翻唱，见 SongRequest。
	Songs bool `json:"songs,omitempty"`
	// Grants 表示网站能替 MofuBot 向互通的其他网站申请权限，见 GrantsRequest。
	Grants bool `json:"grants,omitempty"`
	// Rooms 表示网站能说明一个用户能不能看某个聊天室，见 RoomRequest。没有它时，聊天室里不能打开插件的应用。
	Rooms bool `json:"rooms,omitempty"`
	// Emojis 是能直接写进聊天文字、由网站显示成图片的表情，例如 [doge]。常用的排在前面。
	// 只登记所有人都能使用的，不要包含用户私有的表情。
	Emojis []string `json:"emojis,omitempty"`
	// Reactions 是聊天室里可用于给消息点表情回应的符号或名称，例如 👍、❤️、[doge]。
	// 为空表示网站不支持机器人对消息点回应。
	Reactions []string `json:"reactions,omitempty"`
	// LinkURL 是绑定其他平台账号的页面，可以是以 / 开头的站内路径。MofuBot 会加上参数 channel，见 LinkChannel。
	LinkURL string `json:"link_url,omitempty"`
	// ChatCommands 是网站自行处理的斜杠命令（不经对话模型，直接以 Call 投递给网站）。
	// 命中后调用名为 SiteCommandPrefix + Name，参数为 {"args":"..."}，并附带 Asker。
	ChatCommands []SiteCommand `json:"chat_commands,omitempty"`
}

// 网站自定义命令、守护任务与表情登记的上限。
const (
	MaxEmojis               = 1000
	MaxReactions            = 64
	MaxEmojiBytes           = 100
	MaxSiteCommands         = 32
	SiteCommandPrefix       = "cmd_"
	TaskExecuteFunction     = "task_execute"
	ChatEventMemberMuted    = "member.muted"
	ChatEventMemberKicked   = "member.kicked"
	ChatTaskTriggerOnMuted  = "on_muted"
	ChatTaskTriggerOnKicked = "on_kicked"
	ChatTaskActionUnmute    = "unmute"
	ChatTaskActionInvite    = "invite"
	MaxChatTasksPerUser     = 50
)

// ChatEvent 是网站上报的聊天室成员治理事件，用于触发匹配的自动守护任务。
type ChatEvent struct {
	EventID      string    `json:"event_id"`
	Type         string    `json:"type"`
	RoomID       string    `json:"room_id"`
	RoomName     string    `json:"room_name,omitempty"`
	TargetUserID string    `json:"target_user_id"`
	TargetName   string    `json:"target_name,omitempty"`
	ActorUserID  string    `json:"actor_user_id,omitempty"`
	Muted        bool      `json:"muted,omitempty"`
	Reason       string    `json:"reason,omitempty"`
	OccurredAt   time.Time `json:"occurred_at,omitempty"`
}

// ChatTask 是用户在聊天室里预设的一条自动守护任务。
type ChatTask struct {
	ID            string    `json:"id"`
	CreatorUserID string    `json:"creator_user_id"`
	DMRoomID      string    `json:"dm_room_id"`
	RoomID        string    `json:"room_id"`
	RoomName      string    `json:"room_name,omitempty"`
	Peer          string    `json:"peer,omitempty"`
	TargetUserID  string    `json:"target_user_id"`
	TargetName    string    `json:"target_name,omitempty"`
	Triggers      []string  `json:"triggers"`
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ChatTaskCreate 是创建或更新自动守护任务的请求。
type ChatTaskCreate struct {
	CreatorUserID string   `json:"creator_user_id"`
	DMRoomID      string   `json:"dm_room_id"`
	RoomID        string   `json:"room_id"`
	RoomName      string   `json:"room_name,omitempty"`
	Peer          string   `json:"peer,omitempty"`
	TargetUserID  string   `json:"target_user_id"`
	TargetName    string   `json:"target_name,omitempty"`
	Triggers      []string `json:"triggers"`
}

// ChatTaskList 返回某个用户创建的自动守护任务列表。
type ChatTaskList struct {
	Tasks []ChatTask `json:"tasks"`
}

// ChatTaskUser 用于切换或删除任务时携带操作人编号。
type ChatTaskUser struct {
	UserID string `json:"user_id"`
}

// TaskExecuteArgs 是自动守护任务触发时派发给网站 task_execute 调用的参数。
type TaskExecuteArgs struct {
	TaskID         string `json:"task_id"`
	RoomID         string `json:"room_id"`
	RoomName       string `json:"room_name,omitempty"`
	Action         string `json:"action"`
	TargetUserID   string `json:"target_user_id"`
	TargetName     string `json:"target_name,omitempty"`
	CreatorUserID  string `json:"creator_user_id"`
	TriggerEventID string `json:"trigger_event_id"`
}

// SiteCommand 是网站声明并自行处理的一条斜杠命令，不经对话模型直接派发给网站。
type SiteCommand struct {
	// Name 命令名，不含前导斜杠，1-32 字节且不含空白。
	Name string `json:"name"`
	// Aliases 同样能触发该命令的其他写法，例如中文名。
	Aliases     []string          `json:"aliases,omitempty"`
	Description string            `json:"description"`
	Locales     map[string]string `json:"locales,omitempty"`
	// DirectOnly 为真时只在私聊中列出和响应。
	DirectOnly bool `json:"direct_only,omitempty"`
	// Admin 为真时只向网站管理员展示和响应。
	Admin bool `json:"admin,omitempty"`
	// RequiresMention 在群聊中是否需要同时 @ MofuBot；私聊中不需要。
	RequiresMention bool `json:"requires_mention,omitempty"`
}

// CardKind 是一类可以用卡片分享的内容。
type CardKind struct {
	// Type 由网站自行定义，例如 song。
	Type  string `json:"type"`
	Title string `json:"title"`
	// Description 告诉模型编号从哪里来，例如“id 是搜索歌曲返回的 id”。
	Description string `json:"description"`
}

// HelloResponse 告诉网站当前登记状态，供其判断是否需要重新推送。
type HelloResponse struct {
	SiteID          string `json:"site_id"`
	ProtocolVersion int    `json:"protocol_version"`
	Documents       int    `json:"documents"`
	Functions       int    `json:"functions"`
}

// 登记版本更新的上限。
const (
	MaxReleases       = 50
	MaxReleaseChanges = 200
)

// Release 是网站已经上线的一个版本。它会原样发到群里，只写所有人都能看的内容。
type Release struct {
	// Version 例如 2.34.27。
	Version string `json:"version"`
	// PublishedAt 用来判断哪些版本还没有告诉过大家。
	PublishedAt time.Time `json:"published_at"`
	// URL 是完整说明所在的页面，可以是以 / 开头的站内路径。
	URL      string           `json:"url,omitempty"`
	Sections []ReleaseSection `json:"sections"`
}

// ReleaseSection 是一类变化，例如“新增”。
type ReleaseSection struct {
	Title string `json:"title"`
	// Changes 每条一句纯文字。
	Changes []string `json:"changes"`
}

// Validate 检查版本更新是否完整。
func (r Release) Validate() error {
	if r.Version == "" || len(r.Version) > 50 || r.PublishedAt.IsZero() || len(r.URL) > 2000 {
		return errors.New("版本更新需要 version（最多 50 字节）和 published_at，url 最多 2000 字节")
	}
	n := 0
	for _, s := range r.Sections {
		n += len(s.Changes)
		if utf8.RuneCountInString(s.Title) > 50 {
			return errors.New("版本更新的分类名称最多 50 字")
		}
		for _, c := range s.Changes {
			if strings.TrimSpace(c) == "" || utf8.RuneCountInString(c) > 500 {
				return errors.New("版本更新的每条变化需要 1-500 字")
			}
		}
	}
	if n == 0 || n > MaxReleaseChanges {
		return fmt.Errorf("每个版本需要 1-%d 条变化", MaxReleaseChanges)
	}
	return nil
}

// SetReleases 提交网站的版本更新，整体替换旧的，顺序不限。
type SetReleases struct {
	Releases []Release `json:"releases"`
}

// Document 是网站允许 MofuBot 知道的一份公开内容。
//
// 推送即视为对所有人公开。只对部分用户可见的内容不能推送，应登记为查询功能，
// 由网站在调用时按用户身份返回。
type Document struct {
	// ID 在站内稳定且唯一，例如 "article:42"。
	ID string `json:"id"`
	// Type 由网站自行定义，例如 article、product。
	Type      string `json:"type"`
	TypeLabel string `json:"type_label,omitempty"`
	Title     string `json:"title"`
	Summary   string `json:"summary,omitempty"`
	// Body 为纯文本或 Markdown。
	Body string `json:"body"`
	// URL 为完整地址，或以 / 开头的站内路径。
	URL       string            `json:"url"`
	Author    string            `json:"author,omitempty"`
	Tags      []string          `json:"tags,omitempty"`
	Metadata  map[string]string `json:"metadata,omitempty"`
	UpdatedAt time.Time         `json:"updated_at"`
	// Revision 在内容变化时必须变化，清单核对据此判断是否过期。
	Revision string `json:"revision"`
}

// Validate 检查文档是否满足协议约束。
func (d Document) Validate() error {
	switch {
	case d.ID == "" || len(d.ID) > 200:
		return errors.New("document id 必须为 1-200 字节")
	case d.Type == "":
		return fmt.Errorf("document %q 缺少 type", d.ID)
	case strings.TrimSpace(d.Title) == "" && strings.TrimSpace(d.Body) == "":
		return fmt.Errorf("document %q 的 title 与 body 不能同时为空", d.ID)
	case d.Revision == "":
		return fmt.Errorf("document %q 缺少 revision", d.ID)
	case len(d.Body) > MaxDocumentBody:
		return fmt.Errorf("document %q 的 body 超过 %d 字节", d.ID, MaxDocumentBody)
	case !utf8.ValidString(d.Title) || !utf8.ValidString(d.Body):
		return fmt.Errorf("document %q 不是合法 UTF-8", d.ID)
	}
	return nil
}

// PushDocuments 新增或覆盖一批内容。
type PushDocuments struct {
	Documents []Document `json:"documents"`
}

// DeleteDocuments 移除一批内容，不存在的 ID 会被忽略。
type DeleteDocuments struct {
	IDs []string `json:"ids"`
}

// RevokeIdentities 让已签发的身份令牌立即失效，用于用户退出登录、修改密码或被停用。
type RevokeIdentities struct {
	// TokenIDs 是令牌中的 jti，每次最多 MaxRevocations 个。
	TokenIDs []string `json:"token_ids"`
}

// MaxRevocations 是一次可以撤销的令牌数量。
const MaxRevocations = 1000

// Manifest 是网站当前全部公开内容的清单。
// 不在清单里的内容会被删除，因此空清单必须显式设置 AllowEmpty。
type Manifest struct {
	Entries    []ManifestEntry `json:"entries"`
	AllowEmpty bool            `json:"allow_empty,omitempty"`
}

// ManifestEntry 标识一份内容及其版本。
type ManifestEntry struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
}

// ManifestResponse 列出网站需要重新推送的内容。
type ManifestResponse struct {
	Missing []string `json:"missing"`
	Removed int      `json:"removed"`
}

// Risk 决定一次调用需要多少人工参与。
type Risk string

const (
	// RiskRead 只读取数据，直接执行。
	RiskRead Risk = "read"
	// RiskWrite 会修改数据但影响有限且可撤销，执行后告知用户。
	RiskWrite Risk = "write"
	// RiskConfirm 必须由网站取得用户本人确认后才能执行。
	RiskConfirm Risk = "confirm"
)

// Target 决定功能在哪里执行。
type Target string

const (
	// TargetServer 由网站服务端通过事件队列执行，是默认值。
	TargetServer Target = "server"
	// TargetPage 由嵌入聊天窗口的页面执行，例如跳转、播放音乐。
	TargetPage Target = "page"
)

// Function 是网站愿意开放的一项功能。未登记的功能无法被调用。
type Function struct {
	// Name 稳定且唯一，只含小写字母、数字和下划线。
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Group       string `json:"group,omitempty"`
	// Parameters 是描述参数对象的 JSON Schema，留空表示没有参数。
	Parameters json.RawMessage `json:"parameters,omitempty"`
	Risk       Risk            `json:"risk"`
	Target     Target          `json:"target,omitempty"`
	// Public 为真时未登录访客也能使用，仅允许用于 RiskRead 或页面功能。
	Public bool `json:"public,omitempty"`
	// Admin 为真时只提供给身份标记为管理员的用户。它只影响可见范围，不代替权限校验。
	Admin bool `json:"admin,omitempty"`
	// Own 为真时以 MofuBot 自己的账号执行，不代表任何用户，例如发布自己的动态。只能用于 RiskWrite。
	// 它只在 MofuBot 写日记、发动态，或者管理员要求时使用，调用不附带身份。
	Own bool `json:"own,omitempty"`
	// Permission 仅用于展示，真正的权限校验由网站在执行时完成。
	Permission string   `json:"permission,omitempty"`
	Keywords   []string `json:"keywords,omitempty"`
}

var functionName = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)

// Validate 检查功能描述是否满足协议约束。
func (f Function) Validate() error {
	if !functionName.MatchString(f.Name) {
		return fmt.Errorf("function name %q 只能包含小写字母、数字和下划线，长度 2-64", f.Name)
	}
	if strings.TrimSpace(f.Description) == "" {
		return fmt.Errorf("function %q 缺少 description", f.Name)
	}
	switch f.Risk {
	case RiskRead, RiskWrite, RiskConfirm:
	default:
		return fmt.Errorf("function %q 的 risk %q 无效", f.Name, f.Risk)
	}
	switch f.Target {
	case "", TargetServer, TargetPage:
	default:
		return fmt.Errorf("function %q 的 target %q 无效", f.Name, f.Target)
	}
	if f.Public && f.Risk != RiskRead && f.Target != TargetPage {
		return fmt.Errorf("function %q 会修改数据，不能对访客开放", f.Name)
	}
	if f.Public && f.Admin {
		return fmt.Errorf("function %q 不能同时标记为 public 与 admin", f.Name)
	}
	if f.Own && (f.Risk != RiskWrite || f.Target == TargetPage || f.Public || f.Admin) {
		return fmt.Errorf("function %q 以 MofuBot 的账号执行，risk 必须为 write，且不能标记为 public、admin 或由页面执行", f.Name)
	}
	if len(f.Parameters) > 0 {
		var schema struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(f.Parameters, &schema); err != nil || schema.Type != "object" {
			return fmt.Errorf("function %q 的 parameters 必须是 type 为 object 的 JSON Schema", f.Name)
		}
	}
	return nil
}

// RegisterFunctions 用给定清单整体替换已登记的功能。
type RegisterFunctions struct {
	Functions []Function `json:"functions"`
}

// EventType 标识事件队列中的事件种类。网站应忽略不认识的种类。
type EventType string

const (
	// EventCall 请求网站执行一项功能。
	EventCall EventType = "call"
	// EventChat 请求网站在聊天中发出一条消息。
	EventChat EventType = "chat"
	// EventProfile 请求网站更换 MofuBot 聊天账号的名字和头像。
	EventProfile EventType = "profile"
	// EventSong 请求网站提供一首歌的原曲，只发给 Hello.Songs 为真的网站。
	EventSong EventType = "song"
	// EventGrants 查询或申请 MofuBot 在其他网站的权限，只发给 Hello.Grants 为真的网站。
	EventGrants EventType = "grants"
	// EventRoom 问一个用户能不能看某个聊天室，只发给 Hello.Rooms 为真的网站。
	EventRoom EventType = "room"
)

// PollRequest 领取事件。没有事件时最多等待 WaitSeconds 秒。
type PollRequest struct {
	WaitSeconds int `json:"wait_seconds"`
	Max         int `json:"max,omitempty"`
}

// PollResponse 携带领取到的事件。每个事件只投递一次，不会重发，避免重复写入。
type PollResponse struct {
	Events []Event `json:"events"`
}

// Event 是投递给网站的一项工作。
type Event struct {
	Type EventType     `json:"type"`
	Call *Call         `json:"call,omitempty"`
	Chat *ChatOutgoing `json:"chat,omitempty"`
	// Profile 是 MofuBot 现在的样子。
	Profile *Profile     `json:"profile,omitempty"`
	Song    *SongRequest `json:"song,omitempty"`
	// Grants 是管理员在后台查询或申请权限。
	Grants *GrantsRequest `json:"grants,omitempty"`
	// Room 是有人要打开聊天室里的应用。
	Room *RoomRequest `json:"room,omitempty"`
}

// RoomRequest 问网站一个用户现在能不能看某个聊天室。
type RoomRequest struct {
	ID     string `json:"id"`
	RoomID string `json:"room_id"`
	// UserID 是网站签发的身份里的 sub，MofuBot 已经校验过签名。
	UserID    string    `json:"user_id"`
	ExpiresAt time.Time `json:"expires_at"`
}

// RoomResult 是网站对 RoomRequest 的答复。聊天室不存在、已经退出或被移出时 Access 为假，不用说明是哪一种。
type RoomResult struct {
	Access bool `json:"access"`
	// Manage 表示能管理这个聊天室，例如群主和管理员。
	Manage bool   `json:"manage,omitempty"`
	Name   string `json:"name,omitempty"`
	Error  *Error `json:"error,omitempty"`
}

// Validate 检查答复是否合法。
func (r RoomResult) Validate() error {
	if r.Manage && !r.Access {
		return errors.New("不能看的聊天室也不能管理")
	}
	if utf8.RuneCountInString(r.Name) > 200 {
		return errors.New("聊天室的名称太长")
	}
	return nil
}

// GrantsAction 是对其他网站的权限要做的事。
type GrantsAction string

const (
	// GrantsList 列出互通的网站和 MofuBot 在那里的权限。
	GrantsList GrantsAction = "list"
	// GrantsAsk 向一个网站的站长申请，GrantsWithdraw 撤回还没有答复的申请。
	GrantsAsk      GrantsAction = "request"
	GrantsWithdraw GrantsAction = "withdraw"
	// 群里的查询和撤回用独立的动作，旧网站不能把它们当作全站操作。
	GrantsRoom         GrantsAction = "room"
	GrantsWithdrawRoom GrantsAction = "withdraw_room"
	// 交还、暂停和恢复只作用于选中的功能，可针对全站或一个群。
	GrantsRelease GrantsAction = "release"
	GrantsPause   GrantsAction = "pause"
	GrantsResume  GrantsAction = "resume"
)

// 权限申请的上限。
const (
	MaxGrantSites     = 200
	MaxGrantRooms     = 200
	MaxGrantFunctions = 100
	MaxGrantReason    = 200
)

// GrantsRequest 请网站查询或申请 MofuBot 在其他网站的权限，由管理员在后台发起。
type GrantsRequest struct {
	ID     string       `json:"id"`
	Action GrantsAction `json:"action"`
	// Site 是对方网站的编号，来自 GrantSite.ID，GrantsList 时为空。
	Site string `json:"site,omitempty"`
	// RoomID 是接入网站的聊天室编号。查询和撤回群申请必须传；交还、暂停和恢复不传就是全站。
	RoomID string `json:"room_id,omitempty"`
	// Functions 是要操作的功能；申请时 All 为真表示申请现在的全部功能，不含以后新增的。
	Functions []string `json:"functions,omitempty"`
	All       bool     `json:"all,omitempty"`
	// Reason 会给对方站长看，最多 MaxGrantReason 个字。
	Reason    string    `json:"reason,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Validate 检查操作是否合法。
func (r GrantsRequest) Validate() error {
	switch r.Action {
	case GrantsRelease, GrantsPause, GrantsResume:
		if r.Site == "" {
			return errors.New("需要 site，以及正确的 action")
		}
		if r.All || r.Reason != "" {
			return errors.New("交还、暂停或恢复时只能指定功能，不能指定 all 或 reason")
		}
		if len(r.Functions) == 0 || len(r.Functions) > MaxGrantFunctions {
			return fmt.Errorf("请选择要操作的功能，一次最多 %d 项", MaxGrantFunctions)
		}
		for _, name := range r.Functions {
			if strings.TrimSpace(name) == "" {
				return errors.New("功能名称不能为空")
			}
		}
		return nil
	}
	room := r.Action == GrantsRoom || r.Action == GrantsWithdrawRoom
	if room != (r.RoomID != "") {
		return errors.New("只有查询或撤回聊天室申请时才需要 room_id")
	}
	if r.Action != GrantsAsk && (r.All || len(r.Functions) > 0 || r.Reason != "") {
		return errors.New("只有申请时才能指定功能或理由")
	}
	if r.Action == GrantsList && r.Site == "" {
		return nil
	}
	if r.Site == "" || (!room && r.Action != GrantsAsk && r.Action != GrantsWithdraw) {
		return errors.New("需要 site，以及正确的 action")
	}
	if r.Action == GrantsAsk && (r.All == (len(r.Functions) > 0) || len(r.Functions) > MaxGrantFunctions) {
		return fmt.Errorf("functions 与 all 选一个，一次最多申请 %d 项", MaxGrantFunctions)
	}
	if utf8.RuneCountInString(r.Reason) > MaxGrantReason {
		return fmt.Errorf("理由最多 %d 个字", MaxGrantReason)
	}
	return nil
}

// GrantsResult 是网站对 GrantsRequest 的答复。非查询操作的 Sites 可以为空，办不成时返回 Error。
type GrantsResult struct {
	Sites []GrantSite `json:"sites,omitempty"`
	Error *Error      `json:"error,omitempty"`
}

// Validate 检查答复是否合法。
func (r GrantsResult) Validate() error {
	if len(r.Sites) > MaxGrantSites {
		return fmt.Errorf("最多列出 %d 个网站", MaxGrantSites)
	}
	for _, s := range r.Sites {
		if s.ID == "" || s.Name == "" {
			return errors.New("每个网站都需要 id 和 name")
		}
		if len(s.Functions) > MaxGrantFunctions {
			return fmt.Errorf("网站 %s 的功能超过 %d 项", s.ID, MaxGrantFunctions)
		}
		if len(s.Rooms) > MaxGrantRooms {
			return fmt.Errorf("网站 %s 的聊天室超过 %d 个", s.ID, MaxGrantRooms)
		}
		seen := make(map[string]bool, len(s.Rooms))
		for _, room := range s.Rooms {
			if room.ID == "" || room.Name == "" || seen[room.ID] {
				return errors.New("每个聊天室都需要唯一的 id 和名称")
			}
			seen[room.ID] = true
		}
		for _, f := range s.Functions {
			if (f.Permanent || f.ExpiresAt != nil) && (!f.Granted || f.Permanent && f.ExpiresAt != nil) {
				return errors.New("只有已授权的功能可以注明长期或到期时间，二者选一")
			}
		}
	}
	return nil
}

// GrantRoom 是机器人已加入、归对方网站管理的聊天室。ID 使用接入网站的本地编号。
type GrantRoom struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// PendingUntil 是本群申请的答复期限，没有待答复的申请时为空。不确定时留空，不要为此逐群询问对方网站。
	PendingUntil *time.Time `json:"pending_until,omitempty"`
}

// GrantSite 是一个互通的网站，以及 MofuBot 在那里的权限。
type GrantSite struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Functions []GrantFunction `json:"functions"`
	Rooms     []GrantRoom     `json:"rooms,omitempty"`
	// RoomID 不为空时 Functions 是该聊天室的有效权限，Request 是该群最近一次申请。
	RoomID string `json:"room_id,omitempty"`
	// Request 是最近一次申请，没有申请过时为空。
	Request *GrantTicket `json:"request,omitempty"`
	// Problem 说明为什么查不到，例如对方没有开放权限。
	Problem    string `json:"problem,omitempty"`
	CanRelease bool   `json:"can_release,omitempty"`
	CanPause   bool   `json:"can_pause,omitempty"`
}

// GrantFunction 是对方网站开放的一项功能。
type GrantFunction struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Category    string `json:"category,omitempty"`
	// Ask 是默认发起资格：room_admin、local_admin 或 local_user。
	Ask      string `json:"ask,omitempty"`
	Revision string `json:"revision,omitempty"`
	// Approval 和 Delegation 说明能否允许单次审批或额外委托，不表示已获委托。
	Approval   bool `json:"approval,omitempty"`
	Delegation bool `json:"delegation,omitempty"`
	Delegated  bool `json:"delegated,omitempty"`
	// Confirm 表示每次执行前都要请人确认。
	Confirm bool `json:"confirm,omitempty"`
	Granted bool `json:"granted,omitempty"`
	// GrantScope 是有效授权的来源（room 或 site）；另有单群授权时 RoomGranted 为真。
	GrantScope  string `json:"grant_scope,omitempty"`
	RoomGranted bool   `json:"room_granted,omitempty"`
	// Paused 是当前范围的暂停；SitePaused 表示此群受全站暂停限制。
	Paused     bool `json:"paused,omitempty"`
	SitePaused bool `json:"site_paused,omitempty"`
	// 两者都没有表示网站未说明授权期限，不能推断为长期。
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	Permanent bool       `json:"permanent,omitempty"`
	SiteOnly  bool       `json:"site_only,omitempty"`
}

// GrantStatus 是一次申请的状态。
type GrantStatus string

const (
	GrantPending   GrantStatus = "pending"
	GrantApproved  GrantStatus = "approved"
	GrantRejected  GrantStatus = "rejected"
	GrantWithdrawn GrantStatus = "withdrawn"
	GrantExpired   GrantStatus = "expired"
)

// GrantTicket 是一次申请。
type GrantTicket struct {
	Status    GrantStatus `json:"status"`
	Functions []string    `json:"functions"`
	Reason    string      `json:"reason,omitempty"`
	CreatedAt time.Time   `json:"created_at"`
	ExpiresAt time.Time   `json:"expires_at"`
	// RequestedBy 是发起申请的人显示的名字，不知道时省略。
	RequestedBy string `json:"requested_by,omitempty"`
	// ContinueUntil 是申请背后那件事的截止时间：此前获准会接着办，之后只对以后有效。不会接着办时省略。
	ContinueUntil *time.Time `json:"continue_until,omitempty"`
	// RetryAt 是被拒绝后可以再次申请的时间，不知道时省略。
	RetryAt *time.Time `json:"retry_at,omitempty"`
}

// SongRequest 是有人在聊天室里点的一首歌，MofuBot 想要它的原曲来翻唱。
type SongRequest struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Artist 和 Version 在对方说了的时候才有，例如“抖音版”。
	Artist    string    `json:"artist,omitempty"`
	Version   string    `json:"version,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

// SongResult 是网站找到的原曲。只提供有权使用的歌，没有时返回 Error。
type SongResult struct {
	Title   string `json:"title,omitempty"`
	Version string `json:"version,omitempty"`
	// Audio 是完整的歌，使用 data URL，支持 mp3、wav、flac 和 ogg，最大 MaxSongAudio。
	Audio string `json:"audio,omitempty"`
	Error *Error `json:"error,omitempty"`
}

// Sound 返回原曲的内容，网站没有这首歌时返回它给出的错误。
func (r SongResult) Sound() ([]byte, error) {
	if r.Error != nil {
		return nil, r.Error
	}
	head, encoded, ok := strings.Cut(r.Audio, ";base64,")
	if !ok || !strings.HasPrefix(head, "data:") || strings.TrimSpace(r.Title) == "" {
		return nil, errors.New("需要 title，以及 data URL 形式的 audio；没有这首歌时返回 error")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("audio 不是有效的 base64: %w", err)
	}
	if len(data) == 0 || len(data) > MaxSongAudio {
		return nil, fmt.Errorf("audio 不能是空的，也不能超过 %d 字节", MaxSongAudio)
	}
	return data, nil
}

// Profile 是 MofuBot 现在使用的人设的名字和头像。
type Profile struct {
	Name string `json:"name"`
	// Avatar 是 data URL 或 https 地址，人设没有头像时为空，网站可以保留原来的。
	Avatar string `json:"avatar,omitempty"`
}

// Call 是一次功能调用请求。
type Call struct {
	ID        string          `json:"id"`
	Function  string          `json:"function"`
	Arguments json.RawMessage `json:"arguments"`
	// Identity 是网站此前签发的用户身份令牌，访客调用时为空。
	// 网站必须自行校验，不能相信 MofuBot 对用户的描述。
	Identity string `json:"identity,omitempty"`
	// Own 为真表示以 MofuBot 自己的账号执行，此时没有 Identity。
	Own bool `json:"own,omitempty"`
	// Asker 不为空表示有人在聊天室里提出这件事，此时没有 Identity。
	// 网站必须自行查出这条消息是谁发的，请本人确认后才能执行，不论功能的风险等级。
	Asker *ChatAsker `json:"asker,omitempty"`
	// Images 是 MofuBot 为这次发布画的图，使用 data URL，仅在 Own 为真时出现。
	Images    []string  `json:"images,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

// ChatAsker 指向聊天室里提出要求的那条消息。
type ChatAsker struct {
	RoomID    string `json:"room_id"`
	MessageID string `json:"message_id"`
}

// ResultStatus 是一次调用的结果状态。
type ResultStatus string

const (
	ResultOK    ResultStatus = "ok"
	ResultError ResultStatus = "error"
	// ResultConfirmation 表示操作尚未执行，正在等待用户确认。
	// 用户作出决定后还需回传最终结果。由 Asker 提出的调用也一样，Content 会在聊天室里说出来，只能放所有人都能看的内容。
	ResultConfirmation ResultStatus = "confirmation_required"
	// ResultRejected 表示用户拒绝了操作或确认已过期。
	ResultRejected ResultStatus = "rejected"
)

// CallResult 是网站回传的调用结果。
type CallResult struct {
	Status ResultStatus `json:"status"`
	// Content 是给模型阅读的结果，任意 JSON 值。
	Content      json.RawMessage `json:"content,omitempty"`
	Error        *Error          `json:"error,omitempty"`
	Confirmation *Confirmation   `json:"confirmation,omitempty"`
}

// Validate 检查结果是否自洽。
func (r CallResult) Validate() error {
	switch r.Status {
	case ResultOK, ResultRejected:
	case ResultError:
		if r.Error == nil || r.Error.Message == "" {
			return errors.New("error 状态必须附带 error.message")
		}
	case ResultConfirmation:
		if r.Confirmation == nil || r.Confirmation.ID == "" || r.Confirmation.Title == "" {
			return errors.New("confirmation_required 状态必须附带 confirmation.id 与 title")
		}
	default:
		return fmt.Errorf("未知结果状态 %q", r.Status)
	}
	if len(r.Content) > MaxResultContent {
		return fmt.Errorf("content 超过 %d 字节", MaxResultContent)
	}
	return nil
}

// Confirmation 描述等待用户确认的操作。
//
// 用户的同意由页面直接提交给网站，不经过 MofuBot，因此 MofuBot 无法代替用户确认。
type Confirmation struct {
	ID        string               `json:"id"`
	Title     string               `json:"title"`
	Summary   string               `json:"summary,omitempty"`
	Details   []ConfirmationDetail `json:"details,omitempty"`
	Danger    bool                 `json:"danger,omitempty"`
	ExpiresAt time.Time            `json:"expires_at"`
	// Approver 说明由谁决定，例如“对方站长”，最多 50 字。只用于聊天室，省略表示提出要求的人本人。
	Approver string `json:"approver,omitempty"`
}

// ConfirmationDetail 是确认卡片上的一行说明。
type ConfirmationDetail struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// ChatIncoming 是网站转交的一条站内聊天消息。再次提交相同的消息 ID 会覆盖原来的内容。
type ChatIncoming struct {
	Room    ChatRoom    `json:"room"`
	Message ChatMessage `json:"message"`
	// Peer 是聊天室所属的对端站点编号，来自 GrantSite.ID。本地聊天室不传。
	Peer string `json:"peer,omitempty"`
	// Functions 是只在回应这条消息时能用的功能，最多 MaxChatFunctions 项，评论区不支持。
	// 调用时附带 Asker，由网站核对他有没有资格，并决定直接执行还是先请人确认。
	Functions []Function `json:"functions,omitempty"`
	// FunctionNotes 是关于本条消息缺少哪些聊天室功能及原因的公开说明，不是指令或授权。
	FunctionNotes string `json:"function_notes,omitempty"`
}

// MaxChatFunctions 是一条消息可以附带的功能数量。
const MaxChatFunctions = 24

// FormatChatMessage 用在 ChatIncoming.Functions 的字符串参数的 format 上，表示参数是一条聊天消息。
// 模型只看得到序号，MofuBot 换成消息 ID 后再交给网站。
const FormatChatMessage = "chat-message"

// ValidateChat 检查功能能否随聊天消息提供。
func (f Function) ValidateChat() error {
	if err := f.Validate(); err != nil {
		return err
	}
	if f.Risk == RiskRead || f.Target == TargetPage || f.Public || f.Admin || f.Own {
		return fmt.Errorf("function %q 随聊天消息提供时 risk 只能是 write 或 confirm，且不能设置 target、public、admin 和 own", f.Name)
	}
	return nil
}

// ChatPolicy 是网站续办聊天室功能前需要复核的当前设置，不代表网站授予了权限。
type ChatPolicy struct {
	Enabled    bool `json:"enabled"`
	AdminsOnly bool `json:"admins_only"`
	// PeerAdminsOnly 按聊天室所属站点编号覆盖 AdminsOnly；未列出的站点沿用默认值。
	PeerAdminsOnly map[string]bool `json:"peer_admins_only"`
}

// ChatCommandsRequest 询问一个聊天室里能用哪些命令。
type ChatCommandsRequest struct {
	Room ChatRoom `json:"room"`
	// Admin 表示询问的人是网站管理员，为真时也列出只给管理员的命令。
	Admin bool `json:"admin,omitempty"`
}

// ChatCommands 是聊天室里现在能用的命令。
type ChatCommands struct {
	Commands []ChatCommand `json:"commands"`
}

// ChatCommand 是一个以 / 开头的命令。
type ChatCommand struct {
	// Name 不含开头的斜杠。
	Name string `json:"name"`
	// Aliases 是同样能用的其他写法，例如中文名。
	Aliases     []string `json:"aliases,omitempty"`
	Description string   `json:"description"`
	// Locales 是说明的其他写法，键是 en、ja 这样的语言代码，没有写的用 Description。
	Locales map[string]string `json:"locales,omitempty"`
	// Source 是提供它的插件的名称，MofuBot 自己的命令为空。
	Source string `json:"source,omitempty"`
	// Admin 表示只有网站管理员能用。
	Admin bool `json:"admin,omitempty"`
	// RequiresMention 表示要同时 @ MofuBot 才执行。
	RequiresMention bool `json:"requires_mention,omitempty"`
}

// ChatRoom 描述消息所在的会话。
type ChatRoom struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Direct 为真表示只有对方与 MofuBot 的私聊。
	Direct bool `json:"direct,omitempty"`
	// Comments 为真表示一篇内容下的评论区，正文作为第一条消息转交。
	Comments bool `json:"comments,omitempty"`
}

// ChatFile 是聊天消息中附带的一个文件。
type ChatFile struct {
	// Name 是文件名（包含扩展名），例如 "report.pdf"。
	Name string `json:"name"`
	// Data 是文件内容的 data URL，例如 "data:application/pdf;base64,..."，原始大小不超过 MaxFileSize。
	Data string `json:"data"`
}

// NewChatFile 把字节编码成协议用的 ChatFile。
func NewChatFile(name, mimeType string, data []byte) ChatFile {
	mimeType = strings.TrimSpace(mimeType)
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return ChatFile{
		Name: CleanFileName(name),
		Data: "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data),
	}
}

// Decode 解析文件，返回清理后的文件名、MIME 类型和原始字节。
func (f ChatFile) Decode() (name, mimeType string, data []byte, err error) {
	head, encoded, ok := strings.Cut(f.Data, ";base64,")
	if !ok || !strings.HasPrefix(head, "data:") {
		return "", "", nil, errors.New("文件必须使用 base64 编码的 data URL")
	}
	mimeType, _, _ = strings.Cut(strings.TrimPrefix(head, "data:"), ";")
	mimeType = strings.ToLower(strings.TrimSpace(mimeType))
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	if base64.StdEncoding.DecodedLen(len(encoded)) > MaxFileSize+3 {
		return "", "", nil, fmt.Errorf("文件不能超过 %d 字节", MaxFileSize)
	}
	data, err = base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", "", nil, fmt.Errorf("文件内容不是有效的 base64: %w", err)
	}
	if len(data) == 0 || len(data) > MaxFileSize {
		return "", "", nil, fmt.Errorf("文件不能是空的，也不能超过 %d 字节", MaxFileSize)
	}
	return CleanFileName(f.Name), mimeType, data, nil
}

const maxFileNameRunes = 120

// CleanFileName 去掉文件名里的路径、控制字符和双向控制符，过长时保留扩展名截断。
func CleanFileName(name string) string {
	name = strings.ToValidUTF8(name, "")
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.Map(func(r rune) rune {
		switch {
		case strings.ContainsRune(`<>:"|?*`, r):
			return '_'
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r) && r != '\u200d', r == '\u2028', r == '\u2029':
			return -1
		default:
			return r
		}
	}, name)
	name = strings.Trim(name, " .")
	ext := path.Ext(name)
	if stem := []rune(strings.TrimSuffix(name, ext)); len(stem)+len([]rune(ext)) > maxFileNameRunes {
		if len([]rune(ext)) > 16 {
			ext = ""
		}
		name = string(stem[:min(len(stem), maxFileNameRunes-len([]rune(ext)))]) + ext
	}
	if name == "" {
		return "file"
	}
	return name
}

// ChatMessage 是一条聊天消息。
type ChatMessage struct {
	ID     string     `json:"id"`
	Sender ChatSender `json:"sender"`
	Text   string     `json:"text"`
	// Images 是 MofuBot 可以直接读取的图片，使用 data URL。
	Images []string `json:"images,omitempty"`
	// Voice 是一段语音，使用 data URL。支持 wav、mp3、ogg、m4a 和 webm。
	Voice string `json:"voice,omitempty"`
	// Files 是随消息发来的文件，最多 MaxChatFiles 个。
	Files []ChatFile `json:"files,omitempty"`
	// Forward 是转发来的消息，按时间排列。合并转发的聊天记录有多条。
	Forward []ForwardedMessage `json:"forward,omitempty"`
	ReplyTo string             `json:"reply_to,omitempty"`
	// Quote 是被回复的消息，MofuBot 没有收到过那条消息时用它理解对方指着什么说话。
	Quote *ChatQuote `json:"quote,omitempty"`
	// Mentioned 为真表示消息明确 @ 了 MofuBot。
	Mentioned bool `json:"mentioned,omitempty"`
	// Deleted 为真表示消息已删除，只需要提供 ID。
	Deleted bool      `json:"deleted,omitempty"`
	SentAt  time.Time `json:"sent_at"`
}

// ChatQuote 是被回复的一条消息。
type ChatQuote struct {
	Name string `json:"name"`
	Text string `json:"text"`
	// Self 标记那是 MofuBot 自己的发言。
	Self bool `json:"self,omitempty"`
}

// ForwardedMessage 是转发来的一条消息。
type ForwardedMessage struct {
	// Name 是原来的发言者，不知道时为空。
	Name string `json:"name,omitempty"`
	Text string `json:"text,omitempty"`
	// Images 使用 data URL。
	Images []string `json:"images,omitempty"`
	// Files 是转发消息里附带的文件。
	Files []ChatFile `json:"files,omitempty"`
	// Forward 是这条消息里又转发的聊天记录。
	Forward []ForwardedMessage `json:"forward,omitempty"`
}

// ChatSender 描述发言者。
type ChatSender struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Automated 标记自动账号。MofuBot 不回应自动账号，避免互相触发。
	Automated bool `json:"automated,omitempty"`
	// Admin 标记网站管理员，他们可以让 MofuBot 用自己的账号发布内容。
	Admin bool `json:"admin,omitempty"`
	// Self 标记 MofuBot 自己的发言，仅用于补全上下文。
	Self bool `json:"self,omitempty"`
}

// ChatOutgoing 是 MofuBot 要在聊天中发出的消息。
type ChatOutgoing struct {
	ID     string `json:"id"`
	RoomID string `json:"room_id"`
	// Text 中的 <@用户 ID> 表示 @ 对方，由网站换成自己的写法。
	Text    string `json:"text,omitempty"`
	ReplyTo string `json:"reply_to,omitempty"`
	// Typing 为真表示正在输入，此时没有其他内容。
	Typing bool `json:"typing,omitempty"`
	// Sticker 是要发送的表情图片，使用 data URL。
	Sticker string `json:"sticker,omitempty"`
	// Image 是 MofuBot 生成的图片，使用 data URL。
	Image string `json:"image,omitempty"`
	// Voice 是 MofuBot 说的一段语音，使用 data URL，此时 Text 是说的内容。只发给 Hello.Voice 为真的网站。
	Voice string `json:"voice,omitempty"`
	// File 是 MofuBot 发送的文件，只发给 Hello.Files 为真的网站。此时 Text 为可选的附带说明。
	File *ChatFile `json:"file,omitempty"`
	// Card 是要分享的内容，单独成一条消息。
	Card *ChatCard `json:"card,omitempty"`
	// Reaction 是对某条聊天消息添加或取消的表情回应，单独成一条事件。
	Reaction *ChatReaction `json:"reaction,omitempty"`
	// Process 是这条发言的生成过程，只发给 Hello.ChatProcess 为真的网站。
	// 有它时，同一个 ID 会发来多次，每次都是完整的内容，后面的替换前面的，直到 State 为 done 或 stopped。
	Process *ChatProcess `json:"process,omitempty"`
	// Queue 是这个聊天室里现在排队等回应的消息，单独成一条事件，每次都是完整的。只发给 Hello.ChatQueue 为真的网站。
	Queue *ChatQueue `json:"queue,omitempty"`
}

// ChatQueue 列出正在排队的消息，先回应的在前，为空表示没有在排的。
type ChatQueue struct {
	MessageIDs []string `json:"message_ids"`
}

// ChatNext 让正在写的回答停下，先回应排队的一条。只有正在回应的是同一个人时才行，是不是他本人由网站核实。
type ChatNext struct {
	RoomID    string `json:"room_id"`
	MessageID string `json:"message_id"`
}

// ChatProcess 是一条发言从思考到说完的过程。
type ChatProcess struct {
	State ProcessState `json:"state"`
	// Steps 按先后排列。
	Steps []Step `json:"steps,omitempty"`
	// Model 与 Tokens 是用的模型和用量，结束时才有，管理员关闭时为空。
	Model  string `json:"model,omitempty"`
	Tokens int    `json:"tokens,omitempty"`
	// MS 是从开始到结束一共用的毫秒数。
	MS int64 `json:"ms,omitempty"`
	// StoppedByUser 与 Problem 说明为什么停下：有人让它停下，或是出了错。两者都没有时是它自己不说了。
	StoppedByUser bool   `json:"stopped_by_user,omitempty"`
	Problem       string `json:"problem,omitempty"`
	// Reason 是 Problem 属于哪一类，不认识的按普通的出错处理。
	Reason ProcessReason `json:"reason,omitempty"`
	// ResetsAt 是额度什么时候恢复，只在 Reason 为 ReasonQuota 且知道时间时才有。
	ResetsAt *time.Time `json:"resets_at,omitempty"`
	// Choices 是反问时给出的现成答案，对方选中时作为普通消息发出，也可以不选、自己写。
	Choices []Choice `json:"choices,omitempty"`
	// Approval 是正在等提出要求的人同意的一件事，有了决定后不再出现。只发给 Hello.ChatControls 为真的网站。
	Approval *Approval `json:"approval,omitempty"`
	// Picks 是推荐的几样东西，开场白在正文里。
	Picks *Picks `json:"picks,omitempty"`
}

// Choice 是反问时可以直接选的一个答案。
type Choice struct {
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
}

// Approval 是要提出要求的人同意才会做的一件事。
type Approval struct {
	ID string `json:"id"`
	// UserID 是由谁决定，即提出要求的人。
	UserID string `json:"user_id,omitempty"`
	// Title 是要做什么。
	Title string `json:"title"`
	// Detail 是会碰到什么、有什么影响。
	Detail string `json:"detail,omitempty"`
	// Command 是将要执行的命令原文。
	Command string `json:"command,omitempty"`
	// ExpiresAt 之后按不同意处理。
	ExpiresAt time.Time `json:"expires_at"`
}

// Picks 是一次推荐。
type Picks struct {
	// Compare 是可以放在一起比的几项的名称，与 Pick.Values 一一对应，为空表示不能比。
	Compare []string `json:"compare,omitempty"`
	Items   []Pick   `json:"items"`
}

// Pick 是推荐的一样东西。
type Pick struct {
	// Kind 是 PickKinds 中的一种，不认识的按 thing 显示。
	Kind  string `json:"kind"`
	Title string `json:"title"`
	// Note 是一行补充，例如时长、价格，Reason 是为什么挑它。
	Note   string   `json:"note,omitempty"`
	Reason string   `json:"reason,omitempty"`
	URL    string   `json:"url,omitempty"`
	Values []string `json:"values,omitempty"`
}

// PickKinds 是推荐的种类：地方、歌曲、视频、网页和其他东西。
var PickKinds = []string{"place", "song", "video", "page", "thing"}

// ChatStop 让一条还没说完的发言停下。
type ChatStop struct {
	RoomID string `json:"room_id"`
	// ID 是 ChatOutgoing.ID。
	ID string `json:"id"`
}

// ChatDecision 是提出要求的人对 Approval 的决定。
type ChatDecision struct {
	RoomID string `json:"room_id"`
	// UserID 必须是正在回应的那个人，由网站核实。
	UserID   string   `json:"user_id"`
	Decision Decision `json:"decision"`
}

// Decision 是对一件事的决定。
type Decision string

// 可以作出的决定。DecideAlways 表示这一轮对话里同样的事不用再问。
const (
	DecideOnce   Decision = "once"
	DecideAlways Decision = "always"
	DecideReject Decision = "reject"
)

// ProcessState 是发言所处的阶段。
type ProcessState string

// 发言所处的阶段。
const (
	// ProcessWorking 表示在思考或使用工具，此时 Text 为空。
	ProcessWorking ProcessState = "working"
	// ProcessWriting 表示正在写，Text 是已经写出的部分。
	ProcessWriting ProcessState = "writing"
	// ProcessDone 表示说完了。只发图片、语音等附件时 Text 为空，附件随后单独发出。
	ProcessDone ProcessState = "done"
	// ProcessStopped 表示没有说完就停下了。
	ProcessStopped ProcessState = "stopped"
)

// ProcessReason 是没有说完的原因。
type ProcessReason string

// 没有说完的几类原因。
const (
	// ReasonModel 表示模型连不上或没有响应，不是提问的人的问题。
	ReasonModel ProcessReason = "model"
	// ReasonQuota 表示额度用完了，在恢复之前再试也没有用。
	ReasonQuota ProcessReason = "quota"
	// ReasonLength 表示写到长度上限，话没有说完，Text 是已经写出的部分。
	ReasonLength ProcessReason = "length"
	// ReasonApproval 表示到期没有人同意，那件事没有做。
	ReasonApproval ProcessReason = "approval"
	// ReasonTimeout 表示用的时间太长。
	ReasonTimeout ProcessReason = "timeout"
)

// Attachment 是聊天里发来的图片或文件。
type Attachment struct {
	// MessageID 是哪条聊天消息里的。
	MessageID string `json:"message_id"`
	// Name 是文件名，图片没有。
	Name string `json:"name,omitempty"`
	// Pages 是文件一共有几页，数不出来时为 0。
	Pages int `json:"pages,omitempty"`
}

// Step 是过程中的一步：想了一会儿，或用了一个工具。
type Step struct {
	ID string `json:"id"`
	// Kind 是 think 或 tool。
	Kind string `json:"kind"`
	// Title 是工具的名称，思考时为空。
	Title string `json:"title,omitempty"`
	// Icon 是适合这一步的图标，不认识的按 IconTool 显示。
	Icon string `json:"icon,omitempty"`
	// Detail 是这一步的对象，例如检索词。
	Detail string `json:"detail,omitempty"`
	// Text 是思考的内容，管理员选择不展示时为空。
	Text string `json:"text,omitempty"`
	// Status 是 running、ok，其他值都表示没有成功。
	Status string `json:"status"`
	// Sources 是找到或读过的内容。
	Sources []Source `json:"sources,omitempty"`
	// Attachments 是这一步看的图片或文件。
	Attachments []Attachment `json:"attachments,omitempty"`
	// Tasks 是这一步分给几个助手同时去做的事，其他步骤没有。
	Tasks []StepTask `json:"tasks,omitempty"`
	// Plan 是这一步列出的计划，之后随进度更新。
	Plan []PlanItem `json:"plan,omitempty"`
	// Output 是命令输出的末尾，Omitted 是前面省略的行数。
	Output  string `json:"output,omitempty"`
	Omitted int    `json:"omitted,omitempty"`
	// Files 是这一步改动的文件。
	Files []FileChange `json:"files,omitempty"`
	// MS 是用时的毫秒数，进行中时为 0。
	MS int64 `json:"ms,omitempty"`
}

// PlanItem 是计划里的一项。
type PlanItem struct {
	Title string `json:"title"`
	// Status 为空表示还没开始，其余取值与 Step 相同。
	Status string `json:"status,omitempty"`
}

// FileChange 是改动的一个文件。
type FileChange struct {
	Path    string `json:"path"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	// Diff 每行以 +、- 或空格开头，过长时只有开头。
	Diff string `json:"diff,omitempty"`
}

// StepTask 是分头去做的一件事。
type StepTask struct {
	// Title 是交代的事情。
	Title string `json:"title"`
	// Status 的取值与 Step 相同。
	Status string `json:"status"`
	// Note 是正在用的功能和对象，在思考或已经结束时为空。
	Note string `json:"note,omitempty"`
	// MS 是用时的毫秒数，进行中时为 0。
	MS int64 `json:"ms,omitempty"`
}

// 步骤的种类。
const (
	StepThink = "think"
	StepTool  = "tool"
)

// 步骤的图标。
const (
	IconSearch = "search"
	IconWeb    = "web"
	IconRead   = "read"
	IconMemory = "memory"
	IconChat   = "chat"
	IconFile   = "file"
	IconList   = "list"
	IconTime   = "time"
	IconUsage  = "usage"
	IconImage  = "image"
	IconMusic  = "music"
	IconVoice  = "voice"
	IconWrite  = "write"
	IconAgent  = "agent"
	IconRun    = "run"
	IconEdit   = "edit"
	IconPlan   = "plan"
	IconAsk    = "ask"
	IconTool   = "tool"
)

// Source 是一份可以打开的内容。
type Source struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// ChatCard 指向一份可以用卡片显示的内容，Type 来自 Hello.Cards。
type ChatCard struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// ChatReaction 表示对一条聊天消息添加或取消表情回应。
type ChatReaction struct {
	MessageID string `json:"message_id"`
	// Emoji 是要添加或取消的表情符号或名称（来自 Hello.Reactions）。
	Emoji string `json:"emoji"`
	// Remove 为真时表示取消这个回应。
	Remove bool `json:"remove,omitempty"`
}

// ChatReactionEvent 是网站上报的一条消息回应变化，例如有人给 MofuBot 的消息点了表情。
type ChatReactionEvent struct {
	EventID     string    `json:"event_id,omitempty"`
	RoomID      string    `json:"room_id"`
	RoomName    string    `json:"room_name,omitempty"`
	MessageID   string    `json:"message_id"`
	MessageText string    `json:"message_text,omitempty"`
	Emoji       string    `json:"emoji"`
	ActorUserID string    `json:"actor_user_id"`
	ActorName   string    `json:"actor_name,omitempty"`
	Removed     bool      `json:"removed,omitempty"`
	OccurredAt  time.Time `json:"occurred_at,omitempty"`
}

// Error 是协议统一的错误结构。
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// ErrorResponse 是非 2xx 响应的正文。
type ErrorResponse struct {
	Error Error `json:"error"`
}
