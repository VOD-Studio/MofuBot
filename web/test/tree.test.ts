import assert from "node:assert/strict";
import { test } from "node:test";
import { collect, fieldsOf } from "../src/admin/shared/tree/form.ts";
import { patch } from "../src/admin/shared/tree/patch.ts";
import { amended, follow, keyOf, routeOf, searchOf } from "../src/admin/shared/tree/route.ts";
import type { Node, View } from "../src/admin/shared/tree/types.ts";

const view: View = {
	children: [
		{ type: "stack", id: "a", children: [{ type: "text", id: "t", text: "旧" }] },
		{ type: "table", id: "b", columns: [], rows: [{ key: "1", cells: [{ type: "text", id: "cell", text: "旧" }] }] },
		{ type: "button", id: "c", label: "", action: { do: "x", args: { type: "text", id: "t" } } },
	],
};
const text = (id: string, text: string): Node => ({ type: "text", id, text });

test("按 id 局部更新，没动到的不变", () => {
	const next = patch(view, [
		{ op: "replace", id: "cell", nodes: [text("cell", "新")] },
		{ op: "append", id: "a", nodes: [text("z", "后")] },
		{ op: "prepend", id: "a", nodes: [text("y", "前")] },
		{ op: "remove", id: "t" },
	]);
	assert.deepEqual(next.children[0], { type: "stack", id: "a", children: [text("y", "前"), text("z", "后")] });
	assert.deepEqual((next.children[1] as { rows: unknown }).rows, [{ key: "1", cells: [text("cell", "新")] }]);
	assert.equal(next.children[2], view.children[2], "操作的参数不是节点");
	assert.equal(patch(view, [{ op: "remove", id: "没有" }]), view);
	const barred = { ...view, tools: [text("now", "旧")] };
	assert.deepEqual(patch(barred, [{ op: "replace", id: "now", nodes: [text("now", "新")] }]).tools, [text("now", "新")]);
});

test("地址里只留认识的", () => {
	assert.deepEqual(searchOf({ at: "/show/1", q: { day: "6", n: 3, empty: "" }, x: 1 }), { at: "/show/1", q: { day: "6" } });
	assert.deepEqual(searchOf({ at: "//evil", q: "day" }), { at: "//evil" });
	assert.deepEqual(routeOf({}), { path: "/", query: {} });
	assert.deepEqual(follow("/show/4?tab=note"), { path: "/show/4", query: { tab: "note" } });
	assert.deepEqual(amended({ path: "/", query: { page: "3", tag: "a" } }, { tag: "", day: "6" }, ["page"]).query, { day: "6" });
	assert.equal(keyOf({ path: "/", query: { b: "1", a: "2" } }), keyOf({ path: "/", query: { a: "2", b: "1" } }));
});

test("条件不满足的不提交，填得不对的说明原因", () => {
	const nodes: Node[] = [
		{
			type: "form",
			id: "f",
			children: [
				{ type: "field", key: "kind", kind: "select", label: "", value: "feed" },
				{ type: "field", key: "url", kind: "text", label: "", required: true, when: { key: "kind", in: ["feed"] } },
				{ type: "field", key: "days", kind: "number", label: "", value: 9, max: 7, when: { key: "kind", in: ["cron"] } },
				{ type: "field", key: "at", kind: "text", label: "", required: true, when: { key: "days", in: [9] } },
			],
		},
	];
	const fields = fieldsOf(nodes, "f") ?? [];
	assert.equal(fields.length, 4);
	assert.equal(fieldsOf(nodes, "g"), undefined);
	assert.deepEqual(collect(fields), { values: { kind: "feed" }, wrong: { url: { why: "required" } } });
	assert.deepEqual(collect(fields, { kind: "cron", url: "x", at: "8" }), {
		values: { kind: "cron", days: 9, at: "8" },
		wrong: { days: { why: "max", limit: 7, text: false } },
	});
});
