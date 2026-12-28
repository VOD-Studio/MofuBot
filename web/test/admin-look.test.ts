import assert from "node:assert/strict";
import { globSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { compile } from "tailwindcss";
import { expand } from "#admin/shared/lib/stylesheet.ts";
import { options, parse, write } from "#admin/widgets/admin-look/lib/file.ts";
import { ADMIN } from "#admin/widgets/admin-look/lib/place.ts";
import { BUILT_IN, written } from "#admin/widgets/admin-look/lib/tokens.ts";
import { PRESETS } from "#admin/widgets/admin-look/model/presets.ts";
import { DEFAULT, PARTS } from "#admin/widgets/admin-look/model/types.ts";
import { contrast } from "#common/theme.ts";

const read = (path: string) => readFileSync(new URL(path, import.meta.url), "utf8");
const tokens = read("../src/admin/shared/ui/tokens.css");
const styles = tokens + read("../src/admin/shared/ui/theme.css");

test("没有改过的外观什么都不写", () => {
	assert.equal(written({}), "");
	assert.equal(written(DEFAULT), "");
});

test("默认颜色和样式表里的一致，写出的变量都用得上", () => {
	for (const [name, [light, dark]] of Object.entries(BUILT_IN)) {
		const [, a, b] = new RegExp(`--${name}: light-dark\\((#\\w+), (#\\w+)\\)`).exec(tokens) ?? [];
		assert.deepEqual([a?.replace(/^#fff$/, "#ffffff"), b], [light, dark], name);
	}
	for (const { options } of Object.values(PRESETS))
		for (const [, name] of written({ ...options, motion: "off" }).matchAll(/[{;](--[\w-]+):/g))
			assert.ok(styles.includes(`${name}:`) || styles.includes(`var(${name},`), name);
});

test("只改浅色时，深色留着默认的", () => {
	assert.match(written({ light: { ...DEFAULT.light, card: "#fafafa" } }), /^html:root\{--card:light-dark\(#fafafa, #2a2438\)/);
	assert.match(written({ main: "#111111" }), /--plum:#fff/);
	assert.match(written({ main: "#ffd968" }), /--plum:#43355f/);
});

test("现成的风格里文字都看得清", () => {
	for (const [id, { options }] of Object.entries(PRESETS))
		for (const tint of [options.light, options.dark].filter((c) => c !== undefined))
			for (const text of [tint.ink, tint.mut]) assert.ok(contrast(text, tint.card) >= 4.5, `${id} ${text}`);
});

test("导出的能原样导入，不认识的内容不要", () => {
	const all = { ...DEFAULT, ...PRESETS.paper?.options };
	assert.deepEqual(parse(write(all, "a")), { options: all, css: "a" });
	assert.deepEqual(options({ main: "red;}", tone: 900, font: "comic", light: "x" }), DEFAULT);
	assert.throws(() => parse('{"mofubot_theme":1}'), /不是 MofuBot 后台的主题文件/);
});

test("部位换成的选择器在界面里都有，文档也写了", async () => {
	const src = new URL("../src/admin/", import.meta.url).pathname;
	const code = globSync("{app,shared}/**/*.{tsx,css}", { cwd: src })
		.map((file) => readFileSync(src + file, "utf8"))
		.join("\n");
	const docs = read("../../docs/operations.md");
	for (const [name, selector] of Object.entries(PARTS)) {
		assert.ok(docs.includes(`\`${name}\``), `文档里没有 ${name}`);
		for (const [, attribute = ""] of selector.matchAll(/\[(data-(?:part|slot)="[^"]+")\]/g))
			assert.ok(code.includes(attribute), attribute);
	}
	const load = async () => ({ compile, theme: read("../node_modules/tailwindcss/theme.css") });
	const css = await expand("::part(button-primary):hover { @apply bg-main rounded-full }", ADMIN, load);
	assert.match(css, /\[data-slot="button"\]\[data-variant="default"\]:hover \{/);
	assert.match(css, /background-color: var\(--hot\)/);
});
