import type { Audience } from "#admin/entities/audience/model/audience.ts";

type Texts = Record<string, string>;
export interface PluginField {
	key: string;
	label: string;
	type: "text" | "secret" | "number" | "boolean" | "select";
	help?: string;
	/** 显示在外面的提醒，help 收在“?”里 */
	note?: string;
	locales?: Record<string, { label?: string; help?: string; note?: string }>;
	required?: boolean;
	default?: string | number | boolean;
	options?: string[];
}
export interface PluginSettings extends Audience {
	enabled: boolean;
	auto_update: boolean;
	/** 测试版也列出来，也自动更新 */
	beta: boolean;
	config: Values;
	/** 给了哪些可选的权限 */
	granted?: string[];
}
export type Values = Record<string, string | number | boolean>;

export interface PageInfo {
	id: string;
	title: string;
	locales?: Texts;
	icon?: string;
}
export type Place = "settings" | "app" | "overview.card" | "robot.tab" | "chat.toolbar" | "message.menu";
/** 插件的一个界面，at 是出现在哪里，audience 是给谁看 */
export interface UIInfo {
	id: string;
	at: Place;
	audience: "admin" | "user" | "site" | "room";
	/** app 是插件自己写的网页，没有时由组件树拼成 */
	view?: "tree" | "app";
	title: string;
	locales?: Texts;
	icon?: string;
}
/** 申请的一项权限，reason 是插件自己说的为什么要 */
export interface Permission {
	id: string;
	reason?: string;
	locales?: Texts;
	optional?: boolean;
}
export interface Preview {
	src: string;
	title: string;
	locales?: Texts;
	phone?: boolean;
}
export interface Capabilities {
	tools?: {
		name: string;
		title: string;
		locales?: Texts;
		description: string;
		read_only?: boolean;
		own_data?: boolean;
		admin?: boolean;
	}[];
	commands?: { name: string; description: string; locales?: Texts; admin?: boolean }[];
	hooks?: string[];
	models?: { id: string; label: string }[];
	events?: string[];
	services?: { name: string; description?: string }[];
}
/** 名称和说明以英文为准，其他语言在 locales 里 */
export interface Described {
	id: string;
	name: string;
	description?: string;
	locales?: Record<string, { name?: string; description?: string }>;
	icon?: string;
	author?: string;
	homepage?: string;
	/** 会联系的域名，空的是不联网，没有这一项是没有说明 */
	network?: string[];
	pages?: PageInfo[];
	ui?: UIInfo[];
	previews?: Preview[];
	/** 没有这一项的是在有权限说明之前写的 */
	permissions?: Permission[];
	/** 支持的渠道列表，如 site、telegram、qq 等，缺省或包含 "*" 表示全渠道通用 */
	channels?: string[];
}
export interface Manifest extends Described {
	version: string;
	min_mofubot?: string;
	config?: PluginField[];
}
export interface Release {
	version: string;
	min_mofubot?: string;
	notes?: string;
	notes_locales?: Texts;
	date?: string;
	beta?: boolean;
	/** 现在的 MofuBot 太旧，装不了 */
	blocked?: boolean;
	size?: number;
}
/** 市场里的一个插件，version 是不挑版本时装的那一版 */
export interface Offer extends Described, Release {
	/** 目录地址，自带的插件为 bundled */
	source: string;
	capabilities: Capabilities;
	/** 从新到旧 */
	versions: Release[];
	/** 已安装的版本，没有安装时为空 */
	installed: string;
	/** 已安装的那份的来源，不知道时为空 */
	installed_from: string;
	/** 已安装的那份可以更新到的版本 */
	update: string;
}
export interface Market {
	sources: { url: string; error: string }[];
	plugins: Offer[];
}
export interface Plugin {
	/** bundled、upload 或目录地址，不知道时为空 */
	source: string;
	manifest: Manifest;
	settings: PluginSettings;
	state: "stopped" | "starting" | "running" | "failed";
	error?: string;
	secrets: string[];
	/** 停用后是上次启动时的 */
	capabilities: Capabilities;
	/** 新版没有启动成功，已经换回来了 */
	setback?: { version: string; reason: string; at: number };
}
/** 插件带来的界面怎么摆，每一项写成“插件/界面” */
export interface Shelf {
	order: string[];
	pinned: string[];
	hidden: string[];
	/** 加到概览里的小组件 */
	cards: string[];
	/** 不给用户打开的 */
	closed: string[];
}
export const SHELF = "plugin-shelf";
/** 一个安装包装上以后会怎样 */
export interface Package {
	manifest: Manifest;
	capabilities: Capabilities;
	size: number;
	installed?: Manifest;
	/** 装着的来自别处，换掉会清空配置 */
	foreign?: boolean;
	/** 要这个版本以上的 MofuBot */
	needs?: string;
	/** 装上时要整理多少条记录 */
	migrate?: number;
	/** 读不了现在的数据，backup 是可以换回的那份的时间，lost 是之后多出来的记录 */
	unreadable?: boolean;
	backup?: number;
	lost?: number;
}
