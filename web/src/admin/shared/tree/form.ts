import { walk } from "./patch.ts";
import type { Field, Node, When } from "./types.ts";

export type Draft = Record<string, unknown>;

const same = (a: unknown, b: unknown) => a === b || String(a ?? "") === String(b ?? "");
/** 字段现在的值：改过的用改过的，没改过的用插件给的 */
export const valueIn = (field: Field, draft: Draft = {}) =>
	Object.hasOwn(draft, field.key) ? draft[field.key] : (field.value ?? (field.kind === "boolean" ? false : undefined));

/** 条件满足才显示 */
export function visible(when: When | undefined, fields: Field[], draft: Draft): boolean {
	if (!when) return true;
	const on = fields.find((f) => f.key === when.key);
	if (!on || !visible(on.when, fields, draft)) return false;
	const now = valueIn(on, draft);
	return (Array.isArray(now) ? now : [now]).some((v) => when.in.some((want) => same(v, want)));
}

/** 一张表单里的字段，不在界面里时为空 */
export function fieldsOf(nodes: Node[], id: string): Field[] | undefined {
	for (const node of walk(nodes))
		if (node.type === "form" && node.id === id) return [...walk(node.children)].filter((n) => n.type === "field");
}

/** 哪里填得不对 */
export type Wrong = { why: "required" } | { why: "min" | "max"; limit: number; text: boolean };

function check(field: Field, value: unknown): Wrong | undefined {
	const empty = value === undefined || value === null || value === "" || (Array.isArray(value) && value.length === 0);
	if (empty) return field.required ? { why: "required" } : undefined;
	if (field.required && field.kind === "boolean" && value !== true) return { why: "required" };
	const text = field.kind === "text" || field.kind === "long" || field.kind === "secret";
	if (!text && field.kind !== "number" && field.kind !== "multi") return;
	const size = text ? [...String(value)].length : Array.isArray(value) ? value.length : Number(value);
	if (field.min !== undefined && size < field.min) return { why: "min", limit: field.min, text };
	if (field.max !== undefined && size > field.max) return { why: "max", limit: field.max, text };
}

/** 要提交的值和填得不对的地方。没有显示的不提交 */
export function collect(fields: Field[], draft: Draft = {}) {
	const values: Draft = {};
	const wrong: Record<string, Wrong> = {};
	for (const field of fields) {
		if (!visible(field.when, fields, draft)) continue;
		const value = valueIn(field, draft);
		const error = check(field, value);
		if (error) wrong[field.key] = error;
		if (value !== undefined && value !== null) values[field.key] = value;
	}
	return { values, wrong };
}
