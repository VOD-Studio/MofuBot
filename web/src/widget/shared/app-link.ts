/** 解析 #mofubot-app= 链接或直接路径，返回规范化的应用路径；不属于当前站点时返回 null */
export function parseAppLink(href: string, origin?: string): string | null {
	const raw = href.trim();
	if (!raw) return null;
	if (raw.startsWith("/") && !raw.startsWith("//") && !raw.includes("#")) return raw;
	try {
		const base = origin ?? (typeof location !== "undefined" ? location.href : "https://local.invalid/");
		const url = new URL(raw, base);
		const expected = new URL(base).origin;
		if (url.origin !== expected) return null;
		const path = new URLSearchParams(url.hash.slice(1)).get("mofubot-app")?.trim();
		return path?.startsWith("/") && !path.startsWith("//") ? path : null;
	} catch {
		return null;
	}
}

/** 按浏览器语言从多语言映射里选最合适的一项 */
export function pickLocale(primary: string, locales?: Record<string, string>, lang?: string): string {
	if (!locales) return primary;
	const code = (lang ?? (typeof navigator !== "undefined" ? navigator.language : "")).toLowerCase();
	if (!code) return primary;
	return locales[code] || locales[code.split("-")[0] ?? ""] || primary;
}
