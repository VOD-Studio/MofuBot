import type { RoomMemory } from "../model/types.ts";

/** 记忆里的一个人或一样东西 */
export interface Node {
	id: string;
	label: string;
	person: boolean;
	/** 相关的记忆编号 */
	memories: string[];
}
export interface Link {
	id: string;
	from: string;
	to: string;
	/** 把两边连起来的记忆编号 */
	memories: string[];
}
export interface Graph {
	nodes: Node[];
	links: Link[];
}
/** 中心点的位置，单位是像素 */
export interface Spot {
	x: number;
	y: number;
	scale: number;
	/** 和选中的那个没有关系，缩小了放在底边 */
	far?: boolean;
}
export type Spots = Map<string, Spot>;
export interface Room {
	w: number;
	h: number;
}

/** 再多就看不清了，只画联系最多的 */
const MAX = 22;
const GAP = 6;
/** 和边缘的距离 */
const EDGE = 8;
/** 每个节点平均要占自己几倍大的地方，才留得出连线 */
const LOOSE = 2.8;
/** 选中一个时，底边留给无关的那些 */
const SHELF = 26;
const CHIP = { w: 150, h: 54 };
const FOCUS = 1.25;
const FAR = 0.34;

const measure = (text: string) => [...text].reduce((sum, c) => sum + (c.charCodeAt(0) > 255 ? 15 : 9), 0);
/** 名字最多画这么宽，更长的截断 */
export const LABEL = 98;
export const size = (node: Pick<Node, "label" | "person">) => {
	const width = Math.min(measure(node.label), LABEL);
	return node.person ? { w: Math.max(48, width + 14), h: 66 } : { w: width + 26, h: 34 };
};

/** 把一个聊天室的记忆整理成关系图：人连着和他有关的东西，提到同一样东西的记忆由此相连。放不下时去掉联系少的 */
export function draw(memories: RoomMemory[], room: Room): Graph {
	const nodes = new Map<string, Node>();
	const people = new Map(memories.filter((m) => m.person).map((m) => [m.person_name, m.person]));
	const links = new Map<string, Link>();
	const touch = (id: string, label: string, person: boolean, memory: string) => {
		const node = nodes.get(id) ?? { id, label, person, memories: [] };
		if (!node.memories.includes(memory)) node.memories.push(memory);
		nodes.set(id, node);
		return id;
	};
	for (const m of memories) {
		const things = m.things.map((name) => {
			const person = people.get(name);
			return touch(person ? `p:${person}` : `t:${name}`, name, Boolean(person), m.id);
		});
		const all = [...new Set(m.person ? [touch(`p:${m.person}`, m.person_name, true, m.id), ...things] : things)];
		// 有主人公时都连到他身上，否则依次相连
		for (let i = 1; i < all.length; i++) {
			const [from, to] = [all[m.person ? 0 : i - 1] as string, all[i] as string];
			const id = [from, to].sort().join("\n");
			const link = links.get(id) ?? { id, from, to, memories: [] };
			link.memories.push(m.id);
			links.set(id, link);
		}
	}
	const degree = new Map<string, number>();
	for (const { from, to } of links.values()) for (const id of [from, to]) degree.set(id, (degree.get(id) ?? 0) + 1);
	const kept = new Map<string, Node>();
	let area = room.w * room.h;
	for (const node of [...nodes.values()].sort(
		(a, b) => (degree.get(b.id) ?? 0) - (degree.get(a.id) ?? 0) || b.memories.length - a.memories.length,
	)) {
		const { w, h } = size(node);
		area -= (w + GAP) * (h + GAP) * LOOSE;
		if (area < 0 || kept.size === MAX) break;
		kept.set(node.id, node);
	}
	return { nodes: [...kept.values()], links: [...links.values()].filter((l) => kept.has(l.from) && kept.has(l.to)) };
}

/** 和图里一个节点有关的记忆，提到一个人的名字也算和他有关 */
export function about(memories: RoomMemory[], id: string) {
	const name = id.startsWith("p:") ? memories.find((m) => `p:${m.person}` === id)?.person_name : id.slice(2);
	return name ? memories.filter((m) => `p:${m.person}` === id || m.things.includes(name)) : [];
}

/** 和一个节点直接相连的 */
export const near = ({ links }: Graph, id: string) =>
	new Set(links.flatMap((l) => (l.from === id ? [l.to] : l.to === id ? [l.from] : [])));

/** 换几个起点各排一次，留下连线最少交叉的 */
const TRIES = 10;

/** 平时的位置：相连的靠近，互不重叠。同样的图总是排成同样的样子 */
export function arrange({ nodes, links }: Graph, room: Room): Spots {
	/** 相连的大约隔这么远 */
	const reach = Math.sqrt((room.w * room.h) / Math.max(1, nodes.length)) * 0.72;
	let best = { mess: Number.POSITIVE_INFINITY, boxes: new Map<string, Box>() };
	for (let turn = 0; turn < TRIES && best.mess > 0; turn++) {
		const boxes = new Map(
			nodes.map((node, i) => {
				// 黄金角螺旋，起点均匀又不重合
				const at = (i * (turn + 1) + turn * 3) % nodes.length;
				const angle = i * 2.399963 + turn * 0.7;
				const far = Math.sqrt((at + 0.3) / nodes.length) / 2.2;
				return [node.id, box(node, room.w * (0.5 + Math.cos(angle) * far), room.h * (0.5 + Math.sin(angle) * far))];
			}),
		);
		const wires = links.map(({ from, to }) => [boxes.get(from) as Box, boxes.get(to) as Box] as const);
		spread([...boxes.values()], wires, room, reach);
		settle([...boxes.values()], room);
		const mess = tangles(wires, [...boxes.values()]);
		if (mess < best.mess) best = { mess, boxes };
	}
	return new Map([...best.boxes].map(([id, { x, y }]) => [id, { x, y, scale: 1 }]));
}

/** 有多乱：连线两两交叉算一处，从别的节点底下穿过算两处 */
function tangles(wires: (readonly [Box, Box])[], boxes: Box[]) {
	const turn = (a: Box, b: Box, c: Box) => Math.sign((b.x - a.x) * (c.y - a.y) - (b.y - a.y) * (c.x - a.x));
	let count = 0;
	wires.forEach(([a, b], i) => {
		for (const [c, d] of wires.slice(i + 1)) {
			if (a === c || a === d || b === c || b === d) continue;
			if (turn(a, b, c) !== turn(a, b, d) && turn(c, d, a) !== turn(c, d, b)) count++;
		}
		const [dx, dy] = [b.x - a.x, b.y - a.y];
		for (const o of boxes) {
			if (o === a || o === b) continue;
			const along = Math.min(1, Math.max(0, ((o.x - a.x) * dx + (o.y - a.y) * dy) / (dx * dx + dy * dy || 1)));
			if (Math.abs(a.x + dx * along - o.x) < o.w / 2 && Math.abs(a.y + dy * along - o.y) < o.h / 2) count += 2;
		}
	});
	return count;
}

/** 选中一个之后的位置：它在中间，有关的围着它，其余的缩小了退到底边 */
export function focus(graph: Graph, spots: Spots, id: string, room: Room): Spots {
	const { nodes } = graph;
	const others = near(graph, id);
	const middle = spots.get(id) as Spot;
	const high = { w: room.w, h: room.h - SHELF };
	const center = { x: high.w / 2, y: high.h / 2 };
	const angle = (n: Node) => {
		const spot = spots.get(n.id) as Spot;
		return Math.atan2(spot.y - middle.y, spot.x - middle.x);
	};
	// 保持原来的方向，换位置时不会互相穿过去
	const ring = nodes.filter((n) => others.has(n.id)).sort((a, b) => angle(a) - angle(b));
	const boxes = new Map<string, Box>();
	for (const node of nodes) if (node.id === id) boxes.set(id, { ...box(node, center.x, center.y, FOCUS), fixed: true });
	// 围着的太多时一起缩小一些
	const need = ring.reduce((sum, n) => sum + (size(n).w + GAP) * (size(n).h + GAP), 0) * LOOSE;
	const free = high.w * high.h - CHIP.w * CHIP.h - size(nodes.find((n) => n.id === id) as Node).w * 66 * FOCUS ** 2;
	const scale = Math.min(1, Math.max(0.6, Math.sqrt(free / need)));
	ring.forEach((node, i) => {
		const turn = (i / ring.length) * Math.PI * 2 - Math.PI + (ring[0] ? angle(ring[0]) + Math.PI : 0);
		boxes.set(node.id, box(node, center.x + Math.cos(turn) * high.w * 0.34, center.y + Math.sin(turn) * high.h * 0.36, scale));
	});
	// 左上角写着“只看谁”，不要挡住
	const chip = { x: CHIP.w / 2, y: CHIP.h / 2, ...CHIP, fixed: true };
	settle([...boxes.values(), chip], high);
	const out: Spots = new Map([...boxes].map(([key, { x, y }]) => [key, { x, y, scale: key === id ? FOCUS : scale }]));
	const rest = nodes.filter((n) => !boxes.has(n.id)).sort((a, b) => (spots.get(a.id)?.x ?? 0) - (spots.get(b.id)?.x ?? 0));
	rest.forEach((node, i) => {
		out.set(node.id, { x: (room.w * (i + 1)) / (rest.length + 1), y: room.h - SHELF / 2, scale: FAR, far: true });
	});
	return out;
}

interface Box extends Room {
	x: number;
	y: number;
	fixed?: boolean;
}
const box = (node: Node, x: number, y: number, scale = 1): Box => {
	const { w, h } = size(node);
	return { x, y, w: w * scale, h: h * scale };
};

/** 都互相推开，相连的互相拉近，每一步能走的距离越来越短，最后停在受力平衡的地方 */
function spread(boxes: Box[], wires: (readonly [Box, Box])[], room: Room, reach: number) {
	const STEPS = 200;
	for (let step = 0; step < STEPS; step++) {
		const limit = (room.w / 8) * (1 - step / STEPS) + 0.5;
		const force = new Map(boxes.map((b) => [b, { x: (room.w / 2 - b.x) * 0.12, y: (room.h / 2 - b.y) * 0.12 }]));
		const push = (a: Box, b: Box, strength: (distance: number) => number) => {
			const [dx, dy] = [b.x - a.x || 0.1, b.y - a.y || 0.1];
			const distance = Math.hypot(dx, dy);
			const by = strength(distance) / distance;
			const [p, q] = [force.get(a), force.get(b)];
			if (!p || !q) return;
			p.x -= dx * by;
			p.y -= dy * by;
			q.x += dx * by;
			q.y += dy * by;
		};
		boxes.forEach((a, i) => {
			for (const b of boxes.slice(i + 1)) push(a, b, (d) => reach ** 2 / d);
		});
		for (const [a, b] of wires) push(a, b, (d) => -(d ** 2) / reach);
		for (const [b, { x, y }] of force) {
			const far = Math.hypot(x, y) || 1;
			b.x += (x / far) * Math.min(far, limit);
			b.y += (y / far) * Math.min(far, limit);
			keepIn(b, room);
		}
	}
}

const keepIn = (b: Box, room: Room) => {
	b.x = Math.min(room.w - EDGE - b.w / 2, Math.max(EDGE + b.w / 2, b.x));
	b.y = Math.min(room.h - EDGE - b.h / 2, Math.max(EDGE + b.h / 2, b.y));
};

/** 把重叠的推开，也不让它们出界 */
function settle(boxes: Box[], room: Room) {
	const pairs = boxes.flatMap((a, i) => boxes.slice(i + 1).map((b) => [a, b] as const));
	for (let step = 0; step < 600; step++) {
		let clash = false;
		for (const [a, b] of pairs) clash = apart(a, b) || clash;
		for (const b of boxes) if (!b.fixed) keepIn(b, room);
		if (!clash) return;
	}
}

/** 两个往相反的方向移，固定的不动，另一个多移一倍 */
function shift(a: Box, b: Box, x: number, y: number) {
	if (!a.fixed) {
		a.x -= b.fixed ? x * 2 : x;
		a.y -= b.fixed ? y * 2 : y;
	}
	if (!b.fixed) {
		b.x += a.fixed ? x * 2 : x;
		b.y += a.fixed ? y * 2 : y;
	}
}

/** 重叠时沿重叠较少的方向推开 */
function apart(a: Box, b: Box) {
	const x = (a.w + b.w) / 2 + GAP - Math.abs(b.x - a.x);
	const y = (a.h + b.h) / 2 + GAP - Math.abs(b.y - a.y);
	if (x <= 0 || y <= 0) return false;
	if (x < y) shift(a, b, (Math.sign(b.x - a.x) || 1) * (x / 2), 0);
	else shift(a, b, 0, (Math.sign(b.y - a.y) || 1) * (y / 2));
	return true;
}
