import assert from "node:assert/strict";
import { test } from "node:test";
import {
	changePeerPolicy,
	hasGrant,
	type Known,
	keepKnown,
	managesGrant,
	matchesRoom,
	nextGrantDeadline,
	peerPolicy,
	policyConflict,
	siteRequest,
	sortFunctions,
	sortRooms,
	ticketStatus,
} from "#admin/widgets/site-grants/model/permissions.ts";
import type { GrantSite, GrantTicket } from "#admin/widgets/site-grants/model/types.ts";

const now = Date.parse("2026-12-27T10:00:00Z");
const soon = "2026-12-27T10:01:00Z";
const later = "2026-12-27T10:03:00Z";
const peer: GrantSite = {
	id: "peer",
	name: "Peer",
	functions: [
		{ name: "read", title: "Read", granted: true },
		{ name: "edit", title: "Edit" },
		{ name: "publish", title: "Publish", site_only: true },
	],
};
const request: GrantTicket = {
	status: "pending",
	functions: ["edit"],
	created_at: new Date(now).toISOString(),
	expires_at: soon,
};

test("提前申请只发送仍在列表中、尚无全站授权且明确选中的项目", () => {
	assert.deepEqual(siteRequest(peer, ["hidden", "read", "publish"], " help ", now), {
		site: "peer",
		functions: ["publish"],
		reason: "help",
	});
	assert.equal(siteRequest(peer, ["hidden", "read"], "", now), undefined);
	assert.equal(siteRequest({ ...peer, room_id: "room" }, ["edit"], "", now), undefined);
	assert.equal(siteRequest({ ...peer, problem: "unavailable" }, ["edit"], "", now), undefined);
	assert.equal(siteRequest({ ...peer, request }, ["edit"], "", now), undefined);
});

test("已有全站授权但尚未委托，可再申请该项；来源站不能自行授予委托", () => {
	const f = { name: "mute", title: "Mute", granted: true, delegation: true };
	const request = (changes: Partial<typeof f> & { delegated?: boolean; paused?: boolean }) =>
		siteRequest({ ...peer, functions: [{ ...f, ...changes }] }, ["mute"], "请委托", now);
	assert.deepEqual(request({}), { site: "peer", functions: ["mute"], reason: "请委托" });
	assert.equal(request({ delegation: false }), undefined);
	assert.equal(request({ delegated: true }), undefined);
	assert.equal(request({ paused: true }), undefined);
});

test("群查询不会把全站、其他网站或其他群的权限当成本群权限", () => {
	const result = { ...peer, room_id: "room" };
	assert.equal(matchesRoom(result, peer.id, "room"), true);
	assert.equal(matchesRoom(peer, peer.id, "room"), false);
	assert.equal(matchesRoom(result, "other", "room"), false);
	assert.equal(matchesRoom(result, peer.id, "other"), false);
});

test("申请和授权到期时及时刷新，旧站无有效期的授权仍有效", () => {
	const legacy = { name: "read", title: "Read", granted: true };
	const temporary = { name: "edit", title: "Edit", granted: true, expires_at: later };
	const scope = { ...peer, request, functions: [legacy, temporary] };
	assert.equal(nextGrantDeadline([scope], now), Date.parse(soon));
	assert.equal(ticketStatus(request, Date.parse(soon)), "expired");
	assert.equal(ticketStatus({ ...request, status: "withdrawn" }, Date.parse(soon)), "withdrawn");
	assert.equal(nextGrantDeadline([scope], Date.parse(soon)), Date.parse(later));
	assert.equal(hasGrant(temporary, Date.parse(later) - 1), true);
	assert.equal(hasGrant(temporary, Date.parse(later)), false);
	assert.equal(hasGrant(legacy, Date.parse(later)), true);
	assert.equal(nextGrantDeadline([scope], Date.parse(later)), Infinity);
});

test("等答复的群和能用的功能排在前面，其余顺序不变", () => {
	const rooms = [
		{ id: "a", name: "A" },
		{ id: "b", name: "B", pending_until: soon },
		{ id: "c", name: "C", pending_until: later },
	];
	assert.deepEqual(
		sortRooms(rooms, now).map((r) => r.id),
		["b", "c", "a"],
	);
	assert.deepEqual(
		sortRooms(rooms, Date.parse(soon)).map((r) => r.id),
		["c", "a", "b"],
	);
	assert.equal(nextGrantDeadline([{ ...peer, rooms }], now), Date.parse(soon));
	const functions = [
		{ name: "kick", title: "Kick" },
		{ name: "mute", title: "Mute" },
		{ name: "redact", title: "Redact", granted: true },
	];
	assert.deepEqual(
		sortFunctions(functions, ["mute"], now).map((f) => f.name),
		["redact", "mute", "kick"],
	);
});

test("查不到时沿用同一网站同一个群上次的结果，从没查到过的不编造", () => {
	const known = new Map<string, Known>();
	const down = { id: "peer", name: "Peer", functions: [], problem: "连不上" };
	assert.deepEqual(keepKnown([down], known, "list", 1), [down]);
	keepKnown([{ ...peer, rooms: [{ id: "a", name: "旧名字" }] }], known, "list", 2);
	const [kept] = keepKnown([{ ...down, rooms: [{ id: "a", name: "新名字" }] }], known, "list", 3);
	assert.deepEqual(kept, { ...peer, rooms: [{ id: "a", name: "新名字" }], problem: "连不上", stale: 2 });
	assert.deepEqual(siteRequest(kept as GrantSite, ["edit"], "", now), undefined);
	for (const other of [
		{ ...down, id: "other" },
		{ ...down, room_id: "a" },
	])
		assert.equal(keepKnown([other], known, "list", 4)[0]?.stale, undefined);
	assert.equal(keepKnown([down], known, "another", 4)[0]?.stale, undefined);
});

test("交还只针对当前范围仍有效的直接授权，不会把继承授权或旧数据当成可交还", () => {
	const inherited = { name: "edit", title: "Edit", granted: true, grant_scope: "site" } as const;
	const room = { ...peer, room_id: "room", can_release: true, functions: [inherited] };
	assert.equal(managesGrant(room, inherited, "release", now), false);
	assert.equal(managesGrant(room, { ...inherited, room_granted: true }, "release", now), true);
	assert.equal(managesGrant(room, { ...inherited, room_granted: true, expires_at: soon }, "release", Date.parse(soon)), false);
	assert.equal(managesGrant({ ...room, problem: "offline" }, { ...inherited, room_granted: true }, "release", now), false);
	assert.equal(managesGrant(peer, inherited, "release", now), false);
	assert.equal(managesGrant({ ...peer, can_release: true }, { ...inherited, grant_scope: undefined }, "release", now), false);
	assert.equal(managesGrant({ ...peer, can_release: true }, inherited, "release", now), true);
});

test("群内不能解除全站暂停，移除群内暂停不影响继承的暂停", () => {
	const f = { name: "edit", title: "Edit", site_paused: true };
	const room = { ...peer, room_id: "room", can_pause: true, functions: [f] };
	assert.equal(managesGrant(room, f, "resume", now), false);
	assert.equal(managesGrant(room, f, "pause", now), false);
	assert.equal(managesGrant(room, { ...f, paused: true }, "resume", now), true);
	assert.equal(managesGrant(room, { ...f, site_paused: false }, "pause", now), true);
	assert.equal(managesGrant({ ...room, problem: "offline" }, { ...f, paused: true }, "resume", now), false);
});

test("提前申请排除暂停和拒绝冷却中的功能，不把到期的授权继续当成生效", () => {
	const functions = [
		{ name: "read", title: "Read", granted: true, expires_at: soon },
		{ name: "edit", title: "Edit", paused: true },
		{ name: "publish", title: "Publish" },
	];
	const scope: GrantSite = {
		...peer,
		functions,
		request: { ...request, status: "rejected", retry_at: later, functions: ["publish"] },
	};
	assert.deepEqual(siteRequest(scope, ["read", "edit", "publish"], "", Date.parse(soon))?.functions, ["read"]);
	assert.deepEqual(siteRequest(scope, ["read", "edit", "publish"], "", Date.parse(later))?.functions, ["read", "publish"]);
});

test("单站放开与继承是两种策略，放开不会修改其他站点或对方的发起人条件", () => {
	const overrides = Object.freeze({ first: true, second: true });
	const open = changePeerPolicy(overrides, "first", "open");
	assert.equal(peerPolicy(open, "first"), "open");
	assert.equal(peerPolicy(open, "second"), "admins");
	assert.equal(peerPolicy(open, "toString"), "inherit");
	assert.deepEqual(changePeerPolicy(open, "first", "inherit"), { second: true });
	const adminTool = { name: "edit", title: "Edit", ask: "room_admin", delegation: true } as const;
	assert.equal(policyConflict(adminTool, true), true, "仅声明可委托，不表示已获委托");
	assert.equal(policyConflict({ ...adminTool, delegated: true }, true), false);
	assert.equal(policyConflict({ ...adminTool, approval: true }, true), false);
	assert.equal(policyConflict(adminTool, false), false);
	assert.equal(policyConflict({ name: "notify", title: "Notify", ask: "local_user" }, true), true);
});
