import { type ReactNode, useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { cn } from "../lib/utils.ts";
import { Sheet, SheetContent, SheetTitle } from "../ui/base/sheet.tsx";
import { Button, Mini } from "../ui/button.tsx";
import { Tape } from "../ui/icon.tsx";
import { Scroll } from "../ui/scroll.tsx";
import { Seg, Thumb } from "../ui/segment.tsx";
import { Fill, Nodes, useFill } from "./nodes.tsx";
import { useAct, useParam, useScrolled, useTree } from "./screen.ts";
import type { Breadcrumbs, Container, Grid, Link, Node, Press, Row, Sidebar, Split, Stack, Tabs, Tone } from "./types.ts";

const GAPS = { none: "gap-0", xs: "gap-1", s: "gap-2", m: "gap-4", l: "gap-6", xl: "gap-9" };
const ALIGNS = { start: "items-start", center: "items-center", end: "items-end", stretch: "items-stretch" };
const JUSTIFIES = { start: "justify-start", center: "justify-center", end: "justify-end", between: "justify-between" };
/** 色块的底色，里面的输入框改用白底 */
export const SURFACES: Record<Tone, string> = {
	mint: "bg-mint",
	lemon: "bg-lemon",
	lilac: "bg-lilac",
	pink: "bg-pink",
	sky: "bg-sky",
	muted: "bg-off",
	danger: "bg-pink",
};

/** 自己有多宽。第一次显示之前就量好，不会先按宽的排再跳一下 */
export function useWidth<T extends HTMLElement>() {
	const ref = useRef<T>(null);
	const [width, setWidth] = useState(0);
	useLayoutEffect(() => {
		const el = ref.current;
		if (!el) return;
		setWidth(el.clientWidth);
		const observer = new ResizeObserver(() => setWidth(el.clientWidth));
		observer.observe(el);
		return () => observer.disconnect();
	}, []);
	return [ref, width] as const;
}

export const StackNode = ({ gap = "m", align, children }: Stack) => (
	<div className={cn("flex min-w-0 flex-col", GAPS[gap], align && ALIGNS[align])}>
		<Nodes nodes={children} />
	</div>
);

/** 占满一行里剩下的地方，其余的按内容宽 */
const GROWS = new Set<Node["type"]>([
	"stack",
	"grid",
	"container",
	"progress",
	"field",
	"form",
	"search",
	"list",
	"table",
	"chart",
	"job",
	"banner",
	"timeline",
]);
export const RowNode = ({ gap = "s", align = "center", justify, wrap, children }: Row) => (
	<div className={cn("flex min-w-0", GAPS[gap], ALIGNS[align], justify && JUSTIFIES[justify], wrap && "flex-wrap")}>
		<Nodes
			nodes={children}
			wrap={(node, shown) =>
				GROWS.has(node.type) ? <div className={cn("min-w-0 grow", wrap ? "basis-60" : "basis-0")}>{shown}</div> : shown
			}
		/>
	</div>
);

const CELLS = { xs: "6rem", s: "9rem", m: "16rem", l: "22rem", poster: "9.25rem" };
const GAP_SIZES = { none: "0px", xs: "0.25rem", s: "0.5rem", m: "1rem", l: "1.5rem", xl: "2.25rem" };
export function GridNode({ min = "s", columns = 0, gap = "m", children }: Grid) {
	const most = columns > 0 ? `calc((100% - ${columns - 1} * ${GAP_SIZES[gap]}) / ${columns})` : "0px";
	// 几张海报不该撑满一行，其他内容不够一行时铺开
	const repeat = min === "poster" ? "auto-fill" : "auto-fit";
	return (
		<div
			className={cn("grid min-w-0", GAPS[gap])}
			style={{ gridTemplateColumns: `repeat(${repeat}, minmax(min(100%, max(${CELLS[min]}, ${most})), 1fr))` }}
		>
			<Nodes nodes={children} />
		</div>
	);
}

const WIDTHS = { s: 15, m: 21, l: 28, fill: 0 };
/** 一栏至少多宽，放不下时按窄屏的办法排 */
const LEAST = 22;
const track = (width: keyof typeof WIDTHS = "fill") => (WIDTHS[width] ? `${WIDTHS[width]}rem` : "minmax(0,1fr)");

/** 一栏自己滚动，返回到这一页时接着看；第一个节点换了 id 表示换了内容，从头显示 */
function Rolling({ part, nodes, className, inner }: { part: string; nodes: Node[]; className?: string; inner: string }) {
	const first = nodes[0];
	const { key, restore, save } = useScrolled(`#${part}#${(first && "id" in first && first.id) || ""}`);
	return (
		<Scroll key={key} viewport={restore} onScroll={save} className={className} inner={inner}>
			<Fill value={false}>
				<Nodes nodes={nodes} />
			</Fill>
		</Scroll>
	);
}

export function SplitNode({ id, panes, narrow = "drill", active = 0 }: Split) {
	const { steps } = useTree();
	const [state, act] = useAct();
	const [ref, width] = useWidth<HTMLDivElement>();
	const fill = useFill();
	const need = panes.reduce((sum, p) => sum + (WIDTHS[p.width ?? "fill"] || LEAST), 0) * 16;
	const wide = width === 0 || width >= need;
	// 在浏览器里退回的一栏，再点什么就重新听插件的
	const [back, setBack] = useState<{ to: number; steps: number }>();
	const at = Math.min(panes.length - 1, back?.steps === steps ? back.to : active);
	const [tab, setTab] = useState(active);
	useEffect(() => setTab(active), [active]);

	if (wide)
		return (
			<div
				ref={ref}
				className={cn("grid min-w-0 gap-x-6", fill ? "min-h-0 grow basis-0 grid-rows-[minmax(0,1fr)]" : "items-start")}
				style={{ gridTemplateColumns: panes.map((p) => track(p.width)).join(" ") }}
			>
				{panes.map((pane, i) =>
					fill ? (
						<Rolling
							key={i}
							part={`${id}${i}`}
							nodes={pane.children}
							className="-mx-3"
							inner="flex min-h-full flex-col gap-4 px-3 pt-1 pb-8"
						/>
					) : (
						<div key={i} className="flex min-w-0 flex-col gap-4">
							<Nodes nodes={pane.children} />
						</div>
					),
				)}
			</div>
		);
	const shown = narrow === "tabs" ? tab : at;
	const pane = panes[shown];
	if (narrow === "stack" || !pane)
		return (
			<div ref={ref} className="flex min-w-0 flex-col gap-6">
				{panes.map((p, i) => (
					<div key={i} className="flex min-w-0 flex-col gap-4">
						<Nodes nodes={p.children} />
					</div>
				))}
			</div>
		);
	return (
		<div ref={ref} className="flex min-w-0 flex-col gap-4">
			{narrow === "tabs" ? (
				<Seg
					label="看哪一栏"
					value={String(shown)}
					items={panes.map((p, i) => [String(i), p.title || String(i + 1)])}
					onChange={(v) => setTab(Number(v))}
				/>
			) : (
				shown > 0 && (
					<div className="-ml-2 flex items-center gap-1">
						<Button
							kind="plain"
							icon="back"
							state={state}
							onClick={() => (pane.back ? void act(pane.back) : setBack({ to: shown - 1, steps }))}
						>
							{panes[shown - 1]?.title || "返回"}
						</Button>
					</div>
				)
			)}
			<div key={shown} className="enter flex min-w-0 flex-col gap-4">
				<Nodes nodes={pane.children} />
			</div>
		</div>
	);
}

export function SidebarNode({ id, end, side, narrow = "drawer", label, children }: Sidebar) {
	const { steps } = useTree();
	const [ref, width] = useWidth<HTMLDivElement>();
	const fill = useFill();
	// 左边多半是目录，右边多半是要填的，宽一些
	const rem = end ? WIDTHS.m : WIDTHS.s;
	const wide = width === 0 || width >= (rem + 26) * 16;
	const [open, setOpen] = useState(false);
	// 在抽屉里选好以后收起来
	useEffect(() => setOpen(false), [steps]);
	if (wide) {
		const aside = fill ? (
			<Rolling part={`${id}s`} nodes={side} className="-mx-3" inner="flex flex-col gap-4 px-3 pt-1 pb-8" />
		) : (
			<div className="flex min-w-0 flex-col gap-4">
				<Nodes nodes={side} />
			</div>
		);
		return (
			<div
				ref={ref}
				className={cn("grid min-w-0 gap-x-7", fill ? "min-h-0 grow basis-0 grid-rows-[minmax(0,1fr)]" : "items-start")}
				style={{ gridTemplateColumns: end ? `minmax(0,1fr) ${rem}rem` : `${rem}rem minmax(0,1fr)` }}
			>
				{!end && aside}
				{fill ? (
					<Rolling part={`${id}m`} nodes={children} className="-mx-3" inner="flex flex-col gap-5 px-3 pt-1 pb-8" />
				) : (
					<div className="flex min-w-0 flex-col gap-5">
						<Nodes nodes={children} />
					</div>
				)}
				{end && aside}
			</div>
		);
	}
	return (
		<div ref={ref} className="flex min-w-0 flex-col gap-5">
			{narrow === "top" ? (
				<Nodes nodes={side} />
			) : (
				<div>
					<Button icon="more" onClick={() => setOpen(true)}>
						{label || "更多"}
					</Button>
					<Sheet open={open} onOpenChange={setOpen}>
						<SheetContent side={end ? "right" : "left"} aria-describedby={undefined} className="gap-0">
							<SheetTitle className="truncate py-5 pr-18 pl-5">{label || "更多"}</SheetTitle>
							<Scroll inner="flex flex-col gap-4 px-5 pt-1 pb-8">
								<Nodes nodes={side} />
							</Scroll>
						</SheetContent>
					</Sheet>
				</div>
			)}
			<Nodes nodes={children} />
		</div>
	);
}

const LIMITS = { s: "max-w-md", m: "max-w-2xl", l: "max-w-4xl", fill: "" };
export const ContainerNode = ({ width = "fill", surface = "plain", tone, children }: Container) => {
	const block = tone || surface !== "plain";
	return (
		<div
			className={cn(
				"relative flex w-full min-w-0 flex-col gap-4",
				LIMITS[width],
				block && "rounded-4xl p-5 [--field:var(--paper)]",
				tone
					? SURFACES[tone]
					: surface === "card"
						? "bg-paper shadow-[0_6px_18px_-8px_var(--shade)]"
						: surface === "sunken" && "bg-off",
				surface === "dots" && "sheet-dots mt-3",
			)}
		>
			{surface === "dots" && <Tape />}
			<Nodes nodes={children} />
		</div>
	);
};

/** 盖在一整块上的按钮，块里的其他按钮要能单独点，见 style.css 的 cover-host */
export const Cover = ({ label, pressed, onClick }: { label: string; pressed?: boolean; onClick: () => void }) => (
	<button
		type="button"
		aria-label={label}
		aria-pressed={pressed}
		onClick={onClick}
		className="cover absolute inset-0 rounded-[inherit] outline-offset-2"
	/>
);

export function PressNode({ label, action, children }: Press) {
	const [state, act] = useAct();
	return (
		<div
			data-state={state}
			className="cover-host relative flex min-w-0 flex-col gap-2 rounded-3xl transition-[translate,opacity] duration-300 ease-spring hover:-translate-y-1 data-[state=busy]:opacity-60"
		>
			<Nodes nodes={children} />
			<Cover label={label} onClick={() => void act(action)} />
		</div>
	);
}

export function TabsNode({ param, value, items, look = "pill" }: Tabs) {
	const tree = useTree();
	const now = useParam(param, value);
	const list = useRef<HTMLDivElement>(null);
	// 手机上排不下时让选中的一项露出来
	const reveal = useCallback(() => {
		const box = list.current;
		const on = box?.querySelector<HTMLElement>('[aria-pressed="true"]');
		if (box && on) box.scrollTo({ left: on.offsetLeft - (box.clientWidth - on.offsetWidth) / 2, behavior: "smooth" });
	}, []);
	useEffect(reveal, [now, reveal]);
	const choose = (v: string) => {
		tree.step();
		tree.choose(param, v);
	};
	const group = (className: string, thumb: string, item: (o: Tabs["items"][number]) => ReactNode, button: string) => (
		// biome-ignore lint/a11y/useSemanticElements: 一组按钮，不需要 fieldset 的样式
		<div ref={list} role="group" className={cn("relative max-w-full min-w-0 overflow-x-auto [scrollbar-width:none]", className)}>
			<Thumb className={thumb} />
			{items.map((o) => (
				<button
					key={o.value}
					type="button"
					aria-pressed={o.value === now}
					onClick={() => choose(o.value)}
					className={cn("relative shrink-0 font-cute whitespace-nowrap transition-colors", button)}
				>
					{item(o)}
				</button>
			))}
		</div>
	);
	const note = (o: Tabs["items"][number]) => o.note && <span className="ml-1.5 text-[13px] opacity-75">{o.note}</span>;
	if (look === "days")
		return group(
			"grid auto-cols-[minmax(4.25rem,1fr)] grid-flow-col gap-1.5 rounded-[26px] bg-lemon p-2",
			"rounded-[20px] bg-paper shadow-[0_5px_12px_-5px_var(--shade)] -rotate-1",
			(o) => (
				<>
					<span className="block text-[15px]/5">{o.label}</span>
					{o.big && <span className="block text-2xl/8 font-semibold">{o.big}</span>}
					{o.note && <span className="block text-mut text-xs/4">{o.note}</span>}
				</>
			),
			"min-h-14 rounded-[20px] px-2 py-2 not-aria-pressed:hover:bg-lemon-deep",
		);
	if (look === "line")
		return group(
			"flex gap-5",
			"border-b-[3px] border-accent",
			(o) => (
				<>
					{o.label}
					{note(o)}
				</>
			),
			"h-11 text-[17px] text-mut hover:text-ink aria-pressed:text-ink",
		);
	return group(
		"flex w-fit gap-1 rounded-[20px] bg-field p-1",
		"rounded-2xl bg-sun",
		(o) => (
			<>
				{o.label}
				{note(o)}
			</>
		),
		"h-10 rounded-2xl px-4 text-base not-aria-pressed:hover:bg-lilac aria-pressed:text-plum",
	);
}

export function BreadcrumbsNode({ items }: Breadcrumbs) {
	const [, act] = useAct();
	const up = items.findLast((c, i) => c.to && i < items.length - 1);
	return (
		<nav aria-label="位置" className="-ml-2 flex min-w-0 items-center gap-1">
			{up?.to && <Mini icon="back" label={`返回${up.text}`} onClick={() => void act({ to: up.to })} />}
			<ol className="flex min-w-0 items-center gap-1.5 text-mut">
				{items.map((c, i) => (
					<li key={i} className="flex min-w-0 items-center gap-1.5 last:font-cute last:text-ink last:text-lg">
						{i > 0 && <span aria-hidden="true">/</span>}
						{c.to && i < items.length - 1 ? (
							<button type="button" className="truncate rounded-lg px-1 hover:text-ink" onClick={() => void act({ to: c.to })}>
								{c.text}
							</button>
						) : (
							<span className="truncate" aria-current={i === items.length - 1 ? "page" : undefined}>
								{c.text}
							</span>
						)}
					</li>
				))}
			</ol>
		</nav>
	);
}

export function LinkNode({ text, action }: Link) {
	const [state, act] = useAct();
	return (
		<button
			type="button"
			aria-busy={state === "busy"}
			onClick={() => void act(action)}
			className="wrap-anywhere min-w-0 rounded-lg text-left underline decoration-2 decoration-accent/50 underline-offset-4 transition-colors hover:decoration-accent aria-busy:opacity-60"
		>
			{text}
		</button>
	);
}
