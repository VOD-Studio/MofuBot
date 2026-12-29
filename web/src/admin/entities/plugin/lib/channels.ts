/** 渠道标识对应的显示名称，写进对象里以便换语言时即时生效 */
const NAMES: Record<string, string> = {
	site: "网站",
	web: "网站",
	telegram: "Telegram",
	qq: "QQ",
	weixin: "微信",
	api: "对外接口",
};

/** 去掉空白、统一小写并合并别名（web 等同于 site）。为空或含 "*" 时返回空数组，表示不限渠道 */
export function restrictedChannels(channels?: string[]): string[] {
	if (!channels || channels.length === 0) return [];
	const out: string[] = [];
	for (const raw of channels) {
		const normalized = raw.trim().toLowerCase();
		if (!normalized) continue;
		if (normalized === "*") return [];
		const canonical = normalized === "web" ? "site" : normalized;
		if (!out.includes(canonical)) out.push(canonical);
	}
	return out;
}

/** 单个渠道的显示名称 */
export function channelName(id: string): string {
	const key = id.trim().toLowerCase();
	return NAMES[key] ?? id;
}

/** 限制的渠道名称列表，不限渠道时返回空字符串 */
export function channelList(channels?: string[]): string {
	const list = restrictedChannels(channels);
	return list.length > 0 ? list.map(channelName).join("、") : "";
}

/** 短标签文字，例如“仅限 Telegram”，不限渠道时返回空字符串 */
export function channelTag(channels?: string[]): string {
	const list = channelList(channels);
	return list ? `仅限 ${list}` : "";
}

/**
 * 检查插件声明的 channels 是否支持目标渠道种类。
 * kind 为 "site"/"web" 表示网站，具体平台名（如 "telegram"）表示该平台，"platform" 表示未知类型的外部平台。
 */
export function supportsChannelKind(channels?: string[], kind = "site"): boolean {
	const list = restrictedChannels(channels);
	if (list.length === 0) return true;
	const current = kind.trim().toLowerCase();
	if (!current) return true;
	if (current === "site" || current === "web") return list.includes("site");
	if (current === "platform") return list.some((c) => c !== "site");
	return list.includes(current);
}

/** 插件是否支持网站渠道 */
export const supportsSite = (channels?: string[]) => supportsChannelKind(channels, "site");

/** 从聊天室 ID 判断它属于哪种渠道。平台聊天室形如 platform:<account>:<room> */
export function roomChannel(roomId: string, platforms?: { id: string; kind: string }[]): string {
	if (!roomId.startsWith("platform:")) return "site";
	const account = roomId.slice("platform:".length).split(":", 1)[0] ?? "";
	return platforms?.find((p) => p.id === account)?.kind || "platform";
}

/** 当前是否至少接入了一个匹配插件渠道限制的地方 */
export function hasMatchingChannel(channels: string[] | undefined, sitesCount: number, platforms: { kind: string }[]): boolean {
	const list = restrictedChannels(channels);
	if (list.length === 0) return true;
	if (list.includes("site") && sitesCount > 0) return true;
	return platforms.some((p) => supportsChannelKind(list, p.kind));
}
