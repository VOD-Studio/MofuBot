export interface Site {
	id: string;
	name: string;
	enabled: boolean;
	online: boolean;
	documents: number;
	functions: number;
	hello: { name: string; url: string; origins: string[] | null };
}
/** 网站自己登记的名称优先，还没连接过时用后台填的 */
export const siteName = (site: Site) => site.hello.name || site.name;
export interface Settings {
	trace: boolean;
	persona_id: string;
	follow_persona: boolean;
	process: "off" | "steps" | "full";
	stream: boolean;
	timezone: string;
	widget: { enabled: boolean; color: string; position: string };
	limits: { guest_messages: number; user_messages: number; tokens: number; pictures: number; voices: number; songs: number };
	disabled_functions: string[];
	/** 站长授权过的功能只听管理员的 */
	grant_admin_only: boolean;
	guests_allowed: boolean;
	retention_days: number;
	memory: boolean;
	chat: ChatSettings;
	journal: JournalSettings;
	/** 改写过的场景说明，空字符串使用内置的 */
	prompts: Record<string, string>;
}
export interface SiteFunction {
	name: string;
	title: string;
	description: string;
	group?: string;
	risk: "read" | "write" | "confirm";
	target?: string;
	public?: boolean;
	admin?: boolean;
	/** 要站长在网站上同意之后才能用 */
	grant?: boolean;
}
/** 站长现在授权的功能，以及最近一次申请 */
export interface Grants {
	all: boolean;
	functions: string[];
	request: { all?: boolean; functions?: string[]; reason?: string; requested_at: string; answered_at?: string } | null;
}
export interface JournalSettings {
	diary: boolean;
	diary_time: string;
	diary_function: string;
	moments: number;
	moment_function: string;
}
export interface ChatSettings {
	enabled: boolean;
	frequency: number;
	periods: { from: string; to: string; factor: number }[];
	blocked_words: string[];
	split: boolean;
	typing: boolean;
	typo_chance: number;
	learned: "off" | "approved" | "all";
	share_learned: boolean;
	learn_exclude: string[];
}
export interface ChatRoom {
	id: string;
	name: string;
	direct: boolean;
	/** 网站以外的平台名称，在网站上时为空 */
	platform: string;
	listen: boolean;
	learn: boolean;
	remember: boolean;
	/** 相同的群互通，空表示不互通 */
	circle: string;
	/** 网站或 MofuBot 更新后把更新日志发到这个群 */
	announce: boolean;
	frequency: number | null;
	paused_until: string;
	active_at: string;
	/** 最近一句话，私聊里没有 */
	last: string;
}
