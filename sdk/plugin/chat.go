package plugin

import (
	"context"
	"errors"
	"strings"

	"github.com/VOD-Studio/mofubot/internal/rpc"
)

// 调用聊天平台时能认出来的错误。
const (
	// CodeUnsupported 表示这个平台或这份配置做不了。
	CodeUnsupported = -32021
	// CodeRefused 表示平台没有答应，例如机器人没有权限，说明写在错误里。
	CodeRefused = -32022
	// CodeTooLarge 表示文件超过平台允许下载的大小。
	CodeTooLarge = -32023
)

var (
	// ErrUnsupported 见 CodeUnsupported。
	ErrUnsupported = errors.New("这里做不了")
	// ErrRefused 见 CodeRefused。
	ErrRefused = errors.New("平台没有答应")
	// ErrTooLarge 见 CodeTooLarge。
	ErrTooLarge = errors.New("文件太大")
)

// RoomRef 指明一个聊天室，和 Scope 里的 SiteID、RoomID 相同。可以保存下来以后用，不需要正在处理的调用。
type RoomRef struct {
	SiteID string `json:"site_id"`
	RoomID string `json:"room_id"`
}

// ChatPerson 是聊天室里的一个人。
type ChatPerson struct {
	// ID 带着平台，例如 telegram:123。以频道或群的身份说话时是那个频道的编号，例如 telegram:-1001。
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Username 不带 @，没有时为空。
	Username string `json:"username,omitempty"`
	// Automated 表示是机器人，Self 表示就是 MofuBot。
	Automated bool `json:"automated,omitempty"`
	Self      bool `json:"self,omitempty"`
	// Manage 表示能管理这个聊天室：群主、管理员、匿名的管理员，以及群绑定的频道。
	Manage bool `json:"manage,omitempty"`
}

// 附件的种类。
const (
	AttachImage     = "image"
	AttachSticker   = "sticker"
	AttachAnimation = "animation"
	AttachVideo     = "video"
	AttachVoice     = "voice"
	AttachAudio     = "audio"
	AttachFile      = "file"
	AttachContact   = "contact"
	AttachPoll      = "poll"
	AttachStory     = "story"
)

// Attachment 说明一个附件，内容用 Host.ChatMedia 取。
type Attachment struct {
	// Ref 几天后仍然能用，为空表示取不到。
	Ref  string `json:"ref,omitempty"`
	Kind string `json:"kind"`
	// Name 是文件名。联系人是名字和号码，投票是题目和选项。
	Name string `json:"name,omitempty"`
	MIME string `json:"mime,omitempty"`
	Size int64  `json:"size,omitempty"`
	// Width 与 Height 是像素，Duration 是秒。
	Width    int `json:"width,omitempty"`
	Height   int `json:"height,omitempty"`
	Duration int `json:"duration,omitempty"`
	// ThumbRef 是缩略图。
	ThumbRef string `json:"thumb_ref,omitempty"`
}

// ChatForward 是转发的内容原来由谁说。对方隐藏了身份时只有 Name。
type ChatForward struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"name"`
	Username string `json:"username,omitempty"`
}

// ChatMessage 是聊天室里的一条消息。
type ChatMessage struct {
	ID   string  `json:"id"`
	Room RoomRef `json:"room"`
	// GroupID 是所在的群。分话题的群每个话题是一个聊天室，它们的 GroupID 相同；不分话题时等于 Room.RoomID。
	GroupID  string     `json:"group_id,omitempty"`
	RoomName string     `json:"room_name,omitempty"`
	Direct   bool       `json:"direct,omitempty"`
	Sender   ChatPerson `json:"sender"`
	// Text 是原文，图片的说明也在这里，不含 MofuBot 加的标记。
	Text   string `json:"text,omitempty"`
	SentAt int64  `json:"sent_at"`
	// Edited 表示这是改过以后的内容，只在钩子里有。
	Edited  bool   `json:"edited,omitempty"`
	ReplyTo string `json:"reply_to,omitempty"`
	// Album 相同的几条是一起发的。
	Album string `json:"album,omitempty"`
	// Forward 不为空时，Text 和附件都是别人的。
	Forward *ChatForward `json:"forward,omitempty"`
	// Quote 是从别的聊天里引用过来的话，引用本群的消息时看 ReplyTo。
	Quote string `json:"quote,omitempty"`
	// Links 是里面的网址，包括藏在文字后面和按钮上的。
	Links []string `json:"links,omitempty"`
	// Via 是借哪个机器人发的，写用户名。
	Via         string       `json:"via,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
}

// MessageParams 是 hook/message 的参数。
type MessageParams struct {
	Scope   Scope       `json:"scope"`
	Message ChatMessage `json:"message"`
}

// MessageResult 是 hook/message 的结果。
type MessageResult struct {
	// Handled 表示插件处理了，MofuBot 不再执行里面的命令，也不接话。
	Handled bool `json:"handled,omitempty"`
}

// 群成员的变化。
const (
	MemberJoined       = "joined"
	MemberLeft         = "left"
	MemberBanned       = "banned"
	MemberUnbanned     = "unbanned"
	MemberRestricted   = "restricted"
	MemberUnrestricted = "unrestricted"
	// MemberChanged 是其他身份变化，例如成了管理员。
	MemberChanged = "changed"
	// MemberAnnounced 是群里出现了“某人加入了群组”这样一条消息，MessageID 是它的编号。
	MemberAnnounced = "announced"
)

// MemberParams 是 hook/member 的参数。
type MemberParams struct {
	Scope    Scope   `json:"scope"`
	Room     RoomRef `json:"room"`
	RoomName string  `json:"room_name,omitempty"`
	Change   string  `json:"change"`
	// Person 是变了的人，By 是谁做的，自己进群或离开时就是本人。
	Person    ChatPerson `json:"person"`
	By        ChatPerson `json:"by"`
	MessageID string     `json:"message_id,omitempty"`
}

// PressParams 是 hook/press 的参数。
type PressParams struct {
	Scope     Scope   `json:"scope"`
	Room      RoomRef `json:"room"`
	GroupID   string  `json:"group_id,omitempty"`
	MessageID string  `json:"message_id"`
	// Person 是点的人。群里谁都能点，要自己检查。
	Person ChatPerson `json:"person"`
	Data   string     `json:"data"`
}

// PressResult 是给点的人看的一句话，别人看不到。
type PressResult struct {
	Toast string `json:"toast,omitempty"`
	// Alert 让这句话弹出来，要点一下才关掉。
	Alert bool `json:"alert,omitempty"`
}

// MaxButtonData 是 ChatButton.Data 的字节数上限。
const MaxButtonData = 48

// ChatButton 是消息下面的按钮，Data 和 URL 二选一：前者点了交给 Plugin.Press，后者打开网址。
type ChatButton struct {
	Text string `json:"text"`
	Data string `json:"data,omitempty"`
	URL  string `json:"url,omitempty"`
}

// ChatRoomsParams 是 host/chat.rooms 的参数。
type ChatRoomsParams struct {
	// Room 不为空时只看这一个。
	Room *RoomRef `json:"room,omitempty"`
	// Rights 表示向平台查 MofuBot 在里面的权限，要同时写 Room。
	Rights bool `json:"rights,omitempty"`
}

// ChatRoom 是聊天平台上的一个聊天室。
type ChatRoom struct {
	RoomRef
	GroupID string `json:"group_id"`
	Name    string `json:"name"`
	// Platform 是平台的名称，例如 Telegram。
	Platform string `json:"platform"`
	Direct   bool   `json:"direct,omitempty"`
	// Online 表示现在连得上，Buttons 与 Moderation 表示平台支持按钮和管群。
	Online     bool        `json:"online,omitempty"`
	Buttons    bool        `json:"buttons,omitempty"`
	Moderation bool        `json:"moderation,omitempty"`
	Rights     *ChatRights `json:"rights,omitempty"`
}

// ChatRights 是 MofuBot 在群里的权限。
type ChatRights struct {
	// Delete 是删别人的消息，Restrict 是禁言、踢出和封禁。
	Delete   bool `json:"delete"`
	Restrict bool `json:"restrict"`
}

// ChatPeopleParams 是 host/chat.people 的参数。ID 为空时列出群主和管理员，否则只查这个人。
type ChatPeopleParams struct {
	Room RoomRef `json:"room"`
	ID   string  `json:"id,omitempty"`
}

// ChatMessagesParams 是 host/chat.messages 的参数，写了的条件都要满足。
type ChatMessagesParams struct {
	Room    RoomRef  `json:"room"`
	IDs     []string `json:"ids,omitempty"`
	ReplyTo string   `json:"reply_to,omitempty"`
	Album   string   `json:"album,omitempty"`
	// Sender 是 ChatPerson.ID。
	Sender string `json:"sender,omitempty"`
	// From 与 To 是 Unix 时间，包括两端，0 表示不限。
	From int64 `json:"from,omitempty"`
	To   int64 `json:"to,omitempty"`
	// Before 是一条消息的编号，只要它之前的，用来往前翻。
	Before string `json:"before,omitempty"`
	// Limit 默认 50，最多 200，取最近的。
	Limit int `json:"limit,omitempty"`
}

// ChatMediaParams 是 host/chat.media 的参数。
type ChatMediaParams struct {
	Room RoomRef `json:"room"`
	// Ref 来自 Attachment，Name 是存成什么名字，可以为空。
	Ref  string `json:"ref"`
	Name string `json:"name,omitempty"`
}

// ChatSendParams 是 host/chat.send 的参数。
type ChatSendParams struct {
	Room RoomRef `json:"room"`
	// Person 不为空时私聊发给这个人，Room 说明用哪个机器人。他没有找机器人说过话时发不过去。
	Person  string `json:"person,omitempty"`
	ReplyTo string `json:"reply_to,omitempty"`
	// Text 里的 <@telegram:123> 会 @ 这个人，名字从 Mentions 和聊天记录里找。最多 4000 字。
	Text     string       `json:"text"`
	Mentions []ChatPerson `json:"mentions,omitempty"`
	// Buttons 是几行按钮。
	Buttons [][]ChatButton `json:"buttons,omitempty"`
	ChatStyle
}

// ChatStyle 是发消息时的样子。
type ChatStyle struct {
	// Markdown 为真时，Text 里可以写 **加粗**、`代码` 和 [文字](https://…)，其他写法原样显示，做不到的平台去掉标记。
	// 别人写的内容放进来之前用 EscapeChat 处理，免得变成链接或 @ 到人。
	Markdown bool `json:"markdown,omitempty"`
	// NoPreview 不显示网址的预览。
	NoPreview bool `json:"no_preview,omitempty"`
}

var chatEscaper = strings.NewReplacer(`\`, `\\`, "`", "\\`", `*`, `\*`, `[`, `\[`, `]`, `\]`, `<`, `\<`)

// EscapeChat 让一段文字在 ChatStyle.Markdown 里原样显示。
func EscapeChat(text string) string { return chatEscaper.Replace(text) }

// ChatSent 是发出去的消息。
type ChatSent struct {
	Room      RoomRef `json:"room"`
	MessageID string  `json:"message_id"`
}

// ChatEditParams 是 host/chat.edit 的参数，只能改 MofuBot 自己发的。没有写 Buttons 时去掉按钮。
type ChatEditParams struct {
	Room      RoomRef        `json:"room"`
	MessageID string         `json:"message_id"`
	Text      string         `json:"text"`
	Mentions  []ChatPerson   `json:"mentions,omitempty"`
	Buttons   [][]ChatButton `json:"buttons,omitempty"`
	ChatStyle
}

// ChatDeleteParams 是 host/chat.delete 的参数，只能删 MofuBot 自己发的。
type ChatDeleteParams struct {
	Room       RoomRef  `json:"room"`
	MessageIDs []string `json:"message_ids"`
}

// 管群的动作。
const (
	ModerateDelete = "delete"
	ModerateMute   = "mute"
	ModerateUnmute = "unmute"
	// ModerateKick 是移出群，他还能再进来。
	ModerateKick = "kick"
	// ModerateBan 是移出群并且不能再进来。在 Telegram 的超级群里，他说过的话会一起消失，解除后也回不来。
	ModerateBan   = "ban"
	ModerateUnban = "unban"
)

// ChatModerateParams 是 host/chat.moderate 的参数。
type ChatModerateParams struct {
	Room   RoomRef `json:"room"`
	Action string  `json:"action"`
	// Person 是对谁做，MessageIDs 只用于 ModerateDelete，一次最多 100 条。
	Person     string   `json:"person,omitempty"`
	MessageIDs []string `json:"message_ids,omitempty"`
	// Seconds 是禁言或封禁多久，0 表示一直。不足一分钟的按一分钟算。
	Seconds int64 `json:"seconds,omitempty"`
}

func (h *Host) chat(ctx context.Context, method string, params, out any) error {
	err := h.conn.Call(ctx, method, params, out)
	if e, ok := errors.AsType[*rpc.Error](err); ok {
		switch e.Code {
		case CodeUnsupported:
			return known{ErrUnsupported, e.Message}
		case CodeRefused:
			return known{ErrRefused, e.Message}
		case CodeTooLarge:
			return known{ErrTooLarge, e.Message}
		}
	}
	return err
}

// known 是能用 errors.Is 认出来、说明又可以直接给人看的错误。
type known struct {
	kind    error
	message string
}

func (e known) Error() string { return e.message }
func (e known) Unwrap() error { return e.kind }

// ChatRooms 列出聊天平台上能用这个插件的聊天室，要有人说过话才会出现。需要 chat.read 权限。
func (h *Host) ChatRooms(ctx context.Context, p ChatRoomsParams) (out []ChatRoom, err error) {
	return out, h.chat(ctx, MethodHostChatRooms, p, &out)
}

// ChatPeople 列出群主和管理员，或查一个人现在的情况，他不在群里时结果为空。需要 chat.read 权限。
func (h *Host) ChatPeople(ctx context.Context, p ChatPeopleParams) (out []ChatPerson, err error) {
	return out, h.chat(ctx, MethodHostChatPeople, p, &out)
}

// ChatMessages 从旧到新列出聊过的话，最多是最近 14 天的 5000 条，不含撤回和删掉的。需要 chat.read 权限。
func (h *Host) ChatMessages(ctx context.Context, p ChatMessagesParams) (out []ChatMessage, err error) {
	return out, h.chat(ctx, MethodHostChatMessages, p, &out)
}

// ChatMedia 把附件原样存成文件，一天后删掉。需要 chat.read 权限。
func (h *Host) ChatMedia(ctx context.Context, p ChatMediaParams) (out Upload, err error) {
	return out, h.chat(ctx, MethodHostChatMedia, p, &out)
}

// ChatSend 在聊天平台上发一条消息，不经过模型。需要 chat.send 权限。
func (h *Host) ChatSend(ctx context.Context, p ChatSendParams) (out ChatSent, err error) {
	return out, h.chat(ctx, MethodHostChatSend, p, &out)
}

// ChatEdit 修改自己发的消息。需要 chat.send 权限。
func (h *Host) ChatEdit(ctx context.Context, p ChatEditParams) error {
	return h.chat(ctx, MethodHostChatEdit, p, nil)
}

// ChatDelete 删除自己发的消息，已经不在的不算错误。需要 chat.send 权限。
func (h *Host) ChatDelete(ctx context.Context, p ChatDeleteParams) error {
	return h.chat(ctx, MethodHostChatDelete, p, nil)
}

// ChatModerate 删别人的消息、禁言、踢出、封禁或解除。需要 chat.moderate 权限。
//
// 群主、管理员和 MofuBot 自己动不了，会返回 ErrRefused。MofuBot 要是群管理员，并且有相应的权限。
func (h *Host) ChatModerate(ctx context.Context, p ChatModerateParams) error {
	return h.chat(ctx, MethodHostChatModerate, p, nil)
}
