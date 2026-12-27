import { type FormEvent, useMemo, useRef, useState } from "react";
import { Button } from "#admin/shared/ui/button.tsx";
import { FullDialog } from "#admin/shared/ui/dialog.tsx";
import { Text } from "#admin/shared/ui/field.tsx";
import { Die, Icon } from "#admin/shared/ui/icon.tsx";
import { Scroll, useWide } from "#admin/shared/ui/scroll.tsx";
import { about } from "../lib/graph.ts";
import type { Frame, Stage, Zoom } from "../lib/stage.ts";
import type { RoomMemory } from "../model/types.ts";
import { Board, type Looking, Said, Zooms } from "./Board.tsx";
import { Row } from "./Row.tsx";

/** 手机上选中一个时，有关的事占屏幕下面这么多 */
const SHEET = 0.44;
/** 一次最多列出几个找到的 */
const FOUND = 6;

interface Props extends Looking {
	memories: RoomMemory[];
	/** 选中的连线由哪些话连起来 */
	said: RoomMemory[];
	gone: string[];
	onPoint: (id: string) => void;
	onForget: (memory: RoomMemory) => Promise<unknown>;
	onClose: () => void;
}

/** 铺满页面的关系图：可以找人或东西，选中之后在旁边列出有关的事 */
export function Whole({ open, ...props }: Props & { open: boolean }) {
	const { picked, line, onPick, onLine, onClose } = props;
	return (
		<FullDialog
			title="关系图"
			open={open}
			onClose={onClose}
			// 先收起正看着的，再退出
			onEscape={() => {
				if (line) onLine("");
				else if (picked) onPick("");
				else return false;
				return true;
			}}
		>
			<Content {...props} />
		</FullDialog>
	);
}

function Content({ memories, said, gone, onPoint, onForget, onClose, ...looking }: Props) {
	const { graph, picked, onPick, onLine } = looking;
	const [zoom, setZoom] = useState<Zoom>({ all: true, max: false, min: false });
	const [query, setQuery] = useState("");
	const stage = useRef<Stage>(null);
	const wide = useWide();
	const node = graph.nodes.find((n) => n.id === picked);
	const people = graph.nodes.filter((n) => n.person).length;
	const frame = useMemo<Frame>(
		() => ({
			inset: { t: 72, l: 0, r: wide && picked ? 354 : 0, b: 66 },
			corners: [],
			sheet: !wide && picked ? SHEET : 0,
		}),
		[wide, picked],
	);
	const words = query.trim().toLowerCase();
	const found = words
		? graph.nodes
				.filter((n) => n.label.toLowerCase().includes(words))
				.sort((a, b) => b.memories.length - a.memories.length)
				.slice(0, FOUND)
		: [];
	const pick = (id: string) => {
		setQuery("");
		onPick(id);
	};
	const search = (e: FormEvent) => {
		e.preventDefault();
		if (found[0]) pick(found[0].id);
	};
	return (
		<>
			<Board {...looking} frame={frame} stage={stage} onPick={pick} onZoom={setZoom} />
			<div className="pointer-events-none absolute inset-x-3 top-3 z-7 flex items-center gap-2 *:pointer-events-auto lg:inset-x-4.5 lg:top-4 lg:gap-3">
				{/* 读屏用的标题在对话框里 */}
				<span aria-hidden="true" className="pl-2 font-cute text-[22px]/7.5 max-lg:hidden">
					关系图
				</span>
				<p className="text-mut max-lg:hidden">
					{people} 个人，{graph.nodes.length - people} 样东西
				</p>
				<form onSubmit={search} className="relative ml-auto w-65 max-lg:w-auto max-lg:flex-1">
					<Icon name="search" size={28} className="pointer-events-none absolute top-3 left-3" />
					<Text
						type="search"
						aria-label="找人或东西"
						placeholder="找人或东西"
						value={query}
						onChange={setQuery}
						className="h-13 rounded-[19px] bg-paper pr-4 pl-12 shadow-[0_6px_14px_-6px_var(--shade)]"
					/>
					{words && (
						<div className="absolute inset-x-0 top-15 animate-in rounded-[22px] bg-paper p-1.5 shadow-[0_12px_26px_-10px_var(--shade)] duration-200 fade-in zoom-in-95">
							{found.map((n) => (
								<button
									key={n.id}
									type="button"
									onClick={() => pick(n.id)}
									className="flex min-h-11 w-full items-center gap-2.5 rounded-2xl px-3 py-1 text-left hover:bg-sky"
								>
									{n.person ? (
										<Die name={n.label} round size={32} />
									) : (
										<span className="mx-2.5 size-3 rounded-full bg-sky-deep" />
									)}
									<span className="min-w-0 flex-1 truncate font-cute">{n.label}</span>
									<span className="text-mut text-sm">{n.memories.length} 件</span>
								</button>
							))}
							{found.length === 0 && (
								<p role="status" className="px-3.5 py-2.5 text-mut">
									没有找到
								</p>
							)}
						</div>
					)}
				</form>
				<Button
					kind="plain"
					icon="close"
					label="收起关系图"
					onClick={onClose}
					className="size-13 rounded-[19px] bg-paper shadow-[0_6px_14px_-6px_var(--shade)]"
				/>
			</div>
			{node && (
				<section
					aria-label="有关的事"
					className="absolute z-6 flex animate-in flex-col bg-paper pt-3.5 pl-4 shadow-[0_14px_30px_-12px_var(--shade)] duration-400 fade-in max-lg:inset-x-0 max-lg:bottom-0 max-lg:h-[44%] max-lg:rounded-t-[28px] max-lg:slide-in-from-bottom-15 lg:top-21 lg:right-4.5 lg:bottom-21 lg:w-84 lg:rounded-[28px] lg:slide-in-from-right-8"
				>
					<div className="flex items-center gap-2.5 pr-3">
						<h3 className="min-w-0 truncate font-cute text-[22px]/7.5">{node.label}</h3>
						<span className="flex-1 whitespace-nowrap text-mut">{node.memories.length} 件事</span>
						<Button kind="plain" icon="close" label="看全部" onClick={() => pick("")} />
					</div>
					<Scroll key={picked} className="grow" inner="pt-2 pr-4 pb-4.5">
						<ul className="flex flex-col gap-2.5">
							{about(memories, picked).map((m) => (
								<Row key={m.id} memory={m} gone={gone.includes(m.id)} onPoint={onPoint} onForget={onForget} />
							))}
						</ul>
					</Scroll>
				</section>
			)}
			{said.length > 0 ? (
				<Said
					key={looking.line}
					memories={said}
					className={`max-lg:inset-x-3 lg:bottom-4.5 lg:left-4.5 lg:w-105 ${node ? "max-lg:bottom-[calc(44%+0.75rem)]" : "max-lg:bottom-3"}`}
					onForget={onForget}
					onClose={() => onLine("")}
				/>
			) : (
				<Zooms
					zoom={zoom}
					stage={stage}
					onAll={() => {
						if (node) pick("");
						stage.current?.all();
					}}
					className={`right-3 lg:right-4.5 lg:bottom-4.5 ${node ? "max-lg:bottom-[calc(44%+0.75rem)]" : "max-lg:bottom-3"}`}
				/>
			)}
		</>
	);
}
