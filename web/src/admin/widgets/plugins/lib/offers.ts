import { useQuery } from "@tanstack/react-query";
import type { Market, Offer, Plugin } from "#admin/entities/plugin/model/types.ts";
import { read } from "#admin/shared/api/query.ts";

/** 目录里的同一个插件。目录在别的服务器上，读不到时为空，不影响装好的插件 */
export function useOffers() {
	const { data } = useQuery({ ...read<Market>("market"), meta: { quiet: true } });
	return (p: Plugin): Offer | undefined =>
		data?.plugins.find((o) => o.id === p.manifest.id && (o.source === p.source || (!p.source && o.installed !== "")));
}
