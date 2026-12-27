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
/** 中心点的位置。放大到 1 倍时，单位是像素 */
export interface Spot {
	x: number;
	y: number;
}
export type Spots = Map<string, Spot>;
export interface Room {
	w: number;
	h: number;
}
export interface Box extends Room, Spot {
	fixed?: boolean;
}
/** 盖在画面一角的按钮，连同边距占的大小 */
export interface Corner extends Room {
	right?: boolean;
	bottom?: boolean;
}

const GAP = 6;
/** 和边缘的距离 */
export const EDGE = 8;
/** 每个节点平均要占自己几倍大的地方，才留得出连线 */
const LOOSE = 2.8;
/** 东西很少时也不挤在一起 */
const LEAST = 90_000;
/** 宽和高的比，竖着的画面里另排一次 */
const SHAPE = { wide: 1.4, tall: 0.62 };
/** 选中的那个大一些 */
export const PICKED = 1.18;

const measure = (text: string) => [...text].reduce((sum, c) => sum + (c.charCodeAt(0) > 255 ? 15 : 9), 0);
/** 名字最多画这么宽，更长的截断 */
export const LABEL = 98;
export const size = (node: Pick<Node, "label" | "person">) => {
	const width = Math.min(measure(node.label), LABEL);
	return node.person ? { w: Math.max(48, width + 14), h: 66 } : { w: width + 26, h: 34 };
};

/** 把一个聊天室的记忆整理成关系图：人连着和他有关的东西，提到同一样东西的记忆由此相连 */
export function draw(memories: RoomMemory[]): Graph {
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
	return { nodes: [...nodes.values()], links: [...links.values()] };
}

/** 和图里一个节点有关的记忆，提到一个人的名字也算和他有关 */
export function about(memories: RoomMemory[], id: string) {
	const name = id.startsWith("p:") ? memories.find((m) => `p:${m.person}` === id)?.person_name : id.slice(2);
	return name ? memories.filter((m) => `p:${m.person}` === id || m.things.includes(name)) : [];
}

/** 和一个节点直接相连的 */
export const near = ({ links }: Graph, id: string) =>
	new Set(links.flatMap((l) => (l.from === id ? [l.to] : l.to === id ? [l.from] : [])));

/** 换几个起点各排一次，留下连线最少交叉的。东西很多时少试几次 */
const TRIES = 10;
const EFFORT = 400;
const STEPS = 200;
/** 多于这么多个时，互相推开只算附近的 */
const MANY = 80;

/** 平时的位置：相连的靠近，放大到 1 倍时名字互不重叠。同样的图总是排成同样的样子 */
export function arrange({ nodes, links }: Graph, shape: keyof typeof SHAPE = "wide"): Spots {
	const area = Math.max(LEAST, footprint(nodes));
	const world = { w: Math.sqrt(area * SHAPE[shape]), h: Math.sqrt(area / SHAPE[shape]) };
	/** 相连的大约隔这么远 */
	const reach = Math.sqrt(area / Math.max(1, nodes.length)) * 0.72;
	const tries = Math.max(1, Math.min(TRIES, Math.floor(EFFORT / Math.max(1, nodes.length))));
	let best = { mess: Number.POSITIVE_INFINITY, boxes: new Map<string, Box>() };
	for (let turn = 0; turn < tries && best.mess > 0; turn++) {
		const boxes = new Map(
			nodes.map((node, i) => {
				// 黄金角螺旋，起点均匀又不重合
				const at = (i * (turn + 1) + turn * 3) % nodes.length;
				const angle = i * 2.399963 + turn * 0.7;
				const far = Math.sqrt((at + 0.3) / nodes.length) / 2.2;
				return [node.id, box(node, world.w * (0.5 + Math.cos(angle) * far), world.h * (0.5 + Math.sin(angle) * far))];
			}),
		);
		const wires = links.map(({ from, to }) => [boxes.get(from) as Box, boxes.get(to) as Box] as const);
		spread([...boxes.values()], wires, world, reach);
		settle([...boxes.values()]);
		if (tries === 1) return centers(boxes);
		const mess = tangles(wires, [...boxes.values()]);
		if (mess < best.mess) best = { mess, boxes };
	}
	return centers(best.boxes);
}
const centers = (boxes: Map<string, Box>): Spots => new Map([...boxes].map(([id, { x, y }]) => [id, { x, y }]));
/** 这些节点一共要占多大的地方 */
const footprint = (nodes: Node[]) =>
	nodes.reduce((sum, node) => {
		const { w, h } = size(node);
		return sum + (w + GAP) * (h + GAP) * LOOSE;
	}, 0);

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

/**
 * 选中一个之后的位置：它留在原处，有关的围着它。free 是画面里能用的地方。
 * 围着的太多、放不下时占的地方会比画面大，k 是正好都看得见的倍数
 */
export function surround({ nodes, links }: Graph, spots: Spots, id: string, free: Room, corners: Corner[]) {
	const others = near({ nodes, links }, id);
	const middle = spots.get(id) ?? { x: 0, y: 0 };
	const angle = (n: Node) => {
		const spot = spots.get(n.id) ?? middle;
		return Math.atan2(spot.y - middle.y, spot.x - middle.x);
	};
	// 保持原来的方向，换位置时不会互相穿过去
	const ring = nodes.filter((n) => others.has(n.id)).sort((a, b) => angle(a) - angle(b));
	const used = corners.reduce((sum, { w, h }) => sum + w * h, 0);
	const grow = Math.max(1, Math.sqrt((footprint(ring) + used) / (free.w * free.h)));
	const space = { w: free.w * grow, h: free.h * grow };
	const center = { x: space.w / 2, y: space.h / 2 };
	const reach = { x: Math.min(center.x - 66, 300 * grow), y: Math.min(center.y - 50, 235 * grow) };
	const from = ring[0] ? angle(ring[0]) : 0;
	const boxes = new Map(
		ring.map((node, i) => {
			const turn = from + (i / ring.length) * Math.PI * 2;
			const far = ring.length > 9 && i % 2 ? 0.62 : 1;
			return [node.id, box(node, center.x + Math.cos(turn) * reach.x * far, center.y + Math.sin(turn) * reach.y * far)];
		}),
	);
	const self = nodes.find((n) => n.id === id);
	if (self) boxes.set(id, { ...box(self, center.x, center.y, PICKED), fixed: true });
	settle([...boxes.values(), ...corners.map((c) => corner(c, space, grow))], space);
	const around: Spots = new Map(
		[...boxes].map(([key, { x, y }]) => [key, { x: middle.x + x - center.x, y: middle.y + y - center.y }]),
	);
	return { spots: around, k: 1 / grow };
}

/** 角上的按钮在画面里盖住的地方 */
export const corner = ({ w, h, right, bottom }: Corner, room: Room, scale = 1): Box => ({
	x: right ? room.w - (w * scale) / 2 : (w * scale) / 2,
	y: bottom ? room.h - (h * scale) / 2 : (h * scale) / 2,
	w: w * scale,
	h: h * scale,
	fixed: true,
});

const box = (node: Node, x: number, y: number, scale = 1): Box => {
	const { w, h } = size(node);
	return { x, y, w: w * scale, h: h * scale };
};

/**
 * 都互相推开，相连的互相拉近，每一步能走的距离越来越短，最后停在受力平衡的地方。
 * 要算很多次，所以用数组下标，不在循环里新建对象；离得远的推不动，只算同一格和旁边几格里的
 */
function spread(boxes: Box[], wires: (readonly [Box, Box])[], room: Room, reach: number) {
	const n = boxes.length;
	const index = new Map(boxes.map((b, i) => [b, i]));
	const ends = wires.map(([a, b]) => [index.get(a) as number, index.get(b) as number] as const);
	const at = (list: Float64Array, i: number) => list[i] as number;
	const [x, y] = [Float64Array.from(boxes, (b) => b.x), Float64Array.from(boxes, (b) => b.y)];
	const [fx, fy] = [new Float64Array(n), new Float64Array(n)];
	const push = (i: number, j: number, dx: number, dy: number, by: number) => {
		fx[i] = at(fx, i) - dx * by;
		fy[i] = at(fy, i) - dy * by;
		fx[j] = at(fx, j) + dx * by;
		fy[j] = at(fy, j) + dy * by;
	};
	const cell = reach * (n > MANY ? 2.5 : 100);
	const columns = Math.floor(room.w / cell) + 1;
	const cells = new Int32Array(columns * (Math.floor(room.h / cell) + 1));
	/** 同一格里的下一个 */
	const next = new Int32Array(n);
	const rows = cells.length / columns;
	const inside = (value: number, count: number) => Math.min(count - 1, Math.max(0, Math.floor(value / cell)));
	const where = (i: number) => inside(at(y, i), rows) * columns + inside(at(x, i), columns);
	// 往中间拉。不设边框，否则都贴着边排成直线；要想排成宽的，上下就拉得紧一些
	const shape = (room.w / room.h) ** 0.8;
	// 只和附近的互相推开时，合起来的推力小，拉得也要轻
	const center = n > MANY ? 0.3 : 1;
	const pull = { x: center / shape, y: center * shape };
	for (let step = 0; step < STEPS; step++) {
		const limit = (room.w / 8) * (1 - step / STEPS) + 0.5;
		for (let i = 0; i < n; i++) {
			fx[i] = (room.w / 2 - at(x, i)) * pull.x;
			fy[i] = (room.h / 2 - at(y, i)) * pull.y;
		}
		cells.fill(-1);
		for (let i = 0; i < n; i++) {
			const own = where(i);
			const column = own % columns;
			for (let row = own - column - columns; row <= own - column + columns; row += columns)
				for (let c = Math.max(0, column - 1); c <= Math.min(columns - 1, column + 1); c++)
					for (let j = cells[row + c] ?? -1; j >= 0; j = next[j] as number) {
						const dx = at(x, j) - at(x, i) || 0.1;
						const dy = at(y, j) - at(y, i) || 0.1;
						push(i, j, dx, dy, reach ** 2 / (dx * dx + dy * dy));
					}
			next[i] = cells[own] as number;
			cells[own] = i;
		}
		for (const [i, j] of ends) {
			const dx = at(x, j) - at(x, i) || 0.1;
			const dy = at(y, j) - at(y, i) || 0.1;
			push(i, j, dx, dy, -Math.hypot(dx, dy) / reach);
		}
		boxes.forEach((b, i) => {
			const far = Math.hypot(at(fx, i), at(fy, i)) || 1;
			b.x += (at(fx, i) / far) * Math.min(far, limit);
			b.y += (at(fy, i) / far) * Math.min(far, limit);
			x[i] = b.x;
			y[i] = b.y;
		});
	}
}

const keepIn = (b: Box, room: Room) => {
	b.x = Math.min(room.w - EDGE - b.w / 2, Math.max(EDGE + b.w / 2, b.x));
	b.y = Math.min(room.h - EDGE - b.h / 2, Math.max(EDGE + b.h / 2, b.y));
};

/** 把重叠的推开。有 room 时也不让它们出界 */
function settle(boxes: Box[], room?: Room) {
	const order = [...boxes];
	const widest = Math.max(0, ...boxes.map((b) => b.w));
	for (let step = 0; step < 600; step++) {
		let clash = false;
		order.sort((a, b) => a.x - b.x);
		for (const [i, a] of order.entries())
			for (let j = i + 1; j < order.length; j++) {
				const b = order[j] as Box;
				// 从左到右排着，再往右的都碰不到了
				if (b.x - a.x > widest + GAP) break;
				clash = apart(a, b) || clash;
			}
		if (room) for (const b of boxes) if (!b.fixed) keepIn(b, room);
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
