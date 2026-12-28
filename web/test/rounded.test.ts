import assert from "node:assert/strict";
import { test } from "node:test";
import { rounded } from "../rounded.ts";

test("圆角乘上倍数，圆的、线条端头和别的长度不动", () => {
	assert.equal(rounded(".a{border-radius:18px;width:18px}"), ".a{border-radius:calc(18px * var(--round));width:18px}");
	assert.equal(
		rounded(".a{border-top-left-radius:var(--radius-2xl)}"),
		".a{border-top-left-radius:calc(var(--radius-2xl) * var(--round))}",
	);
	assert.equal(
		rounded(".a{border-radius:6px 22.5px 0}"),
		".a{border-radius:calc(6px * var(--round)) calc(22.5px * var(--round)) 0}",
	);
	for (const css of [
		".a{border-radius:50%}",
		".a{border-radius:999px}",
		".a{border-radius:3.40282e38px}",
		".a{border-radius:3px}",
		".a{border-radius:inherit}",
		".a{--border-radius:18px}",
	])
		assert.equal(rounded(css), css);
});
