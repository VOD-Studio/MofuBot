import { useQuery } from "@tanstack/react-query";
import type { Market, Offer, Plugin } from "#admin/entities/plugin/model/types.ts";
import { read } from "#admin/shared/api/query.ts";

/** 目录里的同一个插件。目录在别的服务器上，读不到时为空，不影响装好的插件 */
export function useOffers() {
	// 与服务端 5 分钟目录缓存保持一致，避免每次切回插件页或详情页重复请求远端市场。
	const { data } = useQuery({ ...read<Market>("market"), staleTime: 5 * 60_000, meta: { quiet: true } });
	return (p: Plugin): Offer | undefined =>
		data?.plugins.find((o) => o.id === p.manifest.id && (o.source === p.source || (!p.source && o.installed !== "")));
}
