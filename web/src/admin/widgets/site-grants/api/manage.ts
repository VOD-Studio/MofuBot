import { useRef, useState } from "react";
import { api } from "#admin/shared/api/client.ts";
import { queryClient } from "#admin/shared/api/query.ts";
import { ask } from "#admin/shared/ui/feedback.tsx";
import { managesGrant, matchesRoom } from "../model/permissions.ts";
import type { GrantAction, GrantFunction, GrantSite } from "../model/types.ts";

export interface GrantManagement {
	run: (action: GrantAction, selected: readonly GrantFunction[]) => Promise<void>;
	disabled: boolean;
}

export function useGrantManagement({
	listPath,
	path,
	site,
	place,
	disabled,
}: {
	listPath: string;
	path: string;
	site?: GrantSite;
	place: string;
	disabled: boolean;
}): GrantManagement {
	const lock = useRef(false);
	const [working, setWorking] = useState(false);
	const current = () => {
		if (!site) return;
		if (site.room_id !== undefined) {
			const room = queryClient.getQueryState<GrantSite>([path]);
			if (room?.status === "success" && room.fetchStatus === "idle" && room.data && matchesRoom(room.data, site.id, site.room_id))
				return room.data;
		} else {
			const list = queryClient.getQueryState<{ sites: GrantSite[] }>([listPath]);
			if (list?.status === "success" && list.fetchStatus === "idle")
				return list.data?.sites.find((s) => s.id === site.id && s.room_id === undefined);
		}
	};
	const run = async (action: GrantAction, selected: readonly GrantFunction[]) => {
		if (disabled || lock.current || !site || !selected.length) return;
		const available = () => {
			if (current() !== site) return false;
			const now = Date.now();
			return selected.every((f) => managesGrant(site, f, action, now));
		};
		if (!available()) throw new Error("权限状态已变化，请刷新后重试");
		lock.current = true;
		setWorking(true);
		try {
			if (action === "release") {
				const target = `${selected.length} 项授权`;
				const names = selected.map((f) => f.title || f.name).join("、");
				const impact =
					site.room_id === undefined
						? "各群继承的这部分权限也会失去，本群单独获准的不受影响。"
						: "仅交还本群单独获准的权限，不会交还全站授权。";
				if (
					!(await ask(
						{
							title: `交还 ${place} 的 ${target}？`,
							text: `交还后会暂停以下功能：${names}。${impact}恢复使用不会取回已交还的授权，也不会撤回待答复的申请。`,
							label: "确认交还",
						},
						true,
					))
				)
					return;
				// 确认期间，权限可能刚到期、已更新或因查询失败变成只读。
				if (!available()) throw new Error("权限状态已变化，请刷新后重试");
			}
			try {
				await api<void>("POST", `${path}/${action}`, { functions: selected.map((f) => f.name) });
			} finally {
				// 远端交还失败时，本站可能已暂停这些功能。成功或失败都更新相应网站和已看过的群。
				const roomPrefix = `${listPath}/${encodeURIComponent(site.id)}/rooms/`;
				await queryClient.invalidateQueries({
					predicate: ({ queryKey: [key] }) => key === listPath || (typeof key === "string" && key.startsWith(roomPrefix)),
				});
			}
		} finally {
			lock.current = false;
			setWorking(false);
		}
	};
	return { run, disabled: disabled || working };
}
