import { useSyncExternalStore } from "react";
import { follow } from "#admin/shared/tree/route.ts";
import type { Route } from "#admin/shared/tree/types.ts";

/** 地址里 # 之后的部分：/插件/界面[~聊天室]/应用里的路径?参数，与 internal/portal 的 Path 一致 */
export interface Spot {
	plugin: string;
	ui: string;
	room?: string;
	route: Route;
}

/** 读不懂时为空 */
export function spotOf(hash: string): Spot | undefined {
	const { path, query } = follow(hash.replace(/^#/, "") || "/");
	const [, plugin, id, ...rest] = path.split("/");
	if (!plugin || !id) return;
	// 编号里也可能有 ~，界面的名字里不会有
	const [ui = "", ...room] = id.split("~");
	try {
		return {
			plugin,
			ui,
			room: decodeURIComponent(room.join("~")) || undefined,
			route: { path: decodeURIComponent(`/${rest.join("/")}`), query },
		};
	} catch {
		return;
	}
}

export function hashOf({ plugin, ui, room, route }: Spot) {
	const query = new URLSearchParams(route.query).toString();
	const at = `/${plugin}/${ui}${room ? `~${encodeURIComponent(room)}` : ""}`;
	// 浏览器会自己给中文编码，先编好，读回来才和写进去的一样
	const inside = route.path.split("/").map(encodeURIComponent).join("/");
	return `#${at}${inside === "/" ? "" : inside}${query && `?${query}`}`;
}

const CHANGED = "mofubot:moved";
/** 在这个页面里往前走了几步，返回时先回到走过的地方 */
const depth = () => (history.state?.depth as number | undefined) ?? 0;
export const wandered = () => depth() > 0;

export function go(spot: Spot, replace = false) {
	const to = hashOf(spot);
	if (replace) history.replaceState({ depth: depth() }, "", to);
	else history.pushState({ depth: depth() + 1 }, "", to);
	dispatchEvent(new Event(CHANGED));
}

export const useHash = () =>
	useSyncExternalStore(
		(changed) => {
			for (const event of ["hashchange", "popstate", CHANGED]) addEventListener(event, changed);
			return () => {
				for (const event of ["hashchange", "popstate", CHANGED]) removeEventListener(event, changed);
			};
		},
		() => location.hash,
	);

/** 地址里的一次性登录码和登录后要去的地方 */
export function arrival(hash: string) {
	const fragment = hash.replace(/^#/, "");
	if (fragment.startsWith("/")) return;
	// Telegram 会在片段里加入自己的启动参数；只认宿主的登录码和路由。
	const params = new URLSearchParams(fragment.replace(/[?#]/g, "&"));
	const codes = params.getAll("login");
	if (codes.length !== 1 || !codes[0]) return;
	return { code: codes[0], to: params.get("to") ?? "/" };
}

/** 回到网站的地址，那里的聊天窗口看到标记会登录后再打开这个应用 */
export const returning = (site: string, hash: string) =>
	`${site.replace(/#.*$/, "")}#mofubot-app=${encodeURIComponent(hash.replace(/^#/, ""))}`;

/** 当前是不是被宿主页面通过弹窗或内嵌方式打开 */
export const embedded = () => new URLSearchParams(location.search).get("embed") === "1";

/** 宿主通过地址指定的初始明暗主题 */
export const initialTheme = () => {
	const value = new URLSearchParams(location.search).get("theme");
	return value === "light" || value === "dark" ? value : "";
};
