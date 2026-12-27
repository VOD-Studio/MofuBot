import assert from "node:assert/strict";
import { test } from "node:test";
import {
	about,
	arrange,
	type Box,
	draw,
	type Graph,
	near,
	type Room,
	type Spots,
	size,
	surround,
} from "#admin/widgets/memories/lib/graph.ts";
import { type Frame, fit, Homes, NO_INSET, named, overview } from "#admin/widgets/memories/lib/stage.ts";
import type { RoomMemory } from "#admin/widgets/memories/model/types.ts";

const memory = (id: string, person: string, things: string[]): RoomMemory => ({
	id,
	room_id: "r",
	room_name: "",
	person: person && `id-${person}`,
	person_name: person,
	content: "",
	things,
	importance: 3,
	updated_at: "",
});
const rooms: Room[] = [
	{ w: 460, h: 316 },
	{ w: 330, h: 316 },
	{ w: 420, h: 236 },
	{ w: 1180, h: 780 },
];
const boxes = (graph: Graph, spots: Spots, of = graph.nodes.map((n) => n.id)): (Box & { id: string; person: boolean })[] =>
	graph.nodes
		.filter((n) => of.includes(n.id))
		.map((n) => ({ ...size(n), ...(spots.get(n.id) ?? assert.fail(n.label)), id: n.id, person: n.person }));
const clash = (all: (Box & { id: string })[]) => {
	for (const [i, a] of all.entries())
		for (const b of all.slice(i + 1)) {
			const overlap = Math.min((a.w + b.w) / 2 - Math.abs(a.x - b.x), (a.h + b.h) / 2 - Math.abs(a.y - b.y));
			assert.ok(overlap < 4, `${a.id} 和 ${b.id} 重叠 ${overlap}`);
		}
};

test("人和东西按记忆相连，名字相同的人只画一个", () => {
	const memories = [
		memory("1", "小明", ["团子"]),
		memory("2", "小红", ["团子", "小明"]),
		memory("3", "", ["露营", "周末"]),
		memory("4", "小明", ["团子"]),
	];
	const graph = draw(memories);
	const { nodes, links } = graph;
	assert.deepEqual(nodes.map((n) => n.label).sort(), ["周末", "团子", "小明", "小红", "露营"].sort());
	assert.deepEqual(nodes.find((n) => n.label === "小明")?.memories, ["1", "2", "4"]);
	assert.equal(links.length, 4);
	assert.deepEqual(links.find((l) => l.from === "p:id-小明" && l.to === "t:团子")?.memories, ["1", "4"]);
	assert.deepEqual(
		about(memories, "p:id-小明").map((m) => m.id),
		["1", "2", "4"],
	);
	assert.deepEqual([...near(graph, "t:团子")].sort(), ["p:id-小明", "p:id-小红"].sort());
});

const some = Array.from({ length: 60 }, (_, i) => memory(String(i), `成员${i % 9}`, [`很长的活动名称${i % 7}`, `事${i % 13}`]));
const star = Array.from({ length: 30 }, (_, i) => memory(String(i), "小明", [`东西${i}`]));
/** 一个聊天室最多记 300 件事 */
const most = Array.from({ length: 300 }, (_, i) => memory(String(i), `成员${i % 60}`, [`东西${(i * 7) % 200}`, `事${i % 90}`]));

test("再多的记忆也全都画出来，放大到 1 倍时互不重叠，每次排得一样", () => {
	for (const memories of [some, star, most])
		for (const shape of ["wide", "tall"] as const) {
			const graph = draw(memories);
			assert.equal(graph.nodes.length, new Set(memories.flatMap((m) => [m.person_name, ...m.things])).size);
			const spots = arrange(graph, shape);
			clash(boxes(graph, spots));
			assert.deepEqual(arrange(graph, shape), spots);
		}
});

test("全部显示时每个都在画面里，也不被角上的按钮盖住", () => {
	const corners = [
		{ w: 62, h: 62, right: true },
		{ w: 114, h: 68, right: true, bottom: true },
	];
	for (const room of rooms)
		for (const memories of [some, star, most]) {
			const graph = draw(memories);
			const all = boxes(graph, arrange(graph));
			const { x, y, k } = fit(all, room, { inset: NO_INSET, corners });
			let hidden = 0;
			for (const b of all) {
				const at = { x: (b.x - x) * k + room.w / 2, y: (b.y - y) * k + room.h / 2 };
				assert.ok(at.x - b.w / 2 >= -1 && at.x + b.w / 2 <= room.w + 1, `${b.id} 左右出界`);
				assert.ok(at.y - b.h / 2 >= -1 && at.y + b.h / 2 <= room.h + 1, `${b.id} 上下出界`);
				if (at.x > room.w - 54 && (at.y < 54 || at.y > room.h - 60)) hidden++;
			}
			assert.equal(hidden, 0, `${room.w}×${room.h} 有 ${hidden} 个在按钮底下`);
		}
});

test("名字放不下就收起来，写出来的互不压住，放大之后写得更多", () => {
	const graph = draw(some);
	const all = boxes(graph, arrange(graph));
	const at = (k: number) => {
		const placed = all.map((b) => ({ ...b, x: b.x * k, y: b.y * k }));
		const full = named(placed, new Set([all[0]?.id ?? ""]), k);
		assert.ok(full.has(all[0]?.id ?? ""));
		clash(placed.filter((b) => full.has(b.id)));
		return full.size;
	};
	const [far, middle, close] = [at(0.4), at(0.7), at(1.1)];
	assert.ok(far < middle && middle <= close, `${far} ${middle} ${close}`);
	assert.equal(close, all.length);
});

test("很多时全部显示会用满画面，写出来的名字不伸到外面", () => {
	const room = { w: 430, h: 316 };
	const all = boxes(draw(most), arrange(draw(most)));
	const { x, y, k } = overview(all, room, { inset: NO_INSET, corners: [] });
	const placed = all.map((b) => ({ ...b, x: (b.x - x) * k + room.w / 2, y: (b.y - y) * k + room.h / 2 }));
	const span = (at: number[]) => Math.max(...at) - Math.min(...at);
	assert.ok(span(placed.map((b) => b.x)) > room.w * 0.85 || span(placed.map((b) => b.y)) > room.h * 0.85);
	const full = named(placed, new Set(), k, [], room);
	for (const b of placed.filter((b) => full.has(b.id))) assert.ok(b.x - b.w / 2 >= 0 && b.x + b.w / 2 <= room.w, b.id);
});

test("选中的留在原处，有关的围着它，太多时缩小到都看得见", () => {
	for (const room of rooms)
		for (const [memories, id] of [
			[some, "p:id-成员0"],
			[star, "p:id-小明"],
		] as const) {
			const graph = draw(memories);
			const home = arrange(graph);
			const { spots, k } = surround(graph, home, id, room, [{ w: 160, h: 62 }]);
			assert.deepEqual([...spots.keys()].sort(), [id, ...near(graph, id)].sort());
			const middle = spots.get(id) ?? assert.fail();
			assert.ok(Math.hypot(middle.x - (home.get(id)?.x ?? 0), middle.y - (home.get(id)?.y ?? 0)) < 0.001);
			const around = boxes(graph, spots, [...spots.keys()]);
			clash(around);
			for (const b of around) {
				assert.ok(Math.abs(b.x - middle.x) * k <= room.w / 2, `${b.id} 左右出界`);
				assert.ok(Math.abs(b.y - middle.y) * k <= room.h / 2, `${b.id} 上下出界`);
			}
		}
});

test("忘掉一件事后其余的不动，记住新的才重新排，拖过的留在原处", () => {
	const homes = new Homes();
	const before = homes.of(draw(some), "wide");
	const moved = before.get("p:id-成员0") ?? assert.fail();
	Object.assign(moved, { x: -500, y: -500 });
	assert.equal(homes.of(draw(some.slice(1)), "wide").get("p:id-成员0"), moved);
	assert.notEqual(homes.of(draw([...some, memory("new", "新来的", ["团子"])]), "wide").get("p:id-成员0")?.x, -500);
});

test("旁边让出地方时，整张图放在剩下的那块里", () => {
	const graph = draw(some);
	const all = boxes(graph, arrange(graph));
	const room = { w: 1180, h: 780 };
	const frame: Frame = { inset: { t: 76, r: 354, b: 68, l: 0 }, corners: [] };
	const { x, k } = fit(all, room, frame);
	for (const b of all) assert.ok((b.x - x) * k + (room.w - 354) / 2 + b.w / 2 <= room.w - 354 + 1, b.id);
});
