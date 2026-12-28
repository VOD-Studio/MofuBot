import { QueryCache, QueryClient, queryOptions, useSuspenseQuery } from "@tanstack/react-query";
import { useCallback } from "react";
import { servedIn, useLanguage } from "../i18n/i18n.ts";
import { report } from "../ui/feedback.tsx";
import { api } from "./client.ts";

export const queryClient = new QueryClient({
	queryCache: new QueryCache({ onError: (error, { meta }) => meta?.quiet || report(error) }),
	defaultOptions: {
		queries: {
			// 悬停预读、点击和页面显示会接连读取同一份数据，只请求一次。
			staleTime: 5_000,
			// 离开半小时内再回来，先显示上次的内容，再换成新读到的。
			gcTime: 30 * 60_000,
			// 只有连不上时才重试，服务端已经回答的错误重试没有意义。
			retry: (count, error) => error instanceof TypeError && count < 2,
		},
	},
});

/** 名称和说明由服务端写好的几份清单 */
const CATALOGS = new Set(["kinds", "search_kinds", "tasks", "vendors"]);

/** 读取一份后台数据，地址就是缓存的键 */
export const read = <T>(path: string) => queryOptions({ queryKey: [path], queryFn: () => api<T>("GET", path) });

/** 页面需要的数据。没有读到之前由上层显示“正在读取”，poll 返回多久后再读一次 */
export function useData<T>(path: string, poll?: (data: T) => number | false) {
	const language = useLanguage();
	return useSuspenseQuery({
		...read<T>(path),
		// 缓存里留着原文，换语言时不用重新读取。
		select: useCallback((data: T) => servedIn(data, CATALOGS), [language]),
		refetchInterval: ({ state }) => (poll && state.data !== undefined ? poll(state.data) : false),
	}).data;
}

/**
 * 提前读取页面需要的数据。没有读过的才要等，读过的先显示上次的内容，在后台更新，
 * 否则每次切换都会把整个页面换成占位
 */
export const prepare = (paths: string[]) =>
	Promise.all(
		paths.map((path) => {
			const known = queryClient.getQueryData([path]) !== undefined;
			const reading = queryClient.prefetchQuery(read(path));
			return known ? undefined : reading;
		}),
	);

/** 重新读取正在显示的数据，其余的留到下次显示时再读。给出 paths 时只读这几份 */
export const refresh = (...paths: string[]) =>
	queryClient.invalidateQueries(paths.length > 0 ? { predicate: ({ queryKey }) => paths.includes(String(queryKey[0])) } : {});

/** 换了一批数据，例如导入之后：旧的内容不再显示 */
export const reset = () => {
	queryClient.removeQueries({ type: "inactive" });
	return refresh();
};

let last: Promise<unknown> = Promise.resolve();
/**
 * 依次执行：每次先读取 path 的当前值，改一处，再整份保存到 to，省略时存回原处
 * cacheResponse 用于读取和保存接口的返回形状一致时，直接使用保存结果
 */
export function amend<T>(path: string, edit: (now: T) => unknown, target: string | { to?: string; cacheResponse: true } = path) {
	const run = async () => {
		const body = edit(await api<T>("GET", path));
		if (typeof target === "string") return change("PUT", target, body);
		// 写入接口回送的完整数据直接覆盖旧缓存，包括服务端规范化过的值。
		const result = await api<T>("PUT", target.to ?? path, body);
		const queryKey = [path];
		await queryClient.cancelQueries({ queryKey, exact: true });
		queryClient.setQueryData(queryKey, result);
		await queryClient.invalidateQueries({ predicate: ({ queryKey }) => queryKey[0] !== path });
		return result;
	};
	const next = last.then(run, run);
	last = next;
	return next;
}

/** 修改后台数据，随后刷新页面上的内容 */
export async function change<T>(method: "POST" | "PUT" | "PATCH" | "DELETE", path: string, body?: unknown) {
	const result = await api<T>(method, path, body);
	await refresh();
	return result;
}
