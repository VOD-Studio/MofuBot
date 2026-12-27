import assert from "node:assert/strict";
import { test } from "node:test";
import { latest, merge, parseIndex } from "../src/lib/plugin-index.ts";
import { NOTES } from "../src/lib/plugin-notes.ts";

const entry = (id: string) => ({ id, name: `${id} 的名字`, description: "说明", version: "1.0.0" });

test("目录里没见过的插件也列出来，用通用图标，排在最后", () => {
	const list = merge([entry("checkin")], parseIndex(JSON.stringify({ plugins: [entry("brand-new"), entry("weather")] })));
	assert.deepEqual(
		list.map((p) => p.id),
		["weather", "checkin", "brand-new"],
	);
	const fresh = list.at(-1);
	assert.equal(fresh?.kind, "其他");
	assert.deepEqual(fresh?.commands, []);
	assert.equal(fresh?.data, undefined);
	assert.ok(fresh?.icon);
});

test("与自带的插件标识相同时，只留自带的", () => {
	const list = merge([entry("poll")], [entry("poll")]);
	assert.equal(list.length, 1);
	assert.equal(list[0]?.official, false);
});

test("目录缺内容时指出是哪一项，不安全的主页地址不要", () => {
	assert.throws(() => parseIndex("{}"), /没有 plugins/);
	assert.throws(() => parseIndex(JSON.stringify({ plugins: [{ ...entry("rss"), name: "" }] })), /rss 缺少 name/);
	const [one] = parseIndex(JSON.stringify({ plugins: [{ ...entry("rss"), homepage: "javascript:alert(1)" }] }));
	assert.equal(one?.homepage, undefined);
});

test("图标的几段线拼在一起后，每段仍从自己的起点画起", () => {
	// Lucide 原来的 m4.93 4.93 1.41 1.41 后两个数是相对的，改成大写 M 时要补上 l
	for (const [id, { icon }] of Object.entries(NOTES))
		assert.doesNotMatch(icon, /M\s*-?[\d.]+(?:\s+|(?=-))-?[\d.]+(?:\s+|(?=-))-?[\d.]/, id);
});

test("名称和说明用中文，版本取最新的正式版", () => {
	const item = {
		...entry("weather"),
		name: "Weather",
		version: undefined,
		locales: { zh: { name: "天气", description: "查天气" } },
		versions: ["1.9.0", "2.0.0-beta.1", "1.10.0"].map((version) => ({ version })),
	};
	const [one] = parseIndex(JSON.stringify({ plugins: [item] }));
	assert.deepEqual([one?.name, one?.description, one?.version], ["天气", "查天气", "1.10.0"]);
	assert.equal(latest(["1.0.0-beta.1"]), "1.0.0-beta.1");
	assert.throws(() => parseIndex(JSON.stringify({ plugins: [{ ...item, versions: [] }] })), /缺少 version/);
});
