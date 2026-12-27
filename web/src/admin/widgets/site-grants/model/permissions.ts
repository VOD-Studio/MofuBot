import type { GrantFunction, GrantSite, GrantTicket } from "./types.ts";

export function hasGrant({ granted, expires_at }: GrantFunction, now: number) {
	return !!granted && !(expires_at && Date.parse(expires_at) <= now);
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
	for (const { request, functions } of scopes) {
		if (request?.status === "pending") consider(request.expires_at);
		for (const f of functions ?? []) if (f.granted) consider(f.expires_at);
	}
	return next;
}

/** 群权限与全站权限不能互相代替。 */
export function matchesRoom(site: GrantSite, peerId: string, roomId: string) {
	return site.id === peerId && site.room_id === roomId;
}

export function siteRequestOptions(site: GrantSite, now: number) {
	if (site.room_id !== undefined || site.problem || ticketStatus(site.request, now) === "pending") return [];
	return site.functions?.filter((f) => !hasGrant(f, now)) ?? [];
}

/** 只提交仍显示在全站申请表单里的项目，绝不使用 all。 */
export function siteRequest(site: GrantSite, picks: readonly string[], reason: string, now: number) {
	const functions = siteRequestOptions(site, now).flatMap(({ name }) => (picks.includes(name) ? [name] : []));
	return functions.length ? { site: site.id, functions, reason: reason.trim() } : undefined;
}
