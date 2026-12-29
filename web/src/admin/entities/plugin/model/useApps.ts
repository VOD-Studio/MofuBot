import { useQuery } from "@tanstack/react-query";
import { read } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { appsOf, EMPTY, surfaces } from "../lib/apps.ts";
import { type Plugin, SHELF, type Shelf } from "./types.ts";

/** 后台里的插件应用，pinned 直接放在侧栏，any 是有没有要管的。读不到时先不显示 */
export function useApps() {
	const language = useLanguage();
	const { data } = useQuery({ ...read<{ plugins: Plugin[] }>("plugins"), staleTime: 60_000, meta: { quiet: true } });
	const { data: shelf = EMPTY } = useQuery({ ...read<Shelf>(SHELF), staleTime: 60_000, meta: { quiet: true } });
	const plugins = data?.plugins ?? [];
	const apps = appsOf(plugins, shelf, language);
	return {
		shown: apps.filter((a) => !shelf.hidden.includes(a.key)),
		pinned: apps.filter((a) => shelf.pinned.includes(a.key)),
		any: apps.length + surfaces(plugins, language, true).length > 0,
	};
}
