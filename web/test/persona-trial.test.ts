import assert from "node:assert/strict";
import { test } from "node:test";
import { anonymize } from "#admin/pages/robots/lib/trial.ts";

test("同题试聊遮住重叠别名、自称和带符号的名字，保留其余原话", () => {
	const masks = ["阿成", "阿成同学", "", " A.B ", "[兔]", "本兔"];
	assert.equal(anonymize("阿成同学：本兔不是 A0B，是 a.b！\n[兔]", masks), "…：…不是 A0B，是 …！\n…");
	assert.equal(anonymize("题目里没有名字", [" ", ""]), "题目里没有名字");
});
