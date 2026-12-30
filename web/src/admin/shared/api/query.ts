import { QueryCache, QueryClient, queryOptions, useSuspenseQuery } from "@tanstack/react-query";
import { useCallback } from "react";
import { servedIn, useLanguage } from "../i18n/i18n.ts";
import { report } from "../ui/feedback.tsx";
import { api } from "./client.ts";
import { matchesQueryPath, relatedPaths } from "./scope.ts";

export const queryClient = new QueryClient({
	queryCache: new QueryCache({ onError: (error, { meta }) => meta?.quiet || report(error) }),
	defaultOptions: {
		queries: {
			// 切页和刚保存后的窗口期内复用缓存，避免短时间反复重拉同一接口。
			staleTime: 60_000,
			// 离开半小时内再回来，先显示上次的内容，再按需更新。
			gcTime: 30 * 60_000,
			// 后台管理页不在切回浏览器标签时批量重拉全部接口，减少无谓请求。
			refetchOnWindowFocus: false,
			refetchIntervalInBackground: false,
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
		[...new Set(paths)].map((path) => {
			const known = queryClient.getQueryData([path]) !== undefined;
			const reading = queryClient.prefetchQuery(read(path));
			return known ? undefined : reading;
		}),
	);

/** 重新读取正在显示的数据，其余的留到下次显示时再读。给出 paths 时只刷新命中的路径及其子路径 */
export const refresh = (...paths: string[]) =>
	queryClient.invalidateQueries(
		paths.length > 0
			? {
					predicate: ({ queryKey }) => {
						const key = String(queryKey[0] ?? "");
						return paths.some((target) => matchesQueryPath(key, target));
					},
				}
			: {},
	);

/** 换了一批数据，例如导入之后：旧的内容不再显示 */
export const reset = () => {
	queryClient.removeQueries({ type: "inactive" });
	return refresh();
};

let last: Promise<unknown> = Promise.resolve();
/**
 * 依次执行：优先复用缓存中的当前值，改一处，再保存到 to（省略时存回原处）。
 * cacheResponse 为真时直接用写入接口返回的新快照更新缓存，不再触发无关接口的重拉。
 */
export function amend<T>(
	path: string,
	edit: (now: T) => unknown,
	target: string | { to?: string; cacheResponse: true; also?: string[] } = path,
) {
	const run = async () => {
		const cached = queryClient.getQueryData<T>([path]);
		const current = cached !== undefined ? cached : await api<T>("GET", path);
		const body = edit(current);
		if (typeof target === "string") return change("PUT", target, body);
		// 写入接口回送的完整数据直接覆盖旧缓存，包括服务端规范化过的值。
		const result = await api<T>("PUT", target.to ?? path, body);
		const queryKey = [path];
		await queryClient.cancelQueries({ queryKey, exact: true });
		queryClient.setQueryData(queryKey, result);
		if (target.also && target.also.length > 0) {
			void refresh(...target.also);
		}
		return result;
	};
	const next = last.then(run, run);
	last = next;
	return next;
}

/** 修改后台数据，随后仅按写路径刷新受影响的缓存（未知路径兜底全量刷新）。 */
export async function change<T>(
	method: "POST" | "PUT" | "PATCH" | "DELETE",
	path: string,
	body?: unknown,
	invalidate?: string[],
) {
	const result = await api<T>(method, path, body);
	const targets = invalidate ?? relatedPaths(path, method);
	if (targets === null) {
		await refresh();
	} else if (targets.length > 0) {
		await refresh(...targets);
	}
	return result;
}
