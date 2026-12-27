import assert from "node:assert/strict";
import { test } from "node:test";
import {
	hasGrant,
	matchesRoom,
	nextGrantDeadline,
	siteRequest,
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
