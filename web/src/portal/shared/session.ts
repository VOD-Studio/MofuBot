import { Unauthorized } from "#admin/shared/api/client.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { hostAt } from "#admin/shared/tree/host.ts";
import { telegramLaunch } from "./telegram.ts";

const TOKEN = "mofubot:app-token";
const HOME = "mofubot:app-home";

/** 会话只在当前标签页内保存。Telegram Web 的 iframe 可能用不了 storage。 */
let temporary = "";
export const token = {
	get: () => {
		try {
			return sessionStorage.getItem(TOKEN) ?? "";
		} catch {
			return temporary;
		}
	},
	set: (value: string) => {
		temporary = value;
		try {
			if (value) sessionStorage.setItem(TOKEN, value);
			else sessionStorage.removeItem(TOKEN);
		} catch {
			// 禁用 storage 时，会话只留在当前页面。
		}
	},
};

/** 从哪个网站来的。会话过期后靠它说明回哪里登录 */
export interface Home {
	name: string;
	url: string;
}
export const home = {
	get(): Home | undefined {
		try {
			return JSON.parse(localStorage.getItem(HOME) ?? "null") ?? undefined;
		} catch {
			return undefined;
		}
	},
	set: (value: Home) => {
		try {
			localStorage.setItem(HOME, JSON.stringify(value));
		} catch {
			// 回站点的记录不是使用应用的前提。
		}
	},
};

/** 用一次性登录码换会话 */
export async function exchange(code: string, signal: AbortSignal): Promise<string> {
	const response = await fetch("../v1/app/session", {
		signal,
		method: "POST",
		headers: { "content-type": "application/json" },
		body: JSON.stringify({ code }),
	});
	const data = await response.json().catch(() => null);
	if (!response.ok) throw new Error(served(data?.error?.message ?? String(response.status)));
	return data.token;
}

export type Audience = "user" | "site" | "room";
export const headers = (audience: Audience, room?: string) => ({
	authorization: `Bearer ${token.get()}`,
	"x-mofubot-audience": audience,
	...(room ? { "x-mofubot-room": encodeURIComponent(room) } : {}),
});
export function hostOf(audience: Audience, room?: string) {
	const host = hostAt(
		"../v1",
		"app",
		() => headers(audience, room),
		(e) => (e.status === 401 ? new Unauthorized(e.message) : e),
	);
	if (!telegramLaunch() || window.parent === window) return host;
	const open = host.open;
	host.open = async (...args) => {
		const opened = await open(...args);
		if (opened.app) {
			const src = new URL(opened.app.src);
			src.searchParams.set("telegram", "1");
			opened.app.src = src.href;
		}
		return opened;
	};
	return host;
}
