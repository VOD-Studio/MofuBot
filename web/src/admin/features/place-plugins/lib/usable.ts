import { roomsOf } from "#admin/entities/audience/model/audience.ts";
import { supportsChannelKind } from "#admin/entities/plugin/lib/channels.ts";
import type { Plugin } from "#admin/entities/plugin/model/types.ts";

/** 一个渠道。platform 是平台账号的编号，网站自己没有 */
export interface Where {
	site: string;
	platform?: string;
	kind?: string;
}

const channelOf = (where?: Where) => (where?.platform ? (where.kind ?? "platform") : "site");

/** 插件是否支持目标渠道 */
export function supportsChannel(channels?: string[], where?: Where) {
	return supportsChannelKind(channels, channelOf(where));
}

/** 插件自己的使用范围包不包括这个渠道（不考虑渠道类型声明） */
function inScope({ settings }: Plugin, { site, platform }: Where) {
	if (!settings.enabled || (settings.sites.length > 0 && !settings.sites.includes(site))) return false;
	if (!platform) return true;
	return roomsOf(settings) === "some"
		? settings.rooms?.some((room) => room.startsWith(`${site}/platform:${platform}:`))
		: roomsOf(settings) === "on";
}

/** 插件自己的使用范围包不包括这个渠道，不包括的在这里打开也用不了 */
export function usable(plugin: Plugin, where: Where) {
	return supportsChannel(plugin.manifest.channels, where) && inScope(plugin, where);
}

/** 已启用且原本归属该站点，但因渠道声明而不适用于此渠道的插件 */
export function excludedByChannel(plugin: Plugin, where: Where) {
	return !supportsChannel(plugin.manifest.channels, where) && inScope(plugin, where);
}
