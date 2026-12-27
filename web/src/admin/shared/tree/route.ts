import type { NavItem, Route } from "./types.ts";

/** 写进页面地址的样子 */
export interface RouteSearch {
	at?: string;
	q?: Record<string, string>;
}

/** 从页面地址读出界面里的位置，不认识的不要 */
export function searchOf(search: Record<string, unknown>): RouteSearch {
	const out: RouteSearch = {};
	if (typeof search.at === "string" && search.at.startsWith("/") && search.at !== "/") out.at = search.at;
	if (typeof search.q === "object" && search.q !== null) {
		const q = Object.fromEntries(Object.entries(search.q).filter(([, v]) => typeof v === "string" && v)) as Record<
			string,
			string
		>;
		if (Object.keys(q).length > 0) out.q = q;
	}
	return out;
}
export const routeOf = ({ at = "/", q = {} }: RouteSearch): Route => ({ path: at, query: q });

/** 换到另一个路径，可以带上参数，例如 /show/42?tab=note */
export function follow(to: string): Route {
	const [path = "/", query = ""] = to.split("?", 2);
	return { path: path || "/", query: Object.fromEntries(new URLSearchParams(query)) };
}

/** 改几个参数，空的去掉。drop 是要一起去掉的，例如换了筛选就从第一页看起 */
export function amended(route: Route, set: Record<string, string>, drop: string[] = []): Route {
	const query = { ...route.query, ...Object.fromEntries(drop.map((key) => [key, ""])), ...set };
	return { path: route.path, query: Object.fromEntries(Object.entries(query).filter(([, v]) => v !== "")) };
}

/** 参数的先后不影响是不是同一个位置 */
export const keyOf = ({ path, query = {} }: Route) =>
	`${path}?${new URLSearchParams(Object.entries(query).toSorted(([a], [b]) => (a < b ? -1 : 1)))}`;

const pathOf = (item: NavItem) => follow(item.to).path;
/** 现在在哪一部分。路径在它下面就算，几个都符合时取最长的 */
export function partOf(nav: NavItem[] = [], path: string): NavItem | undefined {
	const under = nav.filter((n) => pathOf(n) === path || path.startsWith(`${pathOf(n).replace(/\/$/, "")}/`));
	return under.toSorted((a, b) => pathOf(b).length - pathOf(a).length)[0];
}
