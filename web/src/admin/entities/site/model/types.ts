import type { Theme } from "#common/theme.ts";

export interface Site {
	id: string;
	name: string;
	enabled: boolean;
	online: boolean;
	documents: number;
	functions: number;
	hello: {
		name: string;
		url: string;
		origins: string[] | null;
		/** 能替机器人向互通的网站申请权限 */
		grants?: boolean;
		/** 绑定其他平台账号的页面 */
		link_url?: string;
	};
}
/** 网站自己登记的名称优先，还没连接过时用后台填的 */
export const siteName = (site: Site) => site.hello.name || site.name;
export interface Settings {
	trace: boolean;
	persona_id: string;
	follow_persona: boolean;
	process: "off" | "steps" | "full";
	stream: boolean;
	/** 聊天室的回答后面写明模型和用量 */
	usage: boolean;
	timezone: string;
	widget: { enabled: boolean; color: string; position: "left" | "right"; theme: EditableTheme };
	limits: { guest_messages: number; user_messages: number; tokens: number; pictures: number; voices: number; songs: number };
	disabled_functions: string[];
	guests_allowed: boolean;
	retention_days: number;
	memory: boolean;
	chat: ChatSettings;
	journal: JournalSettings;
	/** 改写过的场景说明，空字符串使用内置的 */
	prompts: Record<string, string>;
}
/** css 是站长写的原文，style 由它展开 */
export type EditableTheme = Theme & { css: string };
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
	/** 只有网站管理员能叫它做网站随消息提供的事 */
	admins_only: boolean;
	/** 按群所属站点覆盖；未设置的站点沿用 admins_only */
	peer_admins_only?: Record<string, boolean>;
	/** 角色睡觉等软沉默期间不理会群里普通用户的 @ 提及 */
	sleep_dnd?: boolean;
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
	cadence: {
		min_interval_minutes: number;
		quiet_hours: { from: string; to: string; timezone: string } | null;
	};
	paused_until: string;
	active_at: string;
	/** 最近一句话，私聊里没有 */
	last: string;
}
