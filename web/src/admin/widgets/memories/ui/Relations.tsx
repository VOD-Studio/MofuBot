import { type PointerEvent, type ReactNode, useCallback, useLayoutEffect, useMemo, useRef, useState } from "react";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Die, Icon } from "#admin/shared/ui/icon.tsx";
import { Scroll } from "#admin/shared/ui/scroll.tsx";
import { arrange, draw, focus, LABEL, near, type Room, type Spot, type Spots } from "../lib/graph.ts";
import type { RoomMemory } from "../model/types.ts";

interface Moving extends Spot {
	vx: number;
	vy: number;
}
interface Drag {
	id: string;
	/** 按下时指针和节点的位置 */
	from: { x: number; y: number };
	at: { x: number; y: number };
	moved: boolean;
}
/** 指针移动这么远才算拖动，否则算点一下 */
const SLACK = 5;

/**
 * 谁和什么有关。点一个让它走到中间，只看它的记忆；点连线看是哪一句话；可以拖动。
 * lit 是列表里正指着的那条记忆，相关的亮起来
 */
export function Relations({
	memories,
	picked,
	lit,
	onPick,
	onHover,
	onForget,
}: {
	memories: RoomMemory[];
	picked: string;
	lit: string;
	onPick: (id: string) => void;
	/** 正指着的那个相关的记忆 */
	onHover: (memories: string[]) => void;
	onForget: (memory: RoomMemory) => Promise<unknown>;
}) {
	const [room, setRoom] = useState<Room | null>(null);
	const [hover, setHover] = useState("");
	/** low 是连线在下半边，那句话就写在上面 */
	const [line, setLine] = useState<{ id: string; low: boolean } | null>(null);
	/** 用手拖过的位置，平时留在那里 */
	const [placed, setPlaced] = useState<Record<string, { x: number; y: number }>>({});
	const board = useRef<HTMLElement>(null);
	const parts = useRef(new Map<string, HTMLElement>());
	const now = useRef(new Map<string, Moving>());
	const target = useRef<Spots>(new Map());
	const frame = useRef(0);
	const drag = useRef<Drag | null>(null);
	/** 刚拖完，接着来的点击不算 */
	const dragged = useRef(false);

	useLayoutEffect(() => {
		const el = board.current;
		if (!el) return;
		// 宽度零碎地变化时不必每次都重新排
		const measure = () => {
			const [w, h] = [Math.floor(el.clientWidth / 16) * 16, el.clientHeight];
			setRoom((old) => (old?.w === w && old.h === h ? old : { w, h }));
		};
		measure();
		const observer = new ResizeObserver(measure);
		observer.observe(el);
		return () => observer.disconnect();
	}, []);

	const graph = useMemo(() => (room ? draw(memories, room) : { nodes: [], links: [] }), [memories, room]);
	const home = useMemo(() => (room ? arrange(graph, room) : (new Map() as Spots)), [graph, room]);
	const chosen = home.has(picked) ? picked : "";
	const spots = useMemo(() => {
		if (!room) return home;
		const own: Spots = new Map(
			[...home].map(([id, spot]) => {
				const at = placed[id];
				return [id, at ? { ...spot, x: Math.min(at.x, room.w - 24), y: Math.min(at.y, room.h - 20) } : spot];
			}),
		);
		return chosen ? focus(graph, own, chosen, room) : own;
	}, [graph, home, chosen, placed, room]);

	/** 把现在的位置写到页面上。每一帧都要写，不经过 React */
	const paint = useCallback(() => {
		for (const [id, { x, y, scale }] of now.current) {
			const el = parts.current.get(id);
			if (el) el.style.transform = `translate(${x}px, ${y}px) scale(${scale})`;
		}
		for (const { id, from, to } of graph.links) {
			const el = parts.current.get(id);
			const [a, b] = [now.current.get(from), now.current.get(to)];
			if (!el || !a || !b) continue;
			const [dx, dy] = [b.x - a.x, b.y - a.y];
			el.style.width = `${Math.hypot(dx, dy)}px`;
			el.style.transform = `translate(${a.x}px, ${a.y}px) rotate(${Math.atan2(dy, dx)}rad)`;
		}
	}, [graph]);
	/** 像弹簧一样靠近各自的位置，都停下后不再占用 */
	const run = useCallback(() => {
		cancelAnimationFrame(frame.current);
		const tick = () => {
			let busy = false;
			for (const [id, spot] of target.current) {
				const it = now.current.get(id);
				if (!it) continue;
				if (drag.current?.moved && drag.current.id === id) continue;
				it.vx = (it.vx + (spot.x - it.x) * 0.075) * 0.77;
				it.vy = (it.vy + (spot.y - it.y) * 0.075) * 0.77;
				it.x += it.vx;
				it.y += it.vy;
				it.scale += (spot.scale - it.scale) * 0.16;
				const off = Math.abs(spot.x - it.x) + Math.abs(spot.y - it.y);
				busy ||= Math.abs(it.vx) + Math.abs(it.vy) > 0.04 || off > 0.3 || Math.abs(spot.scale - it.scale) > 0.005;
			}
			paint();
			if (busy) frame.current = requestAnimationFrame(tick);
		};
		frame.current = requestAnimationFrame(tick);
	}, [paint]);
	useLayoutEffect(() => {
		const still = now.current.size === 0 || matchMedia("(prefers-reduced-motion: reduce)").matches;
		target.current = spots;
		now.current = new Map([...spots].map(([id, spot]) => [id, (!still && now.current.get(id)) || { ...spot, vx: 0, vy: 0 }]));
		paint();
		if (!still) run();
		return () => cancelAnimationFrame(frame.current);
	}, [spots, paint, run]);

	const down = (id: string, e: PointerEvent) => {
		const at = now.current.get(id);
		if (e.button !== 0 || !at) return;
		drag.current = { id, from: { x: e.clientX, y: e.clientY }, at: { x: at.x, y: at.y }, moved: false };
		e.currentTarget.setPointerCapture(e.pointerId);
	};
	const move = (e: PointerEvent) => {
		const held = drag.current;
		const at = held && now.current.get(held.id);
		if (!held || !at || !room) return;
		const [dx, dy] = [e.clientX - held.from.x, e.clientY - held.from.y];
		held.moved ||= Math.hypot(dx, dy) > SLACK;
		if (!held.moved) return;
		const x = Math.min(room.w - 24, Math.max(24, held.at.x + dx));
		const y = Math.min(room.h - 20, Math.max(20, held.at.y + dy));
		// 相连的被轻轻带一下
		for (const id of near(graph, held.id)) {
			const other = now.current.get(id);
			if (!other) continue;
			other.vx += (x - at.x) * 0.16;
			other.vy += (y - at.y) * 0.16;
		}
		Object.assign(at, { x, y, vx: 0, vy: 0 });
		run();
	};
	const drop = () => {
		const held = drag.current;
		drag.current = null;
		if (!held?.moved) return;
		dragged.current = true;
		setTimeout(() => {
			dragged.current = false;
		});
		const at = now.current.get(held.id);
		// 选中一个的时候松手就弹回去
		if (at && !chosen) setPlaced((old) => ({ ...old, [held.id]: { x: at.x, y: at.y } }));
		else run();
	};

	const hot = hover || chosen;
	const around = useMemo(() => near(graph, hot), [graph, hot]);
	const bright = (memory: string[], id: string) => (lit ? memory.includes(lit) : !hot || id === hot || around.has(id));
	const open = line && graph.links.find((l) => l.id === line.id);
	const said = open ? memories.filter((m) => open.memories.includes(m.id)) : [];
	const label = (id: string) => graph.nodes.find((n) => n.id === id)?.label ?? "";
	const node = graph.nodes.find((n) => n.id === chosen);
	const keep = (id: string) => (el: HTMLElement | null) => {
		if (el) parts.current.set(id, el);
		else parts.current.delete(id);
	};
	const pick = (id: string) => {
		setLine(null);
		onPick(id === chosen ? "" : id);
	};
	return (
		<section
			ref={board}
			aria-label="关系图"
			className="sheet-dots relative h-79 select-none overflow-hidden rounded-[26px] [@media(max-height:820px)]:h-59"
		>
			{graph.links.map((l) => (
				<Line
					key={l.id}
					ref={keep(l.id)}
					label={`${label(l.from)}和${label(l.to)}有什么关系`}
					on={line?.id === l.id}
					hot={lit ? l.memories.includes(lit) : hot === l.from || hot === l.to}
					dim={Boolean(hot || lit)}
					hidden={chosen !== "" && l.from !== chosen && l.to !== chosen}
					onClick={() => {
						const [a, b] = [now.current.get(l.from), now.current.get(l.to)];
						setLine(
							line?.id === l.id ? null : { id: l.id, low: !chosen && ((a?.y ?? 0) + (b?.y ?? 0)) / 2 > (room?.h ?? 0) / 2 },
						);
					}}
				/>
			))}
			{graph.nodes.map((n) => (
				<button
					key={n.id}
					ref={keep(n.id)}
					type="button"
					aria-pressed={n.id === chosen}
					aria-label={`${n.label}，${n.memories.length} 件事`}
					onClick={() => !dragged.current && pick(n.id)}
					onPointerDown={(e) => down(n.id, e)}
					onPointerMove={move}
					onPointerUp={drop}
					onPointerCancel={drop}
					onPointerEnter={(e) => {
						if (e.pointerType !== "mouse" || drag.current) return;
						setHover(n.id);
						onHover(n.memories);
					}}
					onPointerLeave={() => {
						if (drag.current) return;
						setHover("");
						onHover([]);
					}}
					className={cn(
						"group absolute top-0 left-0 size-0 touch-none font-cute outline-none transition-opacity duration-250",
						spots.get(n.id)?.far ? "opacity-50" : !bright(n.memories, n.id) && "opacity-35",
						n.id === chosen && "z-1",
					)}
				>
					<span className="-translate-1/2 absolute flex flex-col items-center gap-0.5 transition-[scale] duration-350 ease-spring group-hover:scale-110 group-active:scale-95">
						{n.person ? (
							<>
								<Die
									name={n.label}
									round
									className="group-focus-visible:shadow-[0_0_0_3px_var(--accent)] group-aria-pressed:shadow-[0_0_0_4px_var(--sun)]"
								/>
								<Label className="rounded-[9px] bg-paper/75 px-1.75 text-sm/5">{n.label}</Label>
							</>
						) : (
							<Label className="rounded-full bg-paper px-3.25 py-1.5 text-[15px]/5.5 shadow-[0_3px_7px_-2px_var(--shade)] transition-colors group-focus-visible:shadow-[0_0_0_3px_var(--accent)] group-aria-pressed:bg-sun group-aria-pressed:text-plum">
								{n.label}
							</Label>
						)}
					</span>
				</button>
			))}
			{node && (
				<button
					type="button"
					onClick={() => pick(chosen)}
					className="absolute top-3 left-3 z-2 flex h-11 max-w-[calc(100%-1.5rem)] animate-in items-center gap-1.5 rounded-2xl bg-sun pr-2 pl-4 font-cute text-base text-plum duration-300 fade-in zoom-in-90"
				>
					<span className="truncate">
						只看{node.label}，{node.memories.length} 件
					</span>
					<Icon name="close" size={22} />
				</button>
			)}
			{line && said.length > 0 && (
				<div
					key={line.id}
					className={cn(
						"absolute inset-x-3 z-3 flex animate-in items-start gap-1 rounded-[20px] bg-paper py-1.5 pr-1.5 pl-4 shadow-[0_8px_18px_-8px_var(--shade)] duration-300 fade-in zoom-in-95",
						line.low ? "top-3" : "bottom-3",
					)}
				>
					<Scroll className="max-h-32 flex-1">
						<ul>
							{said.map((m) => (
								<li key={m.id} className="flex items-center gap-1">
									<p className="min-w-0 flex-1 wrap-anywhere py-1.5 text-sm/5.5">
										<span className="mr-1.5 font-cute text-base">{m.person_name || "大家"}</span>
										{m.content}
									</p>
									<Button kind="plain" icon="trash" label={`忘掉：${m.content}`} onClick={() => onForget(m)} />
								</li>
							))}
						</ul>
					</Scroll>
					<Button kind="plain" icon="close" label="收起" onClick={() => setLine(null)} />
				</div>
			)}
		</section>
	);
}

const Label = ({ className, children }: { className: string; children: ReactNode }) => (
	<span className={cn("block truncate", className)} style={{ maxWidth: LABEL + 26 }}>
		{children}
	</span>
);

/** 一条连线，看上去细，能点的地方宽一些。列表里有同样的内容，不占用 Tab 键的顺序 */
const Line = ({
	ref,

	label,
	on,
	hot,
	dim,
	hidden,
	onClick,
}: {
	ref: (el: HTMLElement | null) => void;

	label: string;
	on: boolean;
	hot: boolean;
	dim: boolean;
	hidden: boolean;
	onClick: () => void;
}) => (
	<button
		ref={ref}
		type="button"
		tabIndex={-1}
		aria-label={label}
		aria-pressed={on}
		onClick={onClick}
		className={cn(
			"group absolute top-0 left-0 -mt-2.75 h-5.5 origin-left transition-opacity duration-250",
			hidden ? "pointer-events-none opacity-0" : dim && !hot && !on && "opacity-30",
		)}
	>
		<span
			className={cn(
				"block h-0.75 w-full rounded-full transition-[background-color,height] duration-250 group-hover:h-1.5 group-hover:bg-hot group-aria-pressed:h-1.5 group-aria-pressed:bg-hot",
				hot ? "bg-hot" : "bg-lilac-deep",
			)}
		/>
	</button>
);
