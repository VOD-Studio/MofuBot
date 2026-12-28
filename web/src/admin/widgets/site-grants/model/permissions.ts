import type { GrantAction, GrantFunction, GrantRoom, GrantSite, GrantTicket } from "./types.ts";

export function hasGrant({ granted, expires_at }: GrantFunction, now: number) {
	return !!granted && !(expires_at && Date.parse(expires_at) <= now);
}

export const isPaused = (f: GrantFunction) => !!(f.paused || f.site_paused);

export function managesGrant(site: GrantSite, f: GrantFunction, action: GrantAction, now: number) {
	if (site.problem || !site.functions) return false;
	if (action === "release")
		return (
			site.can_release === true &&
			hasGrant(f, now) &&
			(site.room_id === undefined ? f.grant_scope === "site" : f.room_granted === true)
		);
	return site.can_pause === true && (action === "resume" ? f.paused === true : !isPaused(f));
}

/** 对发话人的限制叠加，不因机器人已获权而消失。 */
export function policyConflict(f: GrantFunction, adminsOnly: boolean) {
	return (
		adminsOnly && (f.ask === "local_user" || (!f.delegated && !f.approval && (f.ask === "room_admin" || f.ask === "local_admin")))
	);
}

export type PeerPolicy = "inherit" | "admins" | "open";
export const peerPolicy = (overrides: Record<string, boolean> | undefined, peer: string): PeerPolicy =>
	overrides && Object.hasOwn(overrides, peer) ? (overrides[peer] ? "admins" : "open") : "inherit";

export function changePeerPolicy(overrides: Record<string, boolean> | undefined, peer: string, policy: PeerPolicy) {
	if (policy !== "inherit") return { ...overrides, [peer]: policy === "admins" };
	const next = { ...overrides };
	delete next[peer];
	return Object.keys(next).length ? next : undefined;
}

export function ticketStatus(ticket: GrantTicket | undefined, now: number) {
	return ticket?.status === "pending" && Date.parse(ticket.expires_at) <= now ? "expired" : ticket?.status;
}

/** 只为未来的到期时间安排刷新；对方仍返回过期的旧资料时不反复查询。 */
export function nextGrantDeadline(scopes: readonly GrantSite[], after: number) {
	let next = Infinity;
	const consider = (value?: string) => {
		if (!value) return;
		const at = Date.parse(value);
		if (at > after && at < next) next = at;
	};
	for (const { request, functions, rooms } of scopes) {
		for (const room of rooms ?? []) consider(room.pending_until);
		consider(request?.continue_until);
		consider(request?.retry_at);
		if (request?.status === "pending") consider(request.expires_at);
		for (const f of functions ?? []) if (f.granted) consider(f.expires_at);
	}
	return next;
}

export const roomPending = ({ pending_until }: GrantRoom, now: number) => !!pending_until && Date.parse(pending_until) > now;

/** 还在等答复的群排在前面，其余保持原来的顺序 */
export const sortRooms = (rooms: readonly GrantRoom[], now: number) =>
	rooms.toSorted((a, b) => Number(roomPending(b, now)) - Number(roomPending(a, now)));

/** 未暂停且有授权的排在前面，再是待答复和已暂停的授权。 */
export function sortFunctions(functions: readonly GrantFunction[], waiting: readonly string[], now: number) {
	const rank = (f: GrantFunction) => {
		if (hasGrant(f, now) && !isPaused(f)) return 0;
		if (waiting.includes(f.name)) return 1;
		return hasGrant(f, now) ? 2 : 3;
	};
	return functions.toSorted((a, b) => rank(a) - rank(b));
}

export const countGrants = (site: GrantSite, now: number) => site.functions?.filter((f) => hasGrant(f, now)).length ?? 0;

export interface Known {
	site: GrantSite;
	/** 查到的时间 */
	at: number;
}

/**
 * 查不到的网站沿用上一次查到的权限和申请，known 里留着每个网站最近一次查到的结果。
 * 群的清单由接入网站自己给出，查不到对方时仍是最新的
 */
export function keepKnown(sites: readonly GrantSite[], known: Map<string, Known>, key: string, at: number) {
	return sites.map((site): GrantSite & { stale?: number } => {
		const id = JSON.stringify([key, site.id, site.room_id]);
		if (!site.problem) {
			known.set(id, { site, at });
			return site;
		}
		const last = known.get(id);
		return last ? { ...last.site, rooms: site.rooms, problem: site.problem, stale: last.at } : site;
	});
}

/** 群权限与全站权限不能互相代替。 */
export function matchesRoom(site: GrantSite, peerId: string, roomId: string) {
	return site.id === peerId && site.room_id === roomId;
}

export function siteRequestOptions(site: GrantSite, now: number) {
	if (site.room_id !== undefined || site.problem || ticketStatus(site.request, now) === "pending") return [];
	const rejected = site.request?.status === "rejected" && site.request.retry_at && Date.parse(site.request.retry_at) > now;
	return (
		site.functions?.filter(
			(f) =>
				(!hasGrant(f, now) || (f.delegation && !f.delegated)) &&
				!isPaused(f) &&
				!(rejected && site.request?.functions.includes(f.name)),
		) ?? []
	);
}

/** 只提交仍显示在全站申请表单里的项目，绝不使用 all。 */
export function siteRequest(site: GrantSite, picks: readonly string[], reason: string, now: number) {
	const functions = siteRequestOptions(site, now).flatMap(({ name }) => (picks.includes(name) ? [name] : []));
	return functions.length ? { site: site.id, functions, reason: reason.trim() } : undefined;
}
