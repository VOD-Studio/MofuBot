import type { Node, Op, View } from "./types.ts";

/** 里面不会有节点，插件放什么都不看 */
const OPAQUE = new Set(["action", "args", "back", "bulk", "change", "menu", "order", "retry", "stop", "submit", "value"]);

const isNode = (v: unknown): v is Node & { id?: string; children?: Node[] } =>
	typeof v === "object" && v !== null && "type" in v && typeof v.type === "string";

/** 依次走过树里的每个节点 */
export function* walk(value: unknown): Generator<Node> {
	if (Array.isArray(value)) for (const v of value) yield* walk(v);
	else if (typeof value === "object" && value !== null) {
		if (isNode(value)) yield value;
		for (const [key, v] of Object.entries(value)) if (typeof v === "object" && !OPAQUE.has(key)) yield* walk(v);
	}
}

function edit(value: unknown, op: Op): unknown {
	if (Array.isArray(value)) {
		let changed = false;
		const out = value.flatMap((v) => {
			if (isNode(v) && v.id === op.id) {
				changed = true;
				const added = op.nodes ?? [];
				if (op.op === "replace") return added;
				if (op.op === "remove") return [];
				const now = v.children ?? [];
				return [{ ...v, children: op.op === "append" ? [...now, ...added] : [...added, ...now] }];
			}
			const next = edit(v, op);
			changed ||= next !== v;
			return [next];
		});
		return changed ? out : value;
	}
	if (typeof value !== "object" || value === null) return value;
	let out: Record<string, unknown> | undefined;
	for (const [key, v] of Object.entries(value)) {
		if (typeof v !== "object" || OPAQUE.has(key)) continue;
		const next = edit(v, op);
		if (next !== v) out = { ...(out ?? value), [key]: next };
	}
	return out ?? value;
}

/** 一个界面里的所有节点，标题栏里的也算 */
export const nodesOf = (view?: View): Node[] => (view ? [...(view.tools ?? []), ...view.children] : []);

/** 按 id 局部更新，没有这个 id 时不变。没有动到的部分还是原来的对象 */
export function patch(view: View, ops: Op[] = []): View {
	let { children, tools } = view;
	for (const op of ops) {
		children = edit(children, op) as Node[];
		tools = edit(tools, op) as Node[] | undefined;
	}
	return children === view.children && tools === view.tools ? view : { ...view, children, tools };
}
