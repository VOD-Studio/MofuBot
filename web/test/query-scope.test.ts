import assert from "node:assert/strict";
import test from "node:test";
import { matchesQueryPath, relatedPaths } from "../src/admin/shared/api/scope.ts";

test("保存技能只关联 connections，不牵连 sites/plugins/plugin-shelf/status", () => {
	assert.deepEqual(relatedPaths("connections/skills"), ["connections"]);
	assert.deepEqual(relatedPaths("connections"), ["connections"]);
	assert.deepEqual(relatedPaths("plugin-shelf"), ["plugin-shelf"]);
});

test("站点子资源写操作精准收敛到对应站点路径", () => {
	assert.deepEqual(relatedPaths("sites/s1/memories/m1"), ["sites/s1/memories"]);
	assert.deepEqual(relatedPaths("sites/s1/rooms"), ["sites/s1/rooms"]);
	assert.deepEqual(relatedPaths("sites/s1/grants/peer/pause"), ["sites/s1/grants"]);
	assert.deepEqual(relatedPaths("places/room_1/plugins"), ["places/room_1/plugins"]);
});

test("插件上传安装只刷新插件与市场相关查询，不牵连 sites/platforms/status", () => {
	assert.deepEqual(relatedPaths("plugins?restore=&granted="), ["plugins", "plugin-shelf", "market"]);
	assert.deepEqual(relatedPaths("plugins/uploads/abc/install"), ["plugins", "plugin-shelf", "market"]);
});

test("matchesQueryPath 正确匹配精确键、子路径与带查询参数键", () => {
	assert.equal(matchesQueryPath("sites/s1/grants", "sites/s1/grants"), true);
	assert.equal(matchesQueryPath("sites/s1/grants?room=r1", "sites/s1/grants"), true);
	assert.equal(matchesQueryPath("sites/s1/grants/peer", "sites/s1/grants"), true);
	assert.equal(matchesQueryPath("sites/s1/grants-other", "sites/s1/grants"), false);
});
