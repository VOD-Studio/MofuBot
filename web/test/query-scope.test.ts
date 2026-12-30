import assert from "node:assert/strict";
import { globSync, readFileSync } from "node:fs";
import test from "node:test";
import { tabNeeds as skillTabNeeds } from "../src/admin/pages/skills/model/tabs.ts";
import { matchesQueryPath, relatedPaths } from "../src/admin/shared/api/scope.ts";

const adminDir = new URL("../src/admin/", import.meta.url).pathname;

test("保存技能只关联 connections，不牵连 sites/plugins/plugin-shelf/status", () => {
	assert.deepEqual(relatedPaths("connections/skills"), ["connections"]);
	assert.deepEqual(relatedPaths("connections"), ["connections"]);
	assert.deepEqual(relatedPaths("plugin-shelf"), ["plugin-shelf"]);
});

test("站点子资源写操作精准收敛到对应站点路径", () => {
	assert.deepEqual(relatedPaths("sites/s1/settings"), ["sites/s1/settings"]);
	assert.deepEqual(relatedPaths("sites/s1/memories/m1"), ["sites/s1/memories"]);
	assert.deepEqual(relatedPaths("sites/s1/rooms"), ["sites/s1/rooms"]);
	assert.deepEqual(relatedPaths("sites/s1/grants/peer/pause"), ["sites/s1/grants"]);
	assert.deepEqual(relatedPaths("places/room_1/plugins"), ["places/room_1/plugins"]);
	assert.deepEqual(relatedPaths("sites/s1/platforms/p1/menu", "DELETE"), ["sites/s1/platforms/p1/menu", "platforms"]);
	assert.deepEqual(relatedPaths("sites/s1/platforms/p1/pause", "PUT"), ["platforms"]);
	assert.deepEqual(relatedPaths("sites/s1/platforms/p1/reads-all", "PUT"), ["platforms"]);
});

test("插件启停/改配置不触发远端市场刷新，安装与卸载才刷新 market", () => {
	assert.deepEqual(relatedPaths("plugins/demo", "PUT"), [
		"plugins",
		"plugin-shelf",
		"plugins/demo/logs",
		"plugins/demo/diagnostics",
	]);
	assert.deepEqual(relatedPaths("plugins/demo/restart", "POST"), ["plugins", "plugins/demo/logs", "plugins/demo/diagnostics"]);
	assert.deepEqual(relatedPaths("plugins/demo/setback", "DELETE"), ["plugins"]);
	assert.deepEqual(relatedPaths("plugins/demo", "DELETE"), [
		"plugins",
		"plugin-shelf",
		"market",
		"plugins/demo/data",
		"plugins/demo/logs",
		"plugins/demo/diagnostics",
	]);
	assert.deepEqual(relatedPaths("plugins?restore=&granted=", "POST"), ["plugins", "plugin-shelf", "market"]);
	assert.deepEqual(relatedPaths("plugin-uploads/abc/install", "POST"), ["plugins", "plugin-shelf", "market"]);
});

test("模型、角色音色、表情、文件写操作不牵连无关接口", () => {
	assert.deepEqual(relatedPaths("providers/p1/merge", "POST"), ["models", "providers", "overview"]);
	assert.equal(matchesQueryPath("providers/p1/balance", "providers"), true);
	assert.deepEqual(relatedPaths("routes/chat", "PUT"), ["models", "overview"]);
	assert.deepEqual(relatedPaths("personas/p1/voices", "PUT"), ["personas"]);
	assert.deepEqual(relatedPaths("stickers/s1", "PUT"), ["stickers"]);
	assert.deepEqual(relatedPaths("files/content?path=a/b", "DELETE"), ["files/list"]);
	assert.deepEqual(relatedPaths("voices/v1", "PUT"), ["voices"]);
	assert.deepEqual(relatedPaths("voices/v1", "DELETE"), ["voices", "personas"]);
});

test("matchesQueryPath 正确匹配精确键、子路径与带查询参数键", () => {
	assert.equal(matchesQueryPath("sites/s1/grants", "sites/s1/grants"), true);
	assert.equal(matchesQueryPath("sites/s1/grants?room=r1", "sites/s1/grants"), true);
	assert.equal(matchesQueryPath("sites/s1/grants/peer", "sites/s1/grants"), true);
	assert.equal(matchesQueryPath("sites/s1/grants-other", "sites/s1/grants"), false);
});

test("路由关闭悬停预读且插件页不预拉无关的 sites/platforms", () => {
	const routerCode = readFileSync(`${adminDir}app/router.tsx`, "utf8");
	assert.match(routerCode, /defaultPreload:\s*false/);
	assert.doesNotMatch(routerCode, /defaultPreload:\s*["']intent["']/);
	assert.deepEqual(skillTabNeeds("plugins"), ["plugins"]);
});

test("禁止在业务组件中新增无参全量 refresh()", () => {
	const allowed = new Set(["app/router.tsx", "shared/api/query.ts", "widgets/care/ui/Updates.tsx"]);
	const unexpected: string[] = [];
	for (const file of globSync("**/*.{ts,tsx}", { cwd: adminDir })) {
		if (allowed.has(file)) continue;
		const code = readFileSync(`${adminDir}${file}`, "utf8");
		if (/\brefresh\(\s*\)/.test(code)) unexpected.push(file);
	}
	assert.deepEqual(unexpected, []);
});
