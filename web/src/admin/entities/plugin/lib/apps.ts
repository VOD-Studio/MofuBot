import type { Language } from "#admin/shared/i18n/i18n.ts";
import type { IconName } from "#admin/shared/ui/icon.tsx";
import type { Place, Plugin, Shelf, UIInfo } from "../model/types.ts";
import { about, iconOf, titled } from "./text.ts";

/** 插件带来的一个界面，key 是它在 Shelf 里的写法 */
export interface Surface {
	key: string;
	plugin: Plugin;
	/** 界面的编号，旧写法的页面是页面的编号 */
	id: string;
	/** 旧写法的页面，只能由几个固定的区块组成 */
	page: boolean;
	title: string;
	/** 插件的说明 */
	about: string;
	icon: IconName;
	at: Place;
	audience: UIInfo["audience"];
	view: UIInfo["view"];
}

/** 启用的插件带来的界面，旧写法的页面也算给管理员的应用。others 时列出给管理员以外的人看的 */
export function surfaces(plugins: Plugin[], language: Language, others = false): Surface[] {
	return plugins
		.filter((p) => p.settings.enabled)
		.flatMap((plugin) => {
			const { manifest } = plugin;
			const common = { plugin, about: about(manifest, language) };
			return [
				...(manifest.ui ?? [])
					.filter((u) => (u.audience !== "admin") === others)
					.map((u) => ({
						...common,
						key: `${manifest.id}/${u.id}`,
						id: u.id,
						page: false,
						title: titled(u, language),
						icon: iconOf(manifest, u.icon),
						at: u.at,
						audience: u.audience,
						view: u.view,
					})),
				...(others ? [] : (manifest.pages ?? [])).map((page) => ({
					...common,
					key: `${manifest.id}/pages/${page.id}`,
					id: page.id,
					page: true,
					title: titled(page, language),
					icon: iconOf(manifest, page.icon),
					at: "app" as const,
					audience: "admin" as const,
					view: undefined,
				})),
			];
		});
}

/** 按管理员排的次序，没有排过的在后面 */
export function arranged(list: Surface[], order: string[]): Surface[] {
	const at = (key: string) => {
		const i = order.indexOf(key);
		return i < 0 ? order.length : i;
	};
	return list.toSorted((a, b) => at(a.key) - at(b.key));
}

/** 后台里的应用 */
export const appsOf = (plugins: Plugin[], shelf: Shelf, language: Language) =>
	arranged(
		surfaces(plugins, language).filter((s) => s.at === "app"),
		shelf.order,
	);

export const EMPTY: Shelf = { order: [], pinned: [], hidden: [], cards: [], closed: [] };

/** 加上或去掉一项 */
export const toggled = (list: string[], key: string, on = !list.includes(key)) =>
	on ? [...list.filter((k) => k !== key), key] : list.filter((k) => k !== key);

/** 往前挪一位，次序里原来没有的先按现在的样子写进去 */
export function raised(shown: string[], key: string) {
	const i = shown.indexOf(key);
	return i > 0 ? shown.toSpliced(i, 1).toSpliced(i - 1, 0, key) : shown;
}
