import { useMemo, useRef, useState } from "react";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { useApart } from "#admin/shared/ui/scroll.tsx";
import { draw } from "../lib/graph.ts";
import { type Frame, Homes, NO_INSET, type Stage, type Zoom } from "../lib/stage.ts";
import type { RoomMemory } from "../model/types.ts";
import { Board, Glyph, type Looking, Said, Zooms } from "./Board.tsx";
import { Whole } from "./Whole.tsx";

const TOP = { w: 62, h: 62, right: true };
const PLAIN: Frame = { inset: NO_INSET, corners: [TOP, { w: 114, h: 68, right: true, bottom: true }] };
/** 选中一个时左上角写着“只看谁”，右下角多一个“全部显示” */
const FOCUSED: Frame = { inset: NO_INSET, corners: [TOP, { w: 190, h: 68, right: true, bottom: true }, { w: 160, h: 62 }] };

/**
 * 谁和什么有关。点一个只看它的记忆；点连线看是哪一句话；可以缩放、推动，也可以铺满整个页面看。
 * lit 是列表里正指着的那条记忆，相关的亮起来
 */
export function Relations({
	memories,
	picked,
	lit,
	gone,
	onPick,
	onHover,
	onPoint,
	onForget,
}: Pick<Looking, "picked" | "lit" | "onPick" | "onHover"> & {
	memories: RoomMemory[];
	/** 正在忘掉的 */
	gone: string[];
	onPoint: (id: string) => void;
	onForget: (memory: RoomMemory) => Promise<unknown>;
}) {
	const [homes] = useState(() => new Homes());
	const [line, setLine] = useState("");
	const [zoom, setZoom] = useState<Zoom>({ all: true, max: false, min: false });
	const [big, setBig] = useState(false);
	const stage = useRef<Stage>(null);
	const apart = useApart();
	const graph = useMemo(() => draw(memories), [memories]);
	const node = graph.nodes.find((n) => n.id === picked);
	const open = graph.links.find((l) => l.id === line);
	const said = open ? memories.filter((m) => open.memories.includes(m.id)) : [];
	const pick = (id: string) => {
		setLine("");
		onPick(id);
	};
	const looking: Looking = {
		graph,
		homes,
		picked: node ? picked : "",
		line: open ? line : "",
		lit,
		onPick: pick,
		onLine: setLine,
		onHover,
	};
	const all = () => {
		if (node) pick("");
		stage.current?.all();
	};
	return (
		<section aria-label="关系图" className="relative h-79 rounded-[26px] [@media(max-height:820px)]:h-59">
			<Board {...looking} frame={node ? FOCUSED : PLAIN} page={!apart} stage={stage} onZoom={setZoom} />
			{node && (
				<button
					type="button"
					onClick={() => pick("")}
					className="absolute top-3 left-3 z-5 flex h-11 max-w-[calc(100%-5.5rem)] animate-in items-center gap-1.5 rounded-2xl bg-sun pr-2 pl-4 font-cute text-base text-plum duration-300 fade-in zoom-in-90"
				>
					<span className="truncate">
						只看{node.label}，{node.memories.length} 件
					</span>
					<Icon name="close" size={22} />
				</button>
			)}
			<Glyph
				label="铺满查看"
				path="M14 5H19V10M19 5 13.5 10.5M10 19H5V14M5 19 10.5 13.5"
				onClick={() => setBig(true)}
				className="absolute top-3 right-3 z-5 bg-paper shadow-[0_6px_14px_-6px_var(--shade)]"
			/>
			{said.length > 0 ? (
				<Said key={line} memories={said} className="inset-x-3 bottom-3" onForget={onForget} onClose={() => setLine("")} />
			) : (
				<Zooms zoom={zoom} stage={stage} onAll={all} className="right-3 bottom-3" />
			)}
			<Whole
				open={big}
				memories={memories}
				said={said}
				gone={gone}
				{...looking}
				onPoint={onPoint}
				onForget={onForget}
				onClose={() => setBig(false)}
			/>
		</section>
	);
}
