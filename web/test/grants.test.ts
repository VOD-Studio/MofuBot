import assert from "node:assert/strict";
import { test } from "node:test";
import {
	hasGrant,
	type Known,
	keepKnown,
	matchesRoom,
	nextGrantDeadline,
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
