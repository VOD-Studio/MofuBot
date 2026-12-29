import { roomsOf } from "#admin/entities/audience/model/audience.ts";
import type { Plugin } from "#admin/entities/plugin/model/types.ts";

/** 一个渠道。platform 是平台账号的编号，网站自己没有 */
export interface Where {
	site: string;
	platform?: string;
	kind?: string;
}

/** 插件是否支持目标渠道 */
export function supportsChannel(channels?: string[], where?: Where) {
	if (!channels || channels.length === 0 || channels.includes("*")) return true;
	const current = where?.platform ? (where.kind ?? "platform") : "site";
	if (channels.includes(current)) return true;
	if (current === "site" && channels.includes("web")) return true;
	if (current === "platform" && channels.some((c) => c !== "site" && c !== "web")) return true;
	return false;
}

/** 插件自己的使用范围包不包括这个渠道，不包括的在这里打开也用不了 */
export function usable({ settings, manifest }: Plugin, where: Where) {
	if (!supportsChannel(manifest.channels, where)) return false;
	const { site, platform } = where;
	if (!settings.enabled || (settings.sites.length > 0 && !settings.sites.includes(site))) return false;
	if (!platform) return true;
	return roomsOf(settings) === "some"
		? settings.rooms?.some((room) => room.startsWith(`${site}/platform:${platform}:`))
		: roomsOf(settings) === "on";
}
