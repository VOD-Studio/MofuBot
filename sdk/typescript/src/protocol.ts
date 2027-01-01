/** 接入协议的类型。字段含义以 `protocol/README.md` 为准，与 Go 侧保持一致。 */

export const PROTOCOL_VERSION = 1;
export const MAX_DOCUMENTS_PER_PUSH = 100;
export const MAX_REVOCATIONS = 1000;
export const MAX_FILE_SIZE = 10 << 20;
export const MAX_CHAT_FILES = 4;

export interface SiteInfo {
	name: string;
	url: string;
	description?: string;
	locale?: string;
	/** 允许嵌入聊天窗口的页面来源，例如 `https://example.com` */
	origins: string[];
	/** 聊天室里能以卡片显示的内容种类，description 告诉模型编号从哪里来 */
	cards?: { type: string; title: string; description: string }[];
	/** 聊天室能不能播放语音消息 */
	voice?: boolean;
	/** 聊天室能不能接收并发送文件 */
	files?: boolean;
	/** 聊天室里的人能不能让 MofuBot 代办事情，设置 `onAsk` 后自动为真 */
	chat_actions?: boolean;
	/** 聊天室能显示回答过程，并按编号更新已经发出的发言 */
	chat_process?: boolean;
	/** 对方能在聊天室里让回答停下、答复 `ChatProcess.approval`，要和 `chat_process` 一起使用 */
	chat_controls?: boolean;
	/** 能显示哪些消息在排队等回应，和 chat_process 一起使用，见 `ChatOutgoing.queue` */
	chat_queue?: boolean;
	/** 有人点歌时能不能提供原曲，设置 `onSong` 后自动为真 */
	songs?: boolean;
	/** 能不能替 MofuBot 向互通的其他网站申请权限，设置 `onGrants` 后自动为真 */
	grants?: boolean;
	/** 能不能说明一个用户能不能看某个聊天室，设置 `onRoom` 后自动为真 */
	rooms?: boolean;
	/** 能直接写进聊天文字的公开表情，例如 `[doge]`，常用的排在前面 */
	emojis?: string[];
	/** 聊天室里可用于给消息点表情回应的符号或名称，例如 `👍`、`❤️`、`[doge]` */
	reactions?: string[];
	/** 绑定其他平台账号的页面，可以是以 / 开头的站内路径。MofuBot 会加上参数 `channel`，见 {@link LinkChannel} */
	link_url?: string;
	/** 网站自行处理的斜杠命令，命中后不经模型直接以 Call（函数名 `cmd_` + name）派发给网站 */
	chat_commands?: SiteCommand[];
}

export interface SiteCommand {
	name: string;
	aliases?: string[];
	description: string;
	locales?: Record<string, string>;
	direct_only?: boolean;
	admin?: boolean;
	requires_mention?: boolean;
}

export const TASK_EXECUTE_FUNCTION = "task_execute";

export interface ChatEvent {
	event_id: string;
	type: "member.muted" | "member.kicked";
	room_id: string;
	room_name?: string;
	target_user_id: string;
	target_name?: string;
	actor_user_id?: string;
	muted?: boolean;
	reason?: string;
	occurred_at?: string;
}

export interface ChatTask {
	id: string;
	creator_user_id: string;
	dm_room_id: string;
	room_id: string;
	room_name?: string;
	peer?: string;
	target_user_id: string;
	target_name?: string;
	triggers: ("on_muted" | "on_kicked")[];
	enabled: boolean;
	created_at: string;
	updated_at: string;
}

export interface ChatTaskCreate {
	creator_user_id: string;
	dm_room_id: string;
	room_id: string;
	room_name?: string;
	peer?: string;
	target_user_id: string;
	target_name?: string;
	triggers: ("on_muted" | "on_kicked")[];
}

export interface TaskExecuteArgs {
	task_id: string;
	room_id: string;
	room_name?: string;
	action: "unmute" | "invite";
	target_user_id: string;
	target_name?: string;
	creator_user_id: string;
	trigger_event_id: string;
}

/** 网站已经上线的一个版本，会原样发到群里，只写所有人都能看的内容 */
export interface Release {
	version: string;
	/** RFC 3339 时间，用来判断哪些版本还没有告诉过大家 */
	published_at: string;
	/** 完整说明所在的页面，可以是以 / 开头的站内路径 */
	url?: string;
	sections: { title: string; changes: string[] }[];
}

/** 对所有人公开的一份内容。只有部分用户可见的内容应登记为查询功能，不要推送。 */
export interface Document {
	id: string;
	type: string;
	type_label?: string;
	title: string;
	summary?: string;
	body: string;
	url: string;
	author?: string;
	tags?: string[];
	metadata?: Record<string, string>;
	/** ISO 8601 时间 */
	updated_at: string;
	/** 内容变化时必须变化 */
	revision: string;
}

export interface ManifestEntry {
	id: string;
	revision: string;
}

/** `read` 直接执行；`write` 执行后告知；`confirm` 必须先由用户本人确认 */
export type Risk = "read" | "write" | "confirm";

export interface FunctionSpec {
	name: string;
	title: string;
	description: string;
	group?: string;
	/** 描述参数对象的 JSON Schema */
	parameters?: Record<string, unknown>;
	risk: Risk;
	/** 未登录访客是否可用，只允许用于 `read` 或页面功能 */
	public?: boolean;
	/** 只提供给身份标记为管理员的用户，不代替权限校验 */
	admin?: boolean;
	/** 以 MofuBot 自己的账号执行，例如发布自己的动态，risk 必须为 write */
	own?: boolean;
	/** 仅用于展示，权限由网站在执行时校验 */
	permission?: string;
	keywords?: string[];
}

export interface Call {
	id: string;
	function: string;
	arguments: unknown;
	identity?: string;
	/** 为真时以 MofuBot 自己的账号执行，此时没有 identity */
	own?: boolean;
	/** 不为空时是有人在聊天室里提出这件事，此时没有 identity，由网站核对发这条消息的人 */
	asker?: ChatAsker;
	/** MofuBot 为这次发布画的图，data URL */
	images?: string[];
	expires_at: string;
}

/** 聊天室里提出要求的那条消息 */
export interface ChatAsker {
	room_id: string;
	message_id: string;
}

export interface Confirmation {
	id: string;
	title: string;
	summary?: string;
	details?: { label: string; value: string }[];
	danger?: boolean;
	expires_at: string;
	/** 由谁决定，例如“对方站长”。只用于聊天室，省略表示提出要求的人本人 */
	approver?: string;
}

/** 聊天消息中附带的一个文件 */
export interface ChatFile {
	/** 文件名（包含扩展名），例如 `report.pdf` */
	name: string;
	/** 文件内容的 data URL，例如 `data:application/pdf;base64,...`，原始大小不超过 MAX_FILE_SIZE */
	data: string;
}

/** 转发来的一条消息，name 是原来的发言者 */
export interface ForwardedMessage {
	name?: string;
	text?: string;
	/** data URL */
	images?: string[];
	/** 转发消息里附带的文件 */
	files?: ChatFile[];
	/** 这条消息里又转发的聊天记录 */
	forward?: ForwardedMessage[];
}

/** 转交给 MofuBot 的一条聊天消息。相同的消息 id 会覆盖之前的内容 */
export interface ChatRoom {
	id: string;
	name?: string;
	/** 只有对方与 MofuBot 的私聊 */
	direct?: boolean;
	/** 一篇内容下的评论区 */
	comments?: boolean;
}

/** 续办聊天室功能前需要复核的当前设置，不代表网站授予了权限 */
export interface ChatPolicy {
	enabled: boolean;
	admins_only: boolean;
	/** 按聊天室所属站点编号覆盖 admins_only，缺省沿用默认值 */
	peer_admins_only?: Record<string, boolean>;
}

/** 询问一个聊天室里能用哪些命令 */
export interface ChatCommandsRequest {
	room: ChatRoom;
	/** 询问的人是网站管理员，为真时也列出只给管理员的命令 */
	admin?: boolean;
}

/** 一个以 / 开头的命令 */
export interface ChatCommand {
	/** 不含开头的斜杠 */
	name: string;
	/** 同样能用的其他写法，例如中文名 */
	aliases?: string[];
	description: string;
	/** 说明的其他写法，键是 en、ja 这样的语言代码，没有写的用 description */
	locales?: Record<string, string>;
	/** 提供它的插件的名称，MofuBot 自己的命令没有 */
	source?: string;
	/** 只有网站管理员能用 */
	admin?: boolean;
	/** 要同时 @ MofuBot 才执行 */
	requires_mention?: boolean;
}

export interface ChatIncoming {
	room: ChatRoom;
	/** 聊天室所属的对端站点编号，来自 GrantSite.id。本地聊天室不传 */
	peer?: string;
	message: {
		id: string;
		/** automated 标记自动账号，self 标记 MofuBot 自己，admin 标记网站管理员 */
		sender: { id: string; name: string; automated?: boolean; self?: boolean; admin?: boolean };
		text: string;
		/** data URL */
		images?: string[];
		/** data URL，支持 wav、mp3、ogg、m4a 和 webm */
		voice?: string;
		/** 随消息发来的文件，最多 MAX_CHAT_FILES 个 */
		files?: ChatFile[];
		/** 转发来的消息，按时间排列 */
		forward?: ForwardedMessage[];
		reply_to?: string;
		/** 被回复的消息，self 标记那是 MofuBot 说的 */
		quote?: { name: string; text: string; self?: boolean };
		mentioned?: boolean;
		deleted?: boolean;
		sent_at: string;
	};
	/**
	 * 只在回应这条消息时能用的功能，最多 24 项，评论区不支持。调用时附带 `asker`，由 `onChatFunction` 处理。
	 * risk 只能是 `write` 或 `confirm`。表示聊天消息的字符串参数写 `format: "chat-message"`，会换成消息 id 再交给网站。
	 */
	functions?: FunctionSpec[];
	/** 关于当前消息缺少哪些聊天室功能及原因的公开说明，不是指令或授权 */
	function_notes?: string;
}

export interface ChatOutgoing {
	id: string;
	room_id: string;
	/** `<@用户 ID>` 表示 @ 对方 */
	text?: string;
	reply_to?: string;
	/** 为真时只表示正在输入 */
	typing?: boolean;
	/** data URL */
	sticker?: string;
	/** MofuBot 生成的图片，data URL */
	image?: string;
	/** MofuBot 说的一段语音，data URL，此时 text 是说的内容 */
	voice?: string;
	/** MofuBot 发送的文件，只发给 files 为真的网站，此时 text 为可选说明 */
	file?: ChatFile;
	/** 要分享的内容，type 来自登记的 cards */
	card?: { type: string; id: string };
	/** 对某条聊天消息添加或取消的表情回应，单独成一条事件 */
	reaction?: ChatReaction;
	/** 有它时同一个 id 会发来多次，每次都是完整内容，直到 state 为 done 或 stopped */
	process?: ChatProcess;
	/** 现在排队等回应的消息，单独成一条事件，每次都是完整的。只发给 chat_queue 为真的网站 */
	queue?: ChatQueue;
}

export interface ChatReaction {
	message_id: string;
	emoji: string;
	remove?: boolean;
}

export interface ChatReactionEvent {
	event_id?: string;
	room_id: string;
	room_name?: string;
	message_id: string;
	message_text?: string;
	emoji: string;
	actor_user_id: string;
	actor_name?: string;
	removed?: boolean;
	occurred_at?: string;
}

export interface ChatProcess {
	/** working 在思考或使用工具；writing 正在写，text 是已写出的部分；stopped 没有说完 */
	state: "working" | "writing" | "done" | "stopped";
	steps?: Step[];
	/** 用的模型和用量，结束时才有，管理员关闭时没有 */
	model?: string;
	tokens?: number;
	/** 一共用的毫秒数 */
	ms?: number;
	/** 为什么停下：有人让它停下，或是出了错 */
	stopped_by_user?: boolean;
	problem?: string;
	/** `problem` 属于哪一类，不认识的按普通的出错处理 */
	reason?: "model" | "quota" | "length" | "approval" | "timeout" | (string & {});
	/** 额度什么时候恢复，只在 `reason` 为 `quota` 且知道时间时才有 */
	resets_at?: string;
	/** 反问时给出的现成答案，对方选中时作为普通消息发出 */
	choices?: Choice[];
	/** 正在等提出要求的人同意的一件事，只发给 chat_controls 为真的网站 */
	approval?: Approval;
	/** 推荐的几样东西，开场白在正文里 */
	picks?: Picks;
}

/** 反问时可以直接选的一个答案 */
export interface Choice {
	title: string;
	detail?: string;
}

/** 要提出要求的人同意才会做的一件事 */
export interface Approval {
	id: string;
	/** 由谁决定，即提出要求的人 */
	user_id?: string;
	title: string;
	/** 会碰到什么、有什么影响 */
	detail?: string;
	/** 将要执行的命令原文 */
	command?: string;
	/** 过了这个时间按不同意处理 */
	expires_at: string;
}

/** 一次推荐 */
export interface Picks {
	/** 可以放在一起比的几项的名称，与 `PickItem.values` 一一对应 */
	compare?: string[];
	items: PickItem[];
}

/** 推荐的一样东西 */
export interface PickItem {
	/** place、song、video、page 或 thing，不认识的按 thing 显示 */
	kind: string;
	title: string;
	/** 一行补充，例如时长、价格 */
	note?: string;
	/** 为什么挑它 */
	reason?: string;
	url?: string;
	values?: string[];
}

/** 让一条还没说完的发言停下，id 是 `ChatOutgoing.id` */
export interface ChatStop {
	room_id: string;
	id: string;
}

/** 让正在写的回答停下，先回应排队的一条。要先核实是他本人点的 */
export interface ChatNext {
	room_id: string;
	message_id: string;
}

/** 正在排队等回应的消息，先回应的在前 */
export interface ChatQueue {
	message_ids: string[];
}

/** 聊天里发来的图片或文件 */
export interface Attachment {
	message_id: string;
	/** 文件名，图片没有 */
	name?: string;
	/** 一共有几页，数不出来时没有 */
	pages?: number;
}

/** 提出要求的人对 `Approval` 的决定，always 表示这一轮对话里同样的事不用再问 */
export interface ChatDecision {
	room_id: string;
	/** 由网站核实，必须是正在回应的那个人 */
	user_id: string;
	decision: "once" | "always" | "reject";
}

export interface Step {
	id: string;
	kind: "think" | "tool";
	title?: string;
	/** 适合这一步的图标，取值见接入协议，不认识的当作 tool */
	icon?: string;
	detail?: string;
	/** 思考的内容 */
	text?: string;
	/** running、ok，其他值都表示没有成功 */
	status: string;
	sources?: { title: string; url: string }[];
	/** 这一步看的图片或文件 */
	attachments?: Attachment[];
	/** 这一步分给几个助手同时去做的事 */
	tasks?: StepTask[];
	/** 这一步列出的计划，之后随进度更新。status 为空表示还没开始 */
	plan?: { title: string; status?: string }[];
	/** 命令输出的末尾，omitted 是前面省略的行数 */
	output?: string;
	omitted?: number;
	/** 这一步改动的文件，diff 每行以 +、- 或空格开头 */
	files?: { path: string; added: number; removed: number; diff?: string }[];
	/** 用时的毫秒数 */
	ms?: number;
}

/** 分头去做的一件事 */
export interface StepTask {
	/** 交代的事情 */
	title: string;
	/** 取值与 Step 相同 */
	status: string;
	/** 正在用的功能和对象，在思考或已经结束时没有 */
	note?: string;
	/** 用时的毫秒数 */
	ms?: number;
}

export interface SiteEvent {
	type: string;
	call?: Call;
	chat?: ChatOutgoing;
	profile?: Profile;
	song?: SongRequest;
	grants?: GrantsRequest;
	room?: RoomRequest;
}

/** 有人要打开聊天室里的应用，问网站他现在能不能看 */
export interface RoomRequest {
	id: string;
	room_id: string;
	/** 网站签发的身份里的 `sub`，MofuBot 已经校验过签名 */
	user_id: string;
	expires_at: string;
}

/** 聊天室不存在、已经退出或被移出时 `access` 为假，不用说明是哪一种 */
export interface RoomAccess {
	access: boolean;
	/** 能管理这个聊天室，例如群主和管理员 */
	manage?: boolean;
	name?: string;
}

/** 管理员在后台办理 MofuBot 在其他网站的权限 */
export interface GrantsRequest {
	id: string;
	action: "list" | "request" | "withdraw" | "room" | "withdraw_room" | "release" | "pause" | "resume";
	/** 对方网站的编号，来自 `GrantSite.id`，`list` 时没有 */
	site?: string;
	/** 接入网站的本地聊天室编号。room/withdraw_room 必填；release/pause/resume 省略时为全站 */
	room_id?: string;
	/** 要操作的功能；申请时 `all` 为真表示申请现在的全部功能，不含以后新增的 */
	functions?: string[];
	all?: boolean;
	/** 会给对方站长看，最多 200 个字 */
	reason?: string;
	expires_at: string;
}

/** 一个互通的网站，以及 MofuBot 在那里的权限 */
export interface GrantSite {
	id: string;
	name: string;
	functions: GrantFunction[];
	/** `pending_until` 是本群申请的答复期限，没有待答复的申请或不确定时省略 */
	rooms?: { id: string; name: string; pending_until?: string }[];
	/** 指定时 functions 是群里有效的权限，request 是该群最近一次申请 */
	room_id?: string;
	/** 最近一次申请，没有申请过时省略 */
	request?: GrantTicket;
	/** 为什么查不到，例如对方没有开放权限 */
	problem?: string;
	can_release?: boolean;
	can_pause?: boolean;
}

export interface GrantFunction {
	name: string;
	title: string;
	description?: string;
	category?: string;
	/** 默认发起资格 */
	ask?: "room_admin" | "local_admin" | "local_user";
	revision?: string;
	/** 能否允许单次审批或额外委托，不表示已获委托 */
	approval?: boolean;
	delegation?: boolean;
	delegated?: boolean;
	/** 每次执行前都要请人确认 */
	confirm?: boolean;
	granted?: boolean;
	grant_scope?: "room" | "site";
	/** 存在单群直接授权时为真，即使同时有全站授权 */
	room_granted?: boolean;
	/** 当前范围暂停 */
	paused?: boolean;
	/** 群受全站暂停限制 */
	site_paused?: boolean;
	/** 已授权但未提供期限和长期标记时，期限未知 */
	expires_at?: string;
	permanent?: boolean;
	site_only?: boolean;
}

export interface GrantTicket {
	status: "pending" | "approved" | "rejected" | "withdrawn" | "expired";
	functions: string[];
	reason?: string;
	created_at: string;
	expires_at: string;
	/** 发起申请的人显示的名字 */
	requested_by?: string;
	/** 申请背后那件事的截止时间：此前获准会接着办，之后只对以后有效。不会接着办时省略 */
	continue_until?: string;
	/** 被拒绝后可以再次申请的时间 */
	retry_at?: string;
}

/** 有人在聊天室里点的一首歌，MofuBot 想要它的原曲来翻唱 */
export interface SongRequest {
	id: string;
	title: string;
	/** 对方说了歌手时才有 */
	artist?: string;
	/** 对方说了版本时才有，例如“抖音版” */
	version?: string;
	expires_at: string;
}

/** 网站找到的原曲 */
export interface OriginalSong {
	title: string;
	version?: string;
	/** 完整的歌，data URL，支持 mp3、wav、flac 和 ogg，最大 20 MB */
	audio: string;
}

/** MofuBot 现在使用的人设 */
export interface Profile {
	name: string;
	/** data URL 或 https 地址，人设没有头像时省略 */
	avatar?: string;
}

export interface CallResult {
	status: "ok" | "error" | "confirmation_required" | "rejected";
	content?: unknown;
	error?: { code: string; message: string };
	confirmation?: Confirmation;
}

/** 网站签发给当前用户的身份 */
export interface Identity {
	sub: string;
	name: string;
	avatar?: string;
	admin?: boolean;
	/** 留空时随机生成；自行指定可用于撤销授权 */
	jti?: string;
}

export interface VerifiedIdentity extends Identity {
	jti: string;
	iat: number;
	exp: number;
}

/** 其他聊天平台上的一个机器人，网站用户可以把那里的账号绑到自己名下 */
export interface LinkChannel {
	id: string;
	/** 例如 telegram、qq */
	kind: string;
	/** 平台给人看的名称 */
	platform: string;
	/** 在那里接待的机器人，各个平台可能不同 */
	name: string;
	/** data URL 或 https 地址 */
	avatar?: string;
	/** 现在能绑定。没有连上或不回复私聊时为 false */
	available: boolean;
	/** 这个用户在这里已经绑定的账号。handle 不含 @ */
	links: { person: string; name: string; handle?: string; created_at: string }[];
}

export interface StartLink {
	/** 与身份令牌的 sub 相同，由网站按登录状态填写，不要使用页面传来的编号 */
	user_id: string;
	/** 会在平台上显示给用户核对 */
	user_name: string;
	/** LinkChannel 的 id */
	channel: string;
}

export interface LinkStarted {
	/** 打开平台上和机器人的私聊，不支持的平台没有，这时请用户复制 text，私聊发给机器人 */
	url?: string;
	/** 只能使用一次，不要显示给其他人 */
	text: string;
	expires_at: string;
}

export interface RemoveLink {
	user_id: string;
	channel: string;
	person: string;
}
