import { LANGUAGES, type Language } from "#admin/shared/i18n/i18n.ts";
import { type IconName, iconNamed } from "#admin/shared/ui/icon.tsx";
import type { Described, Plugin, PluginField } from "../model/types.ts";

/** 插件用的语言代码，zh-CN 写作 zh */
export const codeOf = (language: Language) => language.slice(0, 2);

/** 插件自己写的一句话，没有这种语言时用英文 */
export const said = (language: Language, text = "", locales?: Record<string, string>) => locales?.[codeOf(language)] || text;

/** 这种语言里另有的名称，和英文名一样时为空 */
export function named({ name, locales }: Described, language: Language) {
	const own = locales?.[codeOf(language)]?.name ?? "";
	return own === name ? "" : own;
}

/** 说明。名称处处用英文，这种语言另有名称时写在说明前面 */
export function about(plugin: Described, language: Language) {
	const own = named(plugin, language);
	const text = plugin.locales?.[codeOf(language)]?.description || plugin.description || "";
	return own && text ? `${own}：${text}` : own || text;
}

/** 说明写了哪些语言，例如 EN、中、あ。没有写 locales 的不知道 */
export function spoken({ locales }: Described) {
	if (!locales) return "";
	const known = LANGUAGES.filter(({ value }) => value !== "en" && codeOf(value) in locales);
	const others = Object.keys(locales).filter((code) => code !== "en" && !LANGUAGES.some(({ value }) => codeOf(value) === code));
	return ["EN", ...known.map(({ short }) => short), ...others.map((code) => code.toUpperCase())].join("、");
}

/** 换成这种语言的配置项 */
export const localField = ({ locales, ...field }: PluginField, language: Language): PluginField => ({
	...field,
	...Object.fromEntries(Object.entries(locales?.[codeOf(language)] ?? {}).filter(([, text]) => text)),
});

export interface PluginPageLink {
	plugin: string;
	page: string;
	title: string;
	icon: IconName;
}
/** 启用的插件带来的页面 */
export const pagesOf = (plugins: Plugin[], language: Language): PluginPageLink[] =>
	plugins
		.filter((p) => p.settings.enabled)
		.flatMap(({ manifest }) =>
			(manifest.pages ?? []).map((page) => ({
				plugin: manifest.id,
				page: page.id,
				title: said(language, page.title, page.locales),
				icon: iconNamed(page.icon) ?? iconNamed(manifest.icon) ?? "plugin",
			})),
		);
