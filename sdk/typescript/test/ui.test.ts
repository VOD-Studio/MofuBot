import assert from "node:assert/strict";
import { test } from "node:test";
import type { Node } from "../src/ui.ts";
import { posters, reader, sources } from "./ui-samples.ts";

/** 类型检查时已经核对过样例，这里确认能按 `type` 逐层分辨。 */
function titles(list: Node[]): string[] {
	return list.flatMap((n) => {
		switch (n.type) {
			case "text":
				return [n.text];
			case "press":
				return [n.label, ...titles(n.children)];
			case "split":
				return n.panes.flatMap((pane) => titles(pane.children));
			case "list":
				return n.items.map((item) => item.title);
			case "table":
				return n.rows.flatMap((row) => titles(row.cells));
			case "grid":
			case "dialog":
				return titles(n.children);
			default:
				return [];
		}
	});
}

test("组件树可以按类型读取", () => {
	assert.deepEqual(titles(posters.children), ["葬送的芙莉莲", "葬送的芙莉莲"]);
	assert.deepEqual(titles(reader.children), ["一条海底电缆是怎么修好的"]);
	assert.deepEqual(titles(sources.children), ["网线日报"]);
});
