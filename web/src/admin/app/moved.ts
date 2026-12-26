/** 0.2 之前的页面现在在哪里 */
const PAGES: Record<string, string> = {
	sites: "/channels",
	personas: "/robots",
	stickers: "/robots/stickers",
	voices: "/robots/voice",
	songs: "/robots/voice",
	models: "/skills/models",
	connections: "/skills/tools",
	plugins: "/skills/plugins",
	usage: "/system/usage",
	maintenance: "/system/care",
};
/** 原来在网站里面的栏目 */
const TABS: Record<string, (site: string) => string> = {
	chat: (site) => `/talks/rooms?site=${site}`,
	calls: (site) => `/talks/calls?site=${site}`,
	traces: (site) => `/talks/traces?site=${site}`,
	journal: (site) => `/robots/diary?site=${site}`,
	platforms: () => "/channels",
};

/** 收藏过的旧地址对应的新地址，不是旧地址时为空。更早的地址没有斜杠，例如 #sites */
export function moved(hash: string) {
	const [page = "", site, tab = ""] = hash.replace(/^#\/?/, "").split(/[/?]/);
	if (!Object.hasOwn(PAGES, page)) return;
	if (page !== "sites" || !site) return PAGES[page];
	return Object.hasOwn(TABS, tab) ? TABS[tab]?.(site) : `/channels/site/${site}${tab && `/${tab}`}`;
}
