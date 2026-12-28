import { useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { read, refresh } from "#admin/shared/api/query.ts";
import { type Known, keepKnown, nextGrantDeadline, ticketStatus } from "../model/permissions.ts";
import type { GrantSite } from "../model/types.ts";

/** 离开页面再回来，查不到时也还能显示上次的结果 */
const known = new Map<string, Known>();

/** 读取权限。查不到时保留上次的结果，stale 是那次查到的时间 */
export function useGrants<T>(path: string, scopes: (data: T) => readonly GrantSite[], enabled = true) {
	const query = useQuery({
		...read<T>(path),
		enabled,
		meta: { quiet: true },
		refetchInterval: ({ state: { data } }) =>
			data !== undefined && scopes(data).some(({ request }) => ticketStatus(request, Date.now()) === "pending") ? 15_000 : false,
	});
	const { data, dataUpdatedAt, isError } = query;
	const sites = useMemo(
		() => (!enabled || data === undefined ? undefined : keepKnown(scopes(data), known, path, dataUpdatedAt)),
		[data, dataUpdatedAt, enabled, path, scopes],
	);
	const [checkedAt, setCheckedAt] = useState(Date.now);
	const deadline = sites ? nextGrantDeadline(sites, checkedAt) : Infinity;
	useEffect(() => {
		if (!Number.isFinite(deadline)) return;
		const timer = window.setTimeout(
			() => {
				const now = Date.now();
				setCheckedAt(now);
				if (now >= deadline) void refresh(path);
			},
			Math.max(1, Math.min(deadline - Date.now(), 2_147_483_647)),
		);
		return () => window.clearTimeout(timer);
	}, [checkedAt, deadline, path]);
	return { query, sites, stale: isError && data !== undefined ? dataUpdatedAt : undefined };
}
