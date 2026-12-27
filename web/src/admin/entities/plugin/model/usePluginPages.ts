import { useQuery } from "@tanstack/react-query";
import { read } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { pagesOf } from "../lib/text.ts";
import type { Plugin } from "./types.ts";

/** 插件给后台增加的页面，读不到时先不显示 */
export function usePluginPages() {
	const language = useLanguage();
	const { data } = useQuery({ ...read<{ plugins: Plugin[] }>("plugins"), meta: { quiet: true } });
	return pagesOf(data?.plugins ?? [], language);
}
