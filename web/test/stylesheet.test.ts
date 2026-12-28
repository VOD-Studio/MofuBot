import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { compile } from "tailwindcss";
import { expand as run, type Tailwind } from "#admin/shared/lib/stylesheet.ts";
import { PARTS } from "#common/theme.ts";

const load: Tailwind = async () => ({
	compile,
	theme: readFileSync(new URL("../node_modules/tailwindcss/theme.css", import.meta.url), "utf8"),
});
const expand = (css: string) => run(css, PARTS, load);

test("网页上的写法搬到后台也能用", async () => {
	const css = await expand(
		"mofubot-widget::part(bubble):hover, ::part(send) { color: red }\nmofubot-widget { --mofubot-bg: #fff }",
	);
	assert.match(css, /\[part~="bubble"\]:hover, \[part~="send"\] \{/);
	assert.match(css, /:host \{\s*--mofubot-bg: #fff;/);
	assert.equal(await expand("  \n"), "");
});

test("@apply 展开成普通的 CSS，主题的颜色和深色也能用", async () => {
	const css = await expand('@import "tailwindcss";\n::part(bubble) { @apply rounded-lg bg-surface dark:bg-pink-400 }');
	assert.match(css, /border-radius: var\(--radius-lg\)/);
	assert.match(css, /background-color: var\(--mb-card\)/);
	assert.match(css, /:host\(\[data-theme="dark"\]\) &/);
	assert.match(css, /:root, :host \{[^}]*--radius-lg: 0\.5rem/);
	assert.doesNotMatch(css, /@apply|@import/);
});

test("阴影的初值不靠 Shadow DOM 里无效的 @property", async () => {
	const css = await expand("::part(bubble) { @apply shadow-md ring-2 }");
	assert.doesNotMatch(css, /@property|@supports \(\(-webkit/);
	const reset = /@layer properties \{\s*@media all \{\s*\*, ::before, ::after, ::backdrop \{([^}]*)\}/.exec(css)?.[1] ?? "";
	// 用到的每个 --tw- 变量都要有初值，少一个整条 box-shadow 就失效
	for (const [, name] of css.replace(reset, "").matchAll(/var\((--tw-[\w-]+)\)/g)) assert.ok(reset.includes(`${name}:`), name);
});

test("写错时说清是哪里", async () => {
	await assert.rejects(expand("::part(buble) { color: red }"), /没有叫“buble”的部位/);
	await assert.rejects(expand("::part(bubble) { @apply roundd-lg }"), /没有“roundd-lg”这个 Tailwind 类/);
	await assert.rejects(expand('@import "https://example.com/a.css";'), /不能用 @import 引用/);
});
