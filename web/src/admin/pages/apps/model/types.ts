import type { PluginField, Values } from "#admin/entities/plugin/model/types.ts";

/** 插件给出的页面，各项的含义见 sdk/plugin 的 Page */
export interface PageContent {
	sections: Section[];
	refresh?: number;
	notice?: string;
}
export interface Section {
	wide?: boolean;
	image?: string;
	title?: string;
	text?: string;
	stats?: { value: string; label: string }[];
	progress?: { value: number; start?: string; end?: string };
	numbered?: boolean;
	items?: { title: string; text?: string; tag?: { text: string; tone?: string }; buttons?: PageButton[] }[];
	fields?: PluginField[];
	buttons?: PageButton[];
}
export interface PageButton {
	action: string;
	value?: string;
	label: string;
	primary?: boolean;
	icon?: string;
	confirm?: string;
}
/** 点了一个按钮，fields 是同一块里填写的内容 */
export type Act = (button: PageButton, fields?: Values) => Promise<unknown>;
