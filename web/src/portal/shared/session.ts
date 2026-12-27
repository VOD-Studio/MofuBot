import { Unauthorized } from "#admin/shared/api/client.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { hostAt } from "#admin/shared/tree/host.ts";

const TOKEN = "mofubot:app-token";
const HOME = "mofubot:app-home";

/** 会话只在当前标签页内保存 */
export const token = {
	get: () => sessionStorage.getItem(TOKEN) ?? "",
	set: (value: string) => (value ? sessionStorage.setItem(TOKEN, value) : sessionStorage.removeItem(TOKEN)),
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
	set: (value: Home) => localStorage.setItem(HOME, JSON.stringify(value)),
};

/** 用一次性登录码换会话 */
export async function exchange(code: string) {
	token.set("");
	const response = await fetch("../v1/app/session", {
		method: "POST",
		headers: { "content-type": "application/json" },
		body: JSON.stringify({ code }),
	});
	const data = await response.json().catch(() => null);
	if (!response.ok) throw new Error(served(data?.error?.message ?? String(response.status)));
	token.set(data.token);
}

export type Audience = "user" | "site" | "room";
export const headers = (audience: Audience, room?: string) => ({
	authorization: `Bearer ${token.get()}`,
	"x-mofubot-audience": audience,
	...(room ? { "x-mofubot-room": encodeURIComponent(room) } : {}),
});
export const hostOf = (audience: Audience, room?: string) =>
	hostAt(
		"../v1",
		"app",
		() => headers(audience, room),
		(e) => (e.status === 401 ? new Unauthorized(e.message) : e),
	);
