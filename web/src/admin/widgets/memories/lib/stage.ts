import {
	arrange,
	type Box,
	type Corner,
	corner,
	EDGE,
	type Graph,
	type Link,
	type Node,
	near,
	PICKED,
	type Room,
	type Spot,
	type Spots,
	size,
	surround,
} from "./graph.ts";

/** 画面正中对着图上的哪一点，和放大的倍数。倍数只改变距离，文字的大小不变 */
export interface View extends Spot {
	k: number;
}
export interface Inset {
	t: number;
	r: number;
	b: number;
	l: number;
}
/** 画面四边让出来放别的东西的地方，和盖在角上的按钮 */
export interface Frame {
	inset: Inset;
	corners: Corner[];
	/** 下面另外让出画面高度的几成 */
	sheet?: number;
}
export const NO_INSET: Inset = { t: 0, r: 0, b: 0, l: 0 };
/** 全部显示着、放到最大、缩到最小 */
export interface Zoom {
	all: boolean;
	max: boolean;
	min: boolean;
}

/** 全部显示时最多放大到这么多，和用手能放大到的倍数 */
const FULL = 1.25;
const MAX = 1.9;
/** 可以比全部显示再缩小一点 */
const SPARE = 0.82;
/** 名字放不下时，人缩成小头像，东西缩成圆点 */
const DOT = { person: 28, thing: 12 };
/** 缩小到这么多以后，头像和圆点也跟着变小，不挤在一起。再小也有原来的三成 */
const ROOMY = 0.45;
const TINY = 0.3;
const shrink = (k: number) => Math.min(1, Math.max(TINY, k / ROOMY));
/** 全部显示时比这还小就看不清了：开始时停在这么大，对着联系最多的那个 */
const CLEAR = 0.34;
const START = 0.7;
/** 指针移动这么远才算拖动，否则算点一下 */
const SLACK = 5;
/** 缩放途中最快多久换一次名字，单位毫秒 */
const PAUSE = 120;

/** 没变时不写，免得白白重算样式 */
const mark = (el: HTMLElement, name: string, value: string) => {
	if (el.dataset[name] !== value) el.dataset[name] = value;
};

const overlap = (a: Box, b: Box, gap = 0) =>
	Math.abs(a.x - b.x) < (a.w + b.w) / 2 + gap && Math.abs(a.y - b.y) < (a.h + b.h) / 2 + gap;

/** 让所有节点都看得见的画面。四角的按钮会盖住谁时，试着往没有按钮的地方让一让 */
export function fit(boxes: Box[], room: Room, { inset, corners }: Frame): View {
	if (boxes.length === 0) return { x: 0, y: 0, k: 1 };
	const span = (k: number, at: (b: Box) => number, side: (b: Box) => number) => {
		let [from, to] = [Number.POSITIVE_INFINITY, Number.NEGATIVE_INFINITY];
		for (const b of boxes) {
			from = Math.min(from, at(b) * k - side(b) / 2);
			to = Math.max(to, at(b) * k + side(b) / 2);
		}
		return { size: to - from, middle: (from + to) / 2 / k };
	};
	const across = (k: number) =>
		span(
			k,
			(b) => b.x,
			(b) => b.w,
		);
	const down = (k: number) =>
		span(
			k,
			(b) => b.y,
			(b) => b.h,
		);
	const blocked = corners.map((c) => corner(c, room));
	const tallest = (bottom: boolean) => Math.max(0, ...corners.filter((c) => Boolean(c.bottom) === bottom).map((c) => c.h - EDGE));
	const widest = (right: boolean) => Math.max(0, ...corners.filter((c) => Boolean(c.right) === right).map((c) => c.w - EDGE));
	const [t, b, l, r] = [tallest(false), tallest(true), widest(false), widest(true)];
	const tries = corners.length > 0 ? [{}, { b }, { t }, { r }, { t, b }, { l, r }] : [{}];
	let best: { view: View; hidden: number } | undefined;
	for (const give of tries) {
		const own = { ...NO_INSET, ...give };
		const w = room.w - inset.l - inset.r - own.l - own.r - EDGE * 2;
		const h = room.h - inset.t - inset.b - own.t - own.b - EDGE * 2;
		let [low, high] = [0.02, FULL];
		if (across(high).size > w || down(high).size > h)
			for (let i = 0; i < 18; i++) {
				const k = (low + high) / 2;
				if (across(k).size > w || down(k).size > h) high = k;
				else low = k;
			}
		else low = high;
		const view = {
			k: low,
			x: across(low).middle - (own.l - own.r) / 2 / low,
			y: down(low).middle - (own.t - own.b) / 2 / low,
		};
		const middle = center(room, inset);
		const hidden = boxes.filter((it) => {
			const dot = { x: (it.x - view.x) * low + middle.x, y: (it.y - view.y) * low + middle.y, w: 24, h: 24 };
			return blocked.some((c) => overlap(c, dot));
		}).length;
		if (!best || hidden < best.hidden || (hidden === best.hidden && low > best.view.k)) best = { view, hidden };
	}
	return best?.view ?? { x: 0, y: 0, k: 1 };
}
const center = (room: Room, { t, r, b, l }: Inset): Spot => ({ x: (l + room.w - r) / 2, y: (t + room.h - b) / 2 });

type Named = Box & { id: string; person: boolean };
/**
 * 谁能写出名字。boxes 按重要程度排好，前面的先写，压住别人的名字、圆点或 blocked 时不写。must 里的总是写。
 * k 是放大的倍数，room 是名字不能伸出去的范围
 */
export function named(boxes: Named[], must: Set<string>, k: number, blocked: Box[] = [], room?: Room) {
	const out = new Set<string>();
	const taken: Box[] = [...blocked];
	const dots = boxes.map(({ x, y, person }) => {
		const side = (person ? DOT.person : DOT.thing) * shrink(k);
		return { x, y, w: side, h: side };
	});
	const outside = (b: Box) => room && (b.x < b.w / 2 || b.x > room.w - b.w / 2 || b.y < b.h / 2 || b.y > room.h - b.h / 2);
	boxes.forEach((b, i) => {
		const free =
			must.has(b.id) ||
			(!outside(b) && !taken.some((o) => overlap(o, b, 3)) && !dots.some((o, other) => other !== i && overlap(o, b, -2)));
		if (free) out.add(b.id);
		taken.push(free ? b : (dots[i] as Box));
	});
	return out;
}

/** 全部显示的画面：按名字的宽度留边，还是只按圆点留边、放得更大些，看哪种写得出更多名字 */
export function overview(boxes: Named[], room: Room, frame: Frame): View {
	const middle = center(room, frame.inset);
	const blocked = frame.corners.map((c) => corner(c, room));
	const loose = fit(boxes, room, frame);
	const tight = fit(
		boxes.map((b) => ({ ...b, w: DOT.person, h: DOT.person })),
		room,
		frame,
	);
	const count = ({ x, y, k }: View) =>
		named(
			boxes.map((b) => ({ ...b, x: (b.x - x) * k + middle.x, y: (b.y - y) * k + middle.y })),
			new Set(),
			k,
			blocked,
			room,
		).size;
	return count(loose) > count(tight) ? loose : tight;
}

type Shape = "wide" | "tall";
/** 每个节点平时的位置，拖过的留在拖到的地方。少了几个时其余的不动，多了新的才重新排 */
export class Homes {
	private made: Record<Shape, Spots> = { wide: new Map(), tall: new Map() };
	/** 返回的位置可以直接改，下次还是改过的样子 */
	of(graph: Graph, shape: Shape) {
		if (graph.nodes.some((n) => !this.made[shape].has(n.id))) this.made[shape] = arrange(graph, shape);
		return this.made[shape];
	}
}

interface Body extends Spot {
	node: Node;
	el: HTMLElement | undefined;
	w: number;
	h: number;
	home: Spot;
	to: Spot;
	vx: number;
	vy: number;
}
interface Wire {
	link: Link;
	el: HTMLElement | undefined;
	from: Body;
	to: Body;
}
interface Held {
	pointer: number;
	/** 拖着哪一个，空的是拖着整张图 */
	body?: Body;
	from: Spot;
	last: Spot;
	moved: boolean;
	/** 最近移动得多快，松手后接着滑一段 */
	speed: Spot;
	time: number;
}
export interface Events {
	onHover: (node: Node | undefined) => void;
	onZoom: (zoom: Zoom) => void;
	/** 点了空白的地方 */
	onEmpty: () => void;
}

/**
 * 关系图的画面：平移、缩放、拖动和动画。节点和连线的元素由外面画好交进来，
 * 这里每一帧直接改它们的位置，也用 data- 属性标出谁写名字、谁变淡，不经过 React
 */
export class Stage {
	on: Events;
	private root: HTMLElement;
	private homes: Homes;
	/** 没按 Ctrl 时滚轮也缩放。不行的时候滚轮留给页面滚动 */
	private wheel: () => boolean;
	private stop = new AbortController();
	private observer: ResizeObserver;
	private graph: Graph = { nodes: [], links: [] };
	private parts = new Map<string, HTMLElement>();
	private bodies = new Map<string, Body>();
	private wires: Wire[] = [];
	private room: Room = { w: 0, h: 0 };
	private given: Frame = { inset: NO_INSET, corners: [] };
	private view: View = { x: 0, y: 0, k: 1 };
	private goal: View = { x: 0, y: 0, k: 1 };
	/** 正显示着全部，画面大小变了也跟着变 */
	private whole = true;
	/** 选中一个之前看的地方，取消选中后回去 */
	private back: (View & { whole: boolean }) | null = null;
	/** 缩放时图上这一点不动：图上的位置和它离画面正中多远 */
	private anchor: { at: Spot; off: Spot } | null = null;
	private slide: Spot | null = null;
	private chosen = "";
	private hover = "";
	private lit = "";
	private pointers = new Map<number, Spot>();
	private held: Held | null = null;
	private pinch = 0;
	/** 最多缩小到这么多 */
	private least = 0;
	/** 刚拖完，接着来的点击不算 */
	private skip = false;
	private tick = 0;
	/** 上次决定谁写名字时的倍数和时间 */
	private written = 0;
	private named = 0;
	private zoom = "";

	constructor(root: HTMLElement, homes: Homes, wheel: () => boolean, on: Events) {
		this.root = root;
		this.homes = homes;
		this.wheel = wheel;
		this.on = on;
		const { signal } = this.stop;
		root.addEventListener("wheel", (e) => this.turn(e), { signal, passive: false });
		root.addEventListener("pointerdown", (e) => this.down(e), { signal });
		root.addEventListener("pointermove", (e) => this.move(e), { signal });
		root.addEventListener("pointerup", (e) => this.up(e, false), { signal });
		root.addEventListener("pointercancel", (e) => this.up(e, true), { signal });
		root.addEventListener("pointerover", (e) => e.pointerType === "mouse" && this.point(this.find(e.target)), { signal });
		root.addEventListener("pointerleave", () => this.point(undefined), { signal });
		root.addEventListener("keydown", (e) => this.key(e), { signal });
		root.addEventListener("dblclick", (e) => e.target === root && this.scale(1.8, this.locate(e)), { signal });
		root.addEventListener(
			"focusin",
			(e) => e.target instanceof Element && e.target.matches(":focus-visible") && this.show(e.target),
			{
				signal,
			},
		);
		root.addEventListener(
			"click",
			(e) => {
				// 键盘按下的不会是拖出来的
				if (this.skip && e.detail > 0) e.stopPropagation();
				else if (e.target === root) this.on.onEmpty();
				this.skip = false;
			},
			{ signal, capture: true },
		);
		this.observer = new ResizeObserver(() => this.measure());
		this.observer.observe(root);
	}

	end() {
		this.stop.abort();
		this.observer.disconnect();
		cancelAnimationFrame(this.tick);
	}

	/** 换成新的内容。留下来的从现在的位置移过去 */
	load(graph: Graph, parts: Map<string, HTMLElement>) {
		this.graph = graph;
		this.parts = parts;
		this.measure();
		if (this.room.w > 0) this.place(this.bodies.size === 0);
	}
	/** 选中一个，空的是都不选 */
	pick(id: string) {
		if (id === this.chosen) return;
		if (!this.chosen) this.back = { ...this.goal, whole: this.whole };
		this.chosen = id;
		if (!id && this.back) {
			const { whole, ...goal } = this.back;
			this.goal = goal;
			this.whole = whole;
			this.back = null;
		}
		this.arrange();
	}
	/** 四周让出的地方变了 */
	surround(frame: Frame) {
		this.given = frame;
		if (this.room.w > 0) this.arrange();
	}
	/** 列表里正指着的那条记忆，相关的亮起来 */
	light(memory: string) {
		this.lit = memory;
		this.shade();
	}
	/** 放大几倍。at 是画面里保持不动的那一点，默认是正中 */
	scale(times: number, at?: Spot) {
		const middle = center(this.room, this.frame.inset);
		const off = at ? { x: at.x - middle.x, y: at.y - middle.y } : { x: 0, y: 0 };
		this.anchor = { at: { x: this.view.x + off.x / this.view.k, y: this.view.y + off.y / this.view.k }, off };
		this.goal.k = Math.min(MAX, Math.max(this.least, this.goal.k * times));
		this.slide = null;
		this.whole = false;
		this.tell();
		this.go();
	}
	/** 全部显示 */
	all() {
		this.whole = true;
		this.anchor = null;
		this.slide = null;
		this.goal = this.fit();
		this.tell();
		this.go();
	}

	private get frame(): Frame {
		const { inset, corners, sheet = 0 } = this.given;
		return { inset: { ...inset, b: inset.b + this.room.h * sheet }, corners };
	}
	private fit() {
		const boxes = [...this.bodies.values()]
			.sort((a, b) => this.rank(b) - this.rank(a))
			.map(({ home, w, h, node }) => ({ x: home.x, y: home.y, w, h, id: node.id, person: node.person }));
		return overview(boxes, this.room, this.frame);
	}
	private measure() {
		const { offsetWidth: w, offsetHeight: h } = this.root;
		if (w === 0 || (w === this.room.w && h === this.room.h)) return;
		const first = this.room.w === 0;
		const turned = this.shape() !== this.shape({ w, h });
		this.room = { w, h };
		if (first || turned) this.place(true);
		else this.arrange(true);
	}
	private shape = ({ w, h }: Room = this.room): Shape => (h > w * 1.15 ? "tall" : "wide");
	private place(jump: boolean) {
		const homes = this.homes.of(this.graph, this.shape());
		const old = this.bodies;
		this.bodies = new Map(
			this.graph.nodes.map((node) => {
				const home = homes.get(node.id) ?? { x: 0, y: 0 };
				const { x, y } = (!jump && old.get(node.id)) || home;
				return [node.id, { node, el: this.parts.get(node.id), ...size(node), home, to: home, x, y, vx: 0, vy: 0 }];
			}),
		);
		this.wires = this.graph.links.flatMap((link) => {
			const [from, to] = [this.bodies.get(link.from), this.bodies.get(link.to)];
			return from && to ? [{ link, el: this.parts.get(link.id), from, to }] : [];
		});
		if (!this.bodies.has(this.chosen)) this.chosen = "";
		if (jump) this.start();
		this.arrange(jump);
	}
	/** 刚打开时看哪里 */
	private start() {
		const { k } = this.fit();
		const [hub] = [...this.bodies.values()].sort((a, b) => this.rank(b) - this.rank(a));
		this.whole = k >= CLEAR || !hub;
		if (hub && !this.whole) this.goal = { x: hub.home.x, y: hub.home.y, k: START };
	}
	/** 越重要的越先写名字 */
	private rank({ node }: Body) {
		return (node.person ? 40 : 0) + node.memories.length;
	}
	/** 决定每个该去哪里、画面对着哪里。jump 时直接到位 */
	private arrange(jump = false) {
		if (this.room.w === 0) return;
		for (const b of this.bodies.values()) b.to = b.home;
		const chosen = this.bodies.get(this.chosen);
		if (chosen) {
			const { inset, corners } = this.frame;
			const free = { w: Math.max(200, this.room.w - inset.l - inset.r), h: Math.max(140, this.room.h - inset.t - inset.b) };
			const homes: Spots = new Map([...this.bodies].map(([id, { home }]) => [id, home]));
			const { spots, k } = surround(this.graph, homes, this.chosen, free, corners);
			for (const [id, spot] of spots) {
				const body = this.bodies.get(id);
				if (body) body.to = spot;
			}
			this.goal = { x: chosen.home.x, y: chosen.home.y, k };
			this.whole = false;
		}
		const all = this.fit();
		this.least = Math.min(1, all.k * SPARE);
		if (this.whole) this.goal = all;
		this.anchor = null;
		this.slide = null;
		if (jump || this.still()) {
			this.view = { ...this.goal };
			for (const b of this.bodies.values()) Object.assign(b, { x: b.to.x, y: b.to.y, vx: 0, vy: 0 });
		}
		this.tell();
		this.name();
		this.shade();
		this.paint();
		this.go();
	}
	private still = () => matchMedia("(prefers-reduced-motion: reduce)").matches;
	private tell() {
		const zoom = { all: this.whole, max: this.goal.k >= MAX - 0.01, min: this.goal.k <= this.least * 1.01 };
		const key = JSON.stringify(zoom);
		if (key !== this.zoom) this.on.onZoom(zoom);
		this.zoom = key;
	}

	private find(target: EventTarget | null) {
		const el = target instanceof Element ? target.closest<HTMLElement>("[data-node]") : null;
		return el ? this.bodies.get(el.dataset.node ?? "") : undefined;
	}
	/** 指针在画面里的位置。打开的动画里画面是缩小着的 */
	private locate(e: MouseEvent): Spot {
		const box = this.root.getBoundingClientRect();
		const shrunk = box.width / this.root.offsetWidth || 1;
		return { x: (e.clientX - box.left) / shrunk, y: (e.clientY - box.top) / shrunk };
	}
	private point(body: Body | undefined) {
		const id = body?.node.id ?? "";
		if (this.held || id === this.hover) return;
		this.hover = id;
		this.on.onHover(body?.node);
		this.name();
		this.shade();
	}
	private turn(e: WheelEvent) {
		if (!e.ctrlKey && !this.wheel()) return;
		e.preventDefault();
		const by = Math.max(-120, Math.min(120, e.deltaMode ? e.deltaY * 30 : e.deltaY));
		this.scale(Math.exp(-by * (e.ctrlKey ? 0.01 : 0.0022)), this.locate(e));
	}
	private key(e: KeyboardEvent) {
		if (e.ctrlKey || e.metaKey || e.altKey) return;
		const step = { ArrowLeft: [70, 0], ArrowRight: [-70, 0], ArrowUp: [0, 70], ArrowDown: [0, -70] }[e.key];
		if (step) this.pan(step[0] as number, step[1] as number);
		else if (e.key === "+" || e.key === "=") this.scale(1.5);
		else if (e.key === "-") this.scale(1 / 1.5);
		else if (e.key === "0") this.all();
		else return;
		e.preventDefault();
	}
	/** 把图推开这么多像素。推到最边上的节点在画面正中为止 */
	private pan(dx: number, dy: number) {
		const homes = [...this.bodies.values()].map((b) => b.home);
		const within = (value: number, all: number[]) => Math.min(Math.max(...all), Math.max(Math.min(...all), value));
		this.view.x = within(
			this.view.x - dx / this.view.k,
			homes.map((p) => p.x),
		);
		this.view.y = within(
			this.view.y - dy / this.view.k,
			homes.map((p) => p.y),
		);
		Object.assign(this.goal, { x: this.view.x, y: this.view.y });
		this.anchor = null;
		this.whole = false;
		this.tell();
		this.go();
	}
	/** 用键盘走到画面外面的节点时，移过去 */
	private show(el: Element) {
		const body = this.find(el);
		if (!body) return;
		const { x, y } = this.project(body.to, this.goal);
		if (x > 40 && y > 40 && x < this.room.w - 40 && y < this.room.h - 40) return;
		this.anchor = null;
		this.whole = false;
		Object.assign(this.goal, { x: body.to.x, y: body.to.y });
		this.tell();
		this.go();
	}

	private down(e: PointerEvent) {
		if (e.button !== 0) return;
		const at = this.locate(e);
		this.pointers.set(e.pointerId, at);
		this.slide = null;
		this.skip = false;
		if (this.pointers.size === 2) {
			this.pinch = this.gap();
			this.held = null;
			this.skip = true;
			delete this.root.dataset.moving;
			return;
		}
		this.held = {
			pointer: e.pointerId,
			body: this.find(e.target),
			from: at,
			last: at,
			moved: false,
			speed: { x: 0, y: 0 },
			time: 0,
		};
	}
	private gap() {
		const [a, b] = [...this.pointers.values()];
		return a && b ? Math.hypot(a.x - b.x, a.y - b.y) || 1 : 1;
	}
	private move(e: PointerEvent) {
		if (!this.pointers.has(e.pointerId)) return;
		const at = this.locate(e);
		this.pointers.set(e.pointerId, at);
		const [a, b] = [...this.pointers.values()];
		if (this.pinch && a && b) {
			const gap = this.gap();
			this.scale(gap / this.pinch, { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 });
			this.pinch = gap;
			return;
		}
		const { held } = this;
		if (!held || held.pointer !== e.pointerId) return;
		if (!held.moved) {
			if (Math.hypot(at.x - held.from.x, at.y - held.from.y) < SLACK) return;
			held.moved = true;
			this.skip = true;
			// 开始拖了才抓住指针，否则点击会落在画面上，而不是按钮上
			this.root.setPointerCapture(e.pointerId);
			this.root.dataset.moving = "true";
		}
		const [dx, dy] = [at.x - held.last.x, at.y - held.last.y];
		held.last = at;
		if (!held.body) {
			held.speed = { x: held.speed.x * 0.6 + dx * 0.4, y: held.speed.y * 0.6 + dy * 0.4 };
			held.time = e.timeStamp;
			this.pan(dx, dy);
			return;
		}
		const [x, y] = [dx / this.view.k, dy / this.view.k];
		Object.assign(held.body, { x: held.body.x + x, y: held.body.y + y, vx: 0, vy: 0 });
		// 相连的被轻轻带一下
		for (const id of near(this.graph, held.body.node.id)) {
			const other = this.bodies.get(id);
			if (other) Object.assign(other, { vx: other.vx + x * 0.14, vy: other.vy + y * 0.14 });
		}
		this.go();
	}
	private up(e: PointerEvent, cancelled: boolean) {
		this.pointers.delete(e.pointerId);
		if (this.pointers.size < 2) this.pinch = 0;
		const { held } = this;
		if (!held || held.pointer !== e.pointerId) return;
		this.held = null;
		delete this.root.dataset.moving;
		if (!held.moved) return;
		// 松手后不一定还有点击，不能留到下一次
		setTimeout(() => {
			this.skip = false;
		});
		if (held.body) {
			// 选中一个的时候松手就弹回去
			if (!this.chosen) {
				Object.assign(held.body.home, { x: held.body.x, y: held.body.y });
				this.name();
			}
		} else if (!cancelled && !this.still() && e.timeStamp - held.time < 50) this.slide = held.speed;
		this.go();
	}

	private project({ x, y }: Spot, view: View): Spot {
		const middle = center(this.room, this.frame.inset);
		return { x: (x - view.x) * view.k + middle.x, y: (y - view.y) * view.k + middle.y };
	}
	/** 决定谁写名字。按动画结束时的样子算，途中不会闪 */
	private name() {
		this.written = this.goal.k;
		this.named = performance.now();
		const around = near(this.graph, this.chosen);
		const rank = (b: Body) => {
			if (b.node.id === this.hover) return 5000;
			if (b.node.id === this.chosen) return 4000;
			return (around.has(b.node.id) ? 3000 : 0) + this.rank(b);
		};
		const boxes = [...this.bodies.values()]
			// 选中一个时，无关的不写名字，指着才写
			.filter((b) => !this.chosen || rank(b) >= 3000)
			.sort((a, b) => rank(b) - rank(a))
			.map((b) => {
				const large = b.node.id === this.chosen ? PICKED : 1;
				return { ...this.project(b.to, this.goal), w: b.w * large, h: b.h * large, id: b.node.id, person: b.node.person };
			});
		// 推动着看的时候按钮底下的会变，不为它们收起名字，免得一路闪
		const steady = this.whole || this.chosen !== "";
		const corners = steady ? this.frame.corners.map((c) => corner(c, this.room)) : [];
		const full = named(boxes, new Set([this.hover, this.chosen]), this.goal.k, corners, steady ? this.room : undefined);
		const dot = shrink(this.goal.k);
		mark(this.root, "tiny", String(dot < 0.7));
		if (this.root.style.getPropertyValue("--dot") !== dot.toFixed(1)) this.root.style.setProperty("--dot", dot.toFixed(1));
		for (const { node, el } of this.bodies.values()) if (el) mark(el, "full", String(full.has(node.id)));
	}
	/** 指着或选中一个时，无关的变淡 */
	private shade() {
		const hot = this.hover || this.chosen;
		const around = near(this.graph, hot);
		const mine = near(this.graph, this.chosen);
		for (const { node, el } of this.bodies.values()) {
			if (!el) continue;
			const away = this.chosen && node.id !== this.chosen && !mine.has(node.id) && node.id !== this.hover;
			const on = this.lit ? node.memories.includes(this.lit) : !hot || node.id === hot || around.has(node.id);
			mark(el, "shade", away ? "far" : on ? "" : "dim");
		}
		for (const { link, el } of this.wires) {
			if (!el) continue;
			const away = this.chosen && link.from !== this.chosen && link.to !== this.chosen;
			const on = this.lit ? link.memories.includes(this.lit) : hot !== "" && (link.from === hot || link.to === hot);
			mark(el, "shade", away ? "far" : on ? "hot" : hot || this.lit ? "dim" : "");
		}
	}
	private paint() {
		const spots = new Map<Body, Spot>();
		for (const b of this.bodies.values()) {
			const at = this.project(b, this.view);
			spots.set(b, at);
			if (b.el) b.el.style.transform = `translate(${at.x.toFixed(1)}px, ${at.y.toFixed(1)}px)`;
		}
		for (const { el, from, to } of this.wires) {
			const [a, b] = [spots.get(from), spots.get(to)];
			if (!el || !a || !b) continue;
			const [dx, dy] = [b.x - a.x, b.y - a.y];
			el.style.transform = `translate(${a.x.toFixed(1)}px, ${a.y.toFixed(1)}px) rotate(${Math.atan2(dy, dx).toFixed(4)}rad) scaleX(${Math.hypot(dx, dy).toFixed(1)})`;
		}
		// 底下的圆点跟着走，才看得出是在推动整张图
		const { x, y } = this.project({ x: 0, y: 0 }, this.view);
		this.root.style.backgroundPosition = `${x.toFixed(1)}px ${y.toFixed(1)}px`;
	}
	private go() {
		if (this.tick || this.stop.signal.aborted) return;
		this.tick = requestAnimationFrame(() => {
			this.tick = 0;
			this.step();
		});
	}
	/** 走一帧。都停下后不再占用 */
	private step() {
		const { view, goal } = this;
		const ease = this.still() ? 1 : 0.2;
		let busy = false;
		const zoom = Math.log(goal.k / view.k);
		if (Math.abs(zoom) > 0.002) {
			view.k *= Math.exp(zoom * ease);
			busy = true;
		} else view.k = goal.k;
		if (this.anchor) {
			const { at, off } = this.anchor;
			view.x = goal.x = at.x - off.x / view.k;
			view.y = goal.y = at.y - off.y / view.k;
			if (!busy) this.anchor = null;
		} else if ((Math.abs(goal.x - view.x) + Math.abs(goal.y - view.y)) * view.k > 0.2) {
			view.x += (goal.x - view.x) * ease;
			view.y += (goal.y - view.y) * ease;
			busy = true;
		}
		const { slide } = this;
		if (slide && Math.hypot(slide.x, slide.y) > 0.4) {
			this.pan(slide.x, slide.y);
			this.slide = { x: slide.x * 0.92, y: slide.y * 0.92 };
			busy = true;
		}
		for (const b of this.bodies.values()) {
			if (this.held?.moved && this.held.body === b) continue;
			// 像弹簧一样靠近各自的位置
			b.vx = (b.vx + (b.to.x - b.x) * 0.075) * 0.77;
			b.vy = (b.vy + (b.to.y - b.y) * 0.075) * 0.77;
			b.x += b.vx;
			b.y += b.vy;
			busy ||= Math.abs(b.vx) + Math.abs(b.vy) + Math.abs(b.to.x - b.x) + Math.abs(b.to.y - b.y) > 0.3;
		}
		this.paint();
		// 一路缩放时隔一会儿才重新决定一次
		const wait = performance.now() - this.named < PAUSE;
		if (this.written !== goal.k && (!busy || !wait)) this.name();
		if (busy) this.go();
	}
}
