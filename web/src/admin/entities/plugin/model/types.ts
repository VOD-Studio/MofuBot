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
}
export type Values = Record<string, string | number | boolean>;

export interface PageInfo {
	id: string;
	title: string;
	locales?: Texts;
	icon?: string;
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
	manifest: Described & { version: string; config?: PluginField[] };
	settings: PluginSettings;
	state: "stopped" | "starting" | "running" | "failed";
	error?: string;
	secrets: string[];
	/** 停用后是上次启动时的 */
	capabilities: Capabilities;
}
