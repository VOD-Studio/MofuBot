import assert from "node:assert/strict";
import { globSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { contrast, DEFAULT, PARTS } from "#common/theme.ts";
import { themed } from "#widget/shared/themed.ts";

const read = (path: string) => readFileSync(new URL(path, import.meta.url), "utf8");

test("没有改过的主题只写主题色，窗口和以前一样", () => {
	assert.equal(themed("#ff9dbb"), ":host{--config-accent:#ff9dbb}");
	assert.equal(themed("#ff9dbb", DEFAULT), themed("#ff9dbb"));
});

test("深浅两套颜色分开写，互不影响", () => {
	const css = themed("#ff9dbb", { light: { ...DEFAULT.light, background: "#ffffff" } });
	assert.match(css, /:host\(:not\(\[data-theme="dark"\]\)\)\{--config-bg:#ffffff/);
	assert.doesNotMatch(css, /:host\(\[data-theme="dark"\]\)/);
});

test("原样使用主题色时，按钮上的字挑看得清的", () => {
	assert.match(themed("#1f2937", { exact: true }), /--config-on-accent:#fff/);
	assert.match(themed("#ffd968", { exact: true }), /--config-on-accent:#43355f/);
	assert.equal(Math.round(contrast("#000000", "#ffffff")), 21);
});

test("主题写出的变量，窗口的样式表都用到了", () => {
	const style = read("../src/widget/app/style.css");
	const everything = themed("#112233", {
		...DEFAULT,
		exact: true,
		font: "serif",
		radius: 8,
		round: 50,
		pattern: "grid",
		bubble: "round",
		surface: "line",
		icons: "line",
		motion: "off",
		light: { background: "#ffffff", surface: "#ffffff", text: "#000000", muted: "", mine: "#eeeeee" },
		dark: { background: "#000000", surface: "", text: "", muted: "#999999", mine: "" },
	});
	for (const [, name] of everything.matchAll(/(--config-[\w-]+):/g)) assert.ok(style.includes(`var(${name},`), name);
	for (const [, name] of style.matchAll(/var\((--mb-[\w-]+)\)/g)) assert.ok(style.includes(`${name}:`), `${name} 没有定义`);
});

test("界面上的部位、名单和文档一致", () => {
	const src = new URL("../src/widget/", import.meta.url).pathname;
	const used = new Set<string>();
	for (const file of globSync("**/*.tsx", { cwd: src }))
		for (const [, names = ""] of readFileSync(src + file, "utf8").matchAll(/\spart="([^"]+)"/g))
			for (const name of names.split(" ")) used.add(name);
	assert.deepEqual([...used].sort(), [...PARTS].sort());
	const docs = read("../../docs/widget.md");
	for (const name of PARTS) assert.ok(docs.includes(`\`${name}\``), `文档里没有 ${name}`);
});
