import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { read, refresh } from "#admin/shared/api/query.ts";
import { nextGrantDeadline, ticketStatus } from "../model/permissions.ts";
import type { GrantSite } from "../model/types.ts";

export function useGrants<T>(path: string, scopes: (data: T) => readonly GrantSite[]) {
	const query = useQuery({
		...read<T>(path),
		meta: { quiet: true },
		refetchInterval: ({ state: { data } }) =>
			data !== undefined && scopes(data).some(({ request }) => ticketStatus(request, Date.now()) === "pending") ? 15_000 : false,
	});
	const [checkedAt, setCheckedAt] = useState(Date.now);
	const deadline = query.data !== undefined ? nextGrantDeadline(scopes(query.data), checkedAt) : Infinity;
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
	return query;
}
