/** 一种可以接入的聊天平台 */
export interface PlatformKind {
	id: string;
	label: string;
	/** 几个字的说明，列出平台时使用 */
	brief: string;
	help: string;
	/** 接入前在平台上要做的事 */
	steps: string[];
	fields: { id: string; label: string; help: string; secret: boolean; optional: boolean }[];
	/** 用手机扫码接入，不需要填写 */
	scan: boolean;
	/** 由 MofuBot 生成密钥 */
	key: boolean;
	abilities: { pictures: boolean; voice: boolean; files: boolean; groups: boolean; buttons: boolean };
}
export interface PlatformAccount {
	id: string;
	kind: string;
	/** 由谁接待，为空时跟着网站 */
	persona_id: string;
	name: string;
	enabled: boolean;
	direct: "all" | "linked" | "none";
	groups: boolean;
	/** 收集这里的表情 */
	stickers: boolean;
	/** 记住在这里聊过的事 */
	remember: boolean;
	/** 每人每天最多回应的消息数和画的图数，0 表示不限 */
	day_messages: number;
	day_pictures: number;
	/** 那边的名字、头像和简介跟着机器人。空表示刚接入，还没有决定 */
	profile: "on" | "off" | "";
	/** 不放进命令菜单的命令 */
	hidden: string[];
	config: Record<string, string>;
}
export interface Platform extends PlatformAccount {
	site_id: string;
	/** Telegram 的紧急开关、告警单独更新，不随账号草稿保存。 */
	paused?: boolean;
	alerts?: {
		kind: string;
		method: string;
		status: number;
		detail: string;
		at: string;
		hits: number;
		seen: boolean;
	}[];
	status: {
		state: "off" | "connecting" | "online" | "error";
		name: string;
		hint: string;
		error: string;
		/** 平台上现在的资料，只有 Telegram 有 */
		bot?: Bot;
	};
	/** 绑定了网站账号的人。handle 是平台上的用户名，owner_name 是网站上的名字，旧的绑定都没有 */
	links: { person: string; name: string; handle: string; owner: string; owner_name: string; created_at: string }[];
	/** 由另一个机器人代建，令牌可以自动更换 */
	managed: boolean;
}
export interface Bot {
	username: string;
	name: string;
	about: string;
	avatar: string;
	/** 群里的话都看得到 */
	reads_all: boolean;
	/** 自己在 BotFather 写过菜单 */
	own_menu: boolean;
	/** 资料没有换成功的原因 */
	problem: string;
}
/** 可以放进输入框旁菜单的命令 */
export interface MenuCommand {
	name: string;
	description: string;
	locales?: Record<string, string>;
	source?: string;
}
/** 代建机器人的进展，other 表示建好的用户名和填的不一样 */
export interface Birth {
	id: string;
	state: "waiting" | "other" | "done" | "expired";
	link?: string;
	other?: string;
	error?: string;
	platform?: Platform;
}
export interface Platforms {
	kinds: PlatformKind[];
	platforms: Platform[];
}
/** 扫码接入的进展，code 表示要输入手机上显示的数字 */
export interface Scan {
	id: string;
	image?: string;
	state: "waiting" | "scanned" | "code" | "done" | "expired";
	/** 接上以后才有 */
	platform?: Platform;
}
