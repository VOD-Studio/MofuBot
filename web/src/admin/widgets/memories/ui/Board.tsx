import { type ReactNode, type RefObject, useImperativeHandle, useLayoutEffect, useRef } from "react";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Die } from "#admin/shared/ui/icon.tsx";
import { Scroll } from "#admin/shared/ui/scroll.tsx";
import { type Graph, LABEL } from "../lib/graph.ts";
import { type Frame, type Homes, Stage, type Zoom } from "../lib/stage.ts";
import type { RoomMemory } from "../model/types.ts";

const MANY = 120;

/** 关系图里正看着什么，小图和铺满的共用 */
export interface Looking {
	graph: Graph;
	homes: Homes;
	/** 选中的节点和连线 */
	picked: string;
	line: string;
	/** 列表里正指着的那条记忆，相关的亮起来 */
	lit: string;
	onPick: (id: string) => void;
	onLine: (id: string) => void;
	/** 正指着的那个相关的记忆 */
	onHover: (memories: string[]) => void;
}

/**
 * 可以缩放、推动的关系图，占满外面有 relative 的那一块。frame 要保持同一个对象，变了会重新排。
 * page 为真时上下划和滚轮留给页面滚动，两指或者按着 Ctrl 才缩放
 */
export function Board({
	graph,
	homes,
	picked,
	line,
	lit,
	frame,
	page,
	stage,
	onPick,
	onLine,
	onHover,
	onZoom,
}: Looking & {
	frame: Frame;
	page?: boolean;
	stage: RefObject<Stage | null>;
	onZoom: (zoom: Zoom) => void;
}) {
	const root = useRef<HTMLDivElement>(null);
	const parts = useRef(new Map<string, HTMLElement>());
	const inner = useRef<Stage>(null);
	const rolls = useRef(page);
	const events = {
		onHover: (node: Graph["nodes"][number] | undefined) => onHover(node?.memories ?? []),
		onZoom,
		onEmpty: () => onLine(""),
	};
	const first = useRef(events);
	useLayoutEffect(() => {
		if (!root.current) return;
		const made = new Stage(root.current, homes, () => !rolls.current, first.current);
		inner.current = made;
		return () => made.end();
	}, [homes]);
	useImperativeHandle(stage, () => inner.current as Stage, []);
	useLayoutEffect(() => {
		rolls.current = page;
		if (inner.current) inner.current.on = events;
	});
	useLayoutEffect(() => inner.current?.load(graph, parts.current), [graph]);
	useLayoutEffect(() => inner.current?.surround(frame), [frame]);
	useLayoutEffect(() => inner.current?.pick(picked), [picked]);
	useLayoutEffect(() => inner.current?.light(lit), [lit]);
	const keep = (id: string) => (el: HTMLElement | null) => {
		if (el) parts.current.set(id, el);
		else parts.current.delete(id);
	};
	const label = (id: string) => graph.nodes.find((n) => n.id === id)?.label ?? "";
	return (
		// biome-ignore lint/a11y/useSemanticElements: 不是表单
		<div
			ref={root}
			role="group"
			tabIndex={0}
			aria-label="关系图，加减号缩放，方向键移动"
			className={cn(
				"sheet-dots absolute inset-0 cursor-grab select-none overflow-hidden rounded-[inherit] data-moving:cursor-grabbing data-moving:*:cursor-grabbing",
				page ? "touch-pan-y" : "touch-none",
				// 很多时一缩放就有几百个在变，不做过渡才跟得上
				graph.nodes.length > MANY && "[&_*]:transition-none!",
			)}
		>
			{graph.links.map((l) => (
				<button
					key={l.id}
					ref={keep(l.id)}
					type="button"
					// 列表里有同样的内容，不占用 Tab 键的顺序
					tabIndex={-1}
					aria-label={`${label(l.from)}和${label(l.to)}有什么关系`}
					aria-pressed={line === l.id}
					onClick={() => onLine(line === l.id ? "" : l.id)}
					className="group absolute top-0 left-0 -mt-2.75 h-5.5 w-px origin-left transition-opacity duration-250 data-[shade=far]:pointer-events-none data-[shade=dim]:opacity-30 data-[shade=far]:opacity-0 aria-pressed:opacity-100!"
				>
					<span className="block h-0.75 w-full bg-lilac-deep transition-[background-color,height] duration-250 in-data-[tiny=true]:h-0.5 group-hover:h-1.5 group-hover:bg-hot group-aria-pressed:h-1.5 group-aria-pressed:bg-hot group-data-[shade=hot]:bg-hot" />
				</button>
			))}
			{graph.nodes.map((n) => (
				<button
					key={n.id}
					ref={keep(n.id)}
					type="button"
					data-node={n.id}
					aria-pressed={n.id === picked}
					aria-label={`${n.label}，${n.memories.length} 件事`}
					onClick={() => onPick(n.id === picked ? "" : n.id)}
					className="group absolute top-0 left-0 z-1 size-0 font-cute outline-none transition-opacity duration-250 before:absolute before:-inset-4 before:rounded-full hover:z-4 focus-visible:z-4 aria-pressed:z-3 data-[full=true]:z-2 data-[shade=dim]:opacity-35 data-[shade=far]:opacity-20"
				>
					<span className="-translate-1/2 absolute flex flex-col items-center gap-0.5 transition-[scale] duration-350 ease-spring group-hover:scale-108 group-active:scale-95 group-aria-pressed:scale-118 group-data-[full=false]:pointer-events-none">
						{n.person ? (
							<>
								<Die
									name={n.label}
									round
									className="transition-[scale,translate,box-shadow] duration-300 ease-spring group-focus-visible:shadow-[0_0_0_3px_var(--accent)] group-aria-pressed:shadow-[0_0_0_4px_var(--sun)] group-data-[full=false]:translate-y-2.75 group-data-[full=false]:scale-[calc(var(--dot)*0.64)] in-data-[tiny=true]:group-data-[full=false]:text-transparent"
								/>
								<Label className="rounded-[9px] bg-paper/78 px-1.75 text-sm/5">{n.label}</Label>
							</>
						) : (
							<>
								<span className="absolute top-1/2 left-1/2 size-3 -translate-1/2 rounded-full bg-[light-dark(#fff,#b3a3dd)] shadow-[0_2px_5px_-1px_var(--shade)] transition-[opacity,scale] duration-200 group-focus-visible:shadow-[0_0_0_3px_var(--accent)] group-data-[full=false]:scale-(--dot) group-data-[full=true]:opacity-0" />
								<Label className="rounded-full bg-paper px-3.25 py-1.5 text-[15px]/5.5 shadow-[0_3px_7px_-2px_var(--shade)] group-focus-visible:shadow-[0_0_0_3px_var(--accent)] group-aria-pressed:bg-sun group-aria-pressed:text-plum">
									{n.label}
								</Label>
							</>
						)}
					</span>
				</button>
			))}
		</div>
	);
}

/** 名字，放不下时收起来 */
const Label = ({ className, children }: { className: string; children: ReactNode }) => (
	<span
		className={cn(
			"block truncate transition-[opacity,scale,background-color] duration-300 ease-spring group-data-[full=false]:scale-50 group-data-[full=false]:opacity-0",
			className,
		)}
		style={{ maxWidth: LABEL + 26 }}
	>
		{children}
	</span>
);

/** 右下角的缩放按钮 */
export const Zooms = ({
	zoom,
	stage,
	onAll,
	className,
}: {
	zoom: Zoom;
	stage: RefObject<Stage | null>;
	onAll: () => void;
	className?: string;
}) => (
	// biome-ignore lint/a11y/useSemanticElements: 不是表单
	<div
		role="group"
		aria-label="缩放"
		className={cn(
			"absolute z-5 flex items-center rounded-[19px] bg-paper p-0.75 shadow-[0_6px_14px_-6px_var(--shade)]",
			className,
		)}
	>
		<Glyph label="缩小" path="M6 12H18" disabled={zoom.min} onClick={() => stage.current?.scale(1 / 1.5)} />
		{!zoom.all && (
			<button
				type="button"
				onClick={onAll}
				className="h-11 whitespace-nowrap rounded-2xl px-3 font-cute text-base transition-colors hover:bg-sky"
			>
				全部显示
			</button>
		)}
		<Glyph label="放大" path="M6 12H18M12 6V18" disabled={zoom.max} onClick={() => stage.current?.scale(1.5)} />
	</div>
);

/** 画面上的小按钮，用线条画，不和贴纸图标抢眼 */
export const Glyph = ({
	label,
	path,
	disabled,
	className,
	onClick,
}: {
	label: string;
	path: string;
	disabled?: boolean;
	className?: string;
	onClick: () => void;
}) => (
	<button
		type="button"
		aria-label={label}
		title={label}
		// 到头时仍能聚焦，否则一直按着放大的键盘焦点会丢
		aria-disabled={disabled}
		onClick={() => !disabled && onClick()}
		className={cn(
			"grid size-11 shrink-0 place-items-center rounded-2xl transition-[background-color,opacity] not-aria-disabled:hover:bg-sky aria-disabled:opacity-35",
			className,
		)}
	>
		<svg
			aria-hidden="true"
			width="26"
			height="26"
			viewBox="0 0 24 24"
			fill="none"
			stroke="currentColor"
			strokeWidth="2.8"
			strokeLinecap="round"
			strokeLinejoin="round"
		>
			<path d={path} />
		</svg>
	</button>
);

/** 一条连线是由哪些话连起来的 */
export const Said = ({
	memories,
	className,
	onForget,
	onClose,
}: {
	memories: RoomMemory[];
	className?: string;
	onForget: (memory: RoomMemory) => Promise<unknown>;
	onClose: () => void;
}) => (
	<div
		className={cn(
			"absolute z-6 flex max-w-110 animate-in items-start gap-1 rounded-[20px] bg-paper py-1.5 pr-1.5 pl-4 shadow-[0_8px_18px_-8px_var(--shade)] duration-300 fade-in zoom-in-95",
			className,
		)}
	>
		<Scroll className="max-h-32 flex-1">
			<ul>
				{memories.map((m) => (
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
		<Button kind="plain" icon="close" label="收起" onClick={onClose} />
	</div>
);
