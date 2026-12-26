import type { Audience } from "#admin/entities/audience/model/audience.ts";

export interface PluginField {
	key: string;
	label: string;
	type: "text" | "secret" | "number" | "boolean" | "select";
	help?: string;
	required?: boolean;
	default?: string | number | boolean;
	options?: string[];
}
export interface PluginSettings extends Audience {
	enabled: boolean;
	config: Record<string, string | number | boolean>;
}
/** 市场里的一个插件 */
export interface Offer {
	/** 目录地址，自带的插件为 bundled */
	source: string;
	id: string;
	name: string;
	version: string;
	description: string;
	author: string;
	homepage: string;
	/** 已安装的版本，没有安装时为空 */
	installed: string;
	/** 已安装的那份的来源，不知道时为空 */
	installed_from: string;
}
export interface Market {
	sources: { url: string; error: string }[];
	plugins: Offer[];
}
export interface Plugin {
	/** bundled、upload 或目录地址，不知道时为空 */
	source: string;
	manifest: {
		id: string;
		name: string;
		version: string;
		description?: string;
		author?: string;
		homepage?: string;
		config?: PluginField[];
	};
	settings: PluginSettings;
	state: "stopped" | "starting" | "running" | "failed";
	error?: string;
	secrets: string[];
	capabilities: {
		tools?: { name: string; title: string; description: string; read_only?: boolean; own_data?: boolean; admin?: boolean }[];
		commands?: { name: string; description: string; admin?: boolean }[];
		hooks?: string[];
		models?: { id: string; label: string }[];
	};
}
