import { useCallback, useEffect, useState } from "react";
import { Unauthorized } from "#admin/shared/api/client.ts";
import { type Language, served, useLanguage } from "#admin/shared/i18n/i18n.ts";
import { embedded } from "./location.ts";
import { type Audience, headers, home } from "./session.ts";

/** 能打开的一个应用 */
export interface App {
	plugin: string;
	name: string;
	id: string;
	audience: Audience;
	view?: "tree" | "app";
	title: string;
	locales?: Record<string, string>;
	icon?: string;
}

/** 谁在看、哪个机器人、还能打开哪些 */
export interface Me {
	user: { name: string };
	robot: { name: string; avatar: string };
	site: { id: string; name: string; url: string; origins?: string[] };
	room?: { id: string; name: string; manage: boolean };
	/** 离开时回到的页面 */
	back: string;
	apps: App[];
}

/** 根据已验签的站点来源列表确定嵌入模式下安全通信的宿主 origin */
export function embedOriginOf(me: Me): string | null {
	const origins = me.site.origins ?? [];
	if (origins.length === 0) return null;
	if (me.back) {
		try {
			const backOrigin = new URL(me.back).origin;
			if (origins.includes(backOrigin)) return backOrigin;
		} catch {
			// 回落到登记的第一个来源
		}
	}
	return origins[0] ?? null;
}

/** 插件用的语言代码，zh-CN 写作 zh */
export const codeOf = (language: Language) => language.slice(0, 2);
export const useTitle = (app?: App) => {
	const lang = codeOf(useLanguage());
	return app ? app.locales?.[lang] || app.title : "";
};

async function read(room?: string): Promise<Me> {
	const response = await fetch("../v1/app/me", { headers: headers(room ? "room" : "user", room) });
	const data = await response.json().catch(() => null);
	if (response.ok) return data;
	const text = served(data?.error?.message ?? String(response.status));
	throw response.status === 401 ? new Unauthorized(text) : new Error(text);
}

export function useMe(room?: string) {
	const [found, setFound] = useState<{ room?: string; me?: Me; failure?: Error }>();
	const load = useCallback(async () => {
		try {
			const me = await read(room);
			const wantSite = embedded() ? new URLSearchParams(location.search).get("site") : null;
			if (me.site.url && (!wantSite || me.site.id === wantSite)) {
				home.set({ name: me.site.name, url: me.site.url });
			}
			setFound({ room, me });
		} catch (failure) {
			setFound({ room, failure: failure instanceof Error ? failure : new Error(String(failure)) });
		}
	}, [room]);
	useEffect(() => void load(), [load]);
	// 换了聊天室，原来的不能接着用
	return { ...(found && found.room === room ? found : {}), load };
}
