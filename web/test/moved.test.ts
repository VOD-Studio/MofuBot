import assert from "node:assert/strict";
import { test } from "node:test";
import { moved } from "#admin/app/moved.ts";

test("收藏过的旧地址去新的页面", () => {
	for (const [from, to] of [
		["#sites", "/channels"],
		["#/sites/s1", "/channels/site/s1"],
		["#/sites/s1/functions", "/channels/site/s1/functions"],
		["#/sites/s1/chat", "/talks/rooms?site=s1"],
		["#/sites/s1/journal", "/robots/diary?site=s1"],
		["#/songs", "/robots/voice"],
		["#/maintenance", "/system/care"],
	] as const)
		assert.equal(moved(from), to);
	for (const now of ["", "#/", "#/channels", "#/robots/voice", "#/talks/rooms?site=s1"]) assert.equal(moved(now), undefined);
});
