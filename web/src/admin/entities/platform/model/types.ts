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
	abilities: { pictures: boolean; voice: boolean; groups: boolean };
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
	config: Record<string, string>;
}
export interface Platform extends PlatformAccount {
	site_id: string;
	status: { state: "off" | "connecting" | "online" | "error"; name: string; hint: string; error: string };
	/** 绑定了网站账号的人 */
	links: { person: string; name: string; owner: string; created_at: string }[];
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
