import { roomsOf } from "#admin/entities/audience/model/audience.ts";
import type { Plugin } from "#admin/entities/plugin/model/types.ts";

/** 一个渠道。platform 是平台账号的编号，网站自己没有 */
export interface Where {
	site: string;
	platform?: string;
}

/** 插件自己的使用范围包不包括这个渠道，不包括的在这里打开也用不了 */
export function usable({ settings }: Plugin, { site, platform }: Where) {
	if (!settings.enabled || (settings.sites.length > 0 && !settings.sites.includes(site))) return false;
	if (!platform) return true;
	return roomsOf(settings) === "some"
		? settings.rooms?.some((room) => room.startsWith(`${site}/platform:${platform}:`))
		: roomsOf(settings) === "on";
}
