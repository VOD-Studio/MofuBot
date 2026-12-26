import assert from "node:assert/strict";
import { test } from "node:test";
import { about, arrange, draw, focus, near, type Room, type Spots, size } from "#admin/widgets/memories/lib/graph.ts";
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
const wide: Room = { w: 460, h: 316 };
const rooms: Room[] = [wide, { w: 330, h: 316 }, { w: 420, h: 236 }];

test("人和东西按记忆相连，名字相同的人只画一个", () => {
	const memories = [
		memory("1", "小明", ["团子"]),
		memory("2", "小红", ["团子", "小明"]),
		memory("3", "", ["露营", "周末"]),
		memory("4", "小明", ["团子"]),
	];
	const graph = draw(memories, wide);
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

const many = Array.from({ length: 60 }, (_, i) => memory(String(i), `成员${i % 9}`, [`很长的活动名称${i % 7}`, `事${i % 13}`]));
const star = Array.from({ length: 30 }, (_, i) => memory(String(i), "小明", [`东西${i}`]));

test("再多的记忆也放得下，不会重叠或画到外面", () => {
	for (const room of rooms)
		for (const memories of [many, star]) {
			const graph = draw(memories, room);
			assert.ok(graph.nodes.length >= 8 && graph.nodes.length <= 22, String(graph.nodes.length));
			const check = (spots: Spots) => {
				const boxes = graph.nodes.flatMap((n) => {
					const { x, y, scale, far } = spots.get(n.id) ?? assert.fail(n.label);
					return far ? [] : [{ label: n.label, x, y, w: size(n).w * scale, h: size(n).h * scale }];
				});
				for (const [i, a] of boxes.entries()) {
					assert.ok(
						a.x - a.w / 2 >= -1 && a.x + a.w / 2 <= room.w + 1 && a.y - a.h / 2 >= -1 && a.y + a.h / 2 <= room.h + 1,
						`${a.label} 画到了外面`,
					);
					for (const b of boxes.slice(i + 1)) {
						const overlap = Math.min((a.w + b.w) / 2 - Math.abs(a.x - b.x), (a.h + b.h) / 2 - Math.abs(a.y - b.y));
						assert.ok(overlap < 4, `${a.label} 和 ${b.label} 重叠 ${overlap}（${room.w}×${room.h}）`);
					}
				}
			};
			const spots = arrange(graph, room);
			check(spots);
			assert.deepEqual(arrange(graph, room), spots);
			for (const { id } of graph.nodes) check(focus(graph, spots, id, room));
		}
});

test("选中的走到中间，有关的围着它，其余的退到底边", () => {
	const graph = draw(many, wide);
	const spots = focus(graph, arrange(graph, wide), "p:id-成员0", wide);
	assert.equal(spots.get("p:id-成员0")?.x, wide.w / 2);
	const around = near(graph, "p:id-成员0");
	for (const { id } of graph.nodes) assert.equal(Boolean(spots.get(id)?.far), id !== "p:id-成员0" && !around.has(id));
});
