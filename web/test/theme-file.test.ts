import assert from "node:assert/strict";
import { test } from "node:test";
import { parse, write } from "#admin/widgets/site-look/lib/file.ts";
import { applied, PRESETS } from "#admin/widgets/site-look/model/presets.ts";
import { contrast, DEFAULT } from "#common/theme.ts";

const base = { ...DEFAULT, css: "::part(bubble) { color: red }", style: "[part] {}" };

test("导出的主题导入后一样，展开过的样式要重新得到", () => {
	const theme = applied(base, PRESETS.paper as (typeof PRESETS)[string]);
	assert.deepEqual(parse(write("#112233", theme)), { color: "#112233", theme: { ...theme, style: "" } });
	assert.equal(theme.css, base.css);
});

test("只取认识的项，不对的用默认值", () => {
	const { theme } = parse(
		JSON.stringify({
			mofubot_theme: 1,
			color: "#112233",
			theme: { font: "comic", radius: 9999, round: "0", light: { text: "red" }, style: "*{}", extra: 1, pattern: "grid" },
		}),
	);
	assert.deepEqual(theme, { ...DEFAULT, pattern: "grid", css: "", style: "" });
	for (const text of ["", "[]", "null", "{}", '{"mofubot_theme":1,"color":"red"}'])
		assert.throws(() => parse(text), /不是 MofuBot 的主题文件/);
});

test("现成的风格里文字都看得清", () => {
	for (const [id, { theme }] of Object.entries(PRESETS))
		for (const { text, muted, background, surface, mine } of [theme.light, theme.dark].filter((p) => p !== undefined)) {
			for (const back of [background, surface, mine]) assert.ok(contrast(text, back) >= 4.5, `${id} ${text} ${back}`);
			for (const back of [background, surface]) assert.ok(contrast(muted, back) >= 4.5, `${id} ${muted} ${back}`);
		}
});
