import { type ReactNode, useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { cn } from "../lib/utils.ts";
import { Sheet, SheetContent, SheetTitle } from "../ui/base/sheet.tsx";
import { Button, Mini } from "../ui/button.tsx";
import { Tape } from "../ui/icon.tsx";
import { Scroll } from "../ui/scroll.tsx";
import { Seg, Thumb } from "../ui/segment.tsx";
import { Fill, useFill } from "./fill.ts";
import { Nodes } from "./nodes.tsx";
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
/** 有自己的网页时地方大一些 */
const ROOMY = { s: 16, m: 24.5, l: 30, fill: 0 };
/** 一栏至少多宽，放不下时按窄屏的办法排 */
const LEAST = 22;
const track = (rem: number) => (rem ? `${rem}rem` : "minmax(0,1fr)");
const filled = (nodes?: Node[]) => nodes !== undefined && nodes.length > 0;

/**
 * 一栏自己滚动，返回到这一页时接着看；第一个节点换了 id 表示换了内容，从头显示。
 * 上面和下面的不跟着滚动，gutter 是左右的空白，三处对齐
 */
function Rolling({
	part,
	top,
	head,
	nodes,
	foot,
	gutter = "px-3",
	className,
	inner,
}: {
	part: string;
	/** 外面放在这一栏最上面的 */
	top?: ReactNode;
	head?: Node[];
	nodes: Node[];
	foot?: Node[];
	gutter?: string;
	className?: string;
	inner?: string;
}) {
	const first = nodes[0];
	const { key, restore, save } = useScrolled(`#${part}#${(first && "id" in first && first.id) || ""}`);
	return (
		<Fill value={false}>
			<div className={cn("flex min-h-0 min-w-0 flex-col", className)}>
				{top}
				{filled(head) && (
					<div className={cn("flex shrink-0 flex-col gap-3 pt-1 pb-2", gutter)}>
						<Nodes nodes={head} />
					</div>
				)}
				<Scroll
					key={key}
					viewport={restore}
					onScroll={save}
					className="grow basis-0"
					inner={cn("flex min-h-full flex-col gap-4 pt-1 pb-8", gutter, inner)}
				>
					<Nodes nodes={nodes} />
				</Scroll>
				{filled(foot) && (
					<div className={cn("flex shrink-0 flex-col gap-2 pt-2 pb-[max(--spacing(4),env(safe-area-inset-bottom))]", gutter)}>
						<Nodes nodes={foot} />
					</div>
				)}
			</div>
		</Fill>
	);
}

/** 跟着外面一起滚动的一栏 */
const Still = ({ head, nodes, foot, className }: { head?: Node[]; nodes: Node[]; foot?: Node[]; className?: string }) => (
	<div className={cn("flex min-w-0 flex-col gap-4", className)}>
		<Nodes nodes={head} />
		<Nodes nodes={nodes} />
		<Nodes nodes={foot} />
	</div>
);

/** 有自己的网页时，除第一栏以外都放在白纸上 */
const SHEET = "bg-card [--field:var(--off)] [--track:transparent]";

/** 一次只看一栏时，回到目录就没有正在看的，不标出选中的一项 */
const UNCHOSEN = "[--chosen:transparent]";

export function SplitNode({ id, panes, narrow = "drill", active = 0 }: Split) {
	const { steps } = useTree();
	const [state, act] = useAct();
	const [ref, width] = useWidth<HTMLDivElement>();
	const fill = useFill();
	const shell = typeof fill === "object" ? fill : undefined;
	const sizes = panes.map((p) => (shell ? ROOMY : WIDTHS)[p.width ?? "fill"]);
	const wide = width === 0 || width >= sizes.reduce((sum, rem) => sum + (rem || LEAST), 0) * 16;
	// 在浏览器里退回的一栏，再点什么就重新听插件的
	const [back, setBack] = useState<{ to: number; steps: number }>();
	const at = Math.min(panes.length - 1, back?.steps === steps ? back.to : active);
	const [tab, setTab] = useState(active);
	useEffect(() => setTab(active), [active]);

	if (wide)
		return (
			<div
				ref={ref}
				className={cn(
					"grid min-w-0",
					!shell && "gap-x-6",
					fill ? "min-h-0 grow basis-0 grid-rows-[minmax(0,1fr)]" : "items-start",
				)}
				style={{ gridTemplateColumns: sizes.map(track).join(" ") }}
			>
				{panes.map((pane, i) =>
					fill ? (
						<Rolling
							key={i}
							part={`${id}${i}`}
							top={i === 0 && shell?.lead}
							head={pane.head}
							nodes={pane.children}
							foot={pane.foot}
							gutter={shell ? (i > 0 && !sizes[i] ? "px-8 xl:px-14" : "px-4") : undefined}
							className={
								shell
									? cn(
											i > 0 && `${SHEET} pt-3.5`,
											i === 1 && "rounded-l-[34px] shadow-[0_0_26px_-14px_var(--shade)]",
											i > 1 && "shadow-[inset_2px_0_0_var(--off)]",
										)
									: "-mx-3"
							}
						/>
					) : (
						<Still key={i} head={pane.head} nodes={pane.children} foot={pane.foot} />
					),
				)}
			</div>
		);
	const shown = narrow === "tabs" ? tab : at;
	const pane = panes[shown];
	if (narrow === "stack" || !pane) {
		const all = panes.map((p, i) => <Still key={i} head={p.head} nodes={p.children} foot={p.foot} />);
		return shell ? (
			<div ref={ref} className="flex min-h-0 grow basis-0 flex-col">
				{shell.header}
				<Scroll className="grow" inner="flex flex-col gap-6 px-4 pt-1 pb-28">
					<Fill value={false}>{all}</Fill>
				</Scroll>
				{shell.bottom}
			</div>
		) : (
			<div ref={ref} className="flex min-w-0 flex-col gap-6">
				{all}
			</div>
		);
	}
	const choose = narrow === "tabs" && (
		<Seg
			label="看哪一栏"
			value={String(shown)}
			items={panes.map((p, i) => [String(i), p.title || String(i + 1)])}
			onChange={(v) => setTab(Number(v))}
		/>
	);
	const leave = () => (pane.back ? void act(pane.back) : setBack({ to: shown - 1, steps }));
	const from = panes[shown - 1]?.title || "返回";
	if (shell) {
		const inside = !choose && shown > 0;
		return (
			<div ref={ref} className={cn("flex min-h-0 grow basis-0 flex-col", inside ? SHEET : !choose && UNCHOSEN)}>
				<Rolling
					key={shown}
					part={`${id}${shown}`}
					top={
						inside ? (
							<div className="flex min-h-16 shrink-0 items-center gap-1 px-2.5 pt-2">
								<Button kind="plain" icon="back" label={`返回${panes[shown - 1]?.title ?? ""}`} state={state} onClick={leave} />
								<div className="min-w-0 grow">
									{filled(pane.head) ? (
										<Fill value={false}>
											<Nodes nodes={pane.head?.slice(0, 1)} />
										</Fill>
									) : (
										<h2 className="truncate font-cute text-[23px]/8">{pane.title}</h2>
									)}
								</div>
							</div>
						) : (
							<>
								{shell.header}
								{choose && <div className="shrink-0 px-4 pb-2">{choose}</div>}
							</>
						)
					}
					head={inside ? pane.head?.slice(1) : pane.head}
					nodes={pane.children}
					foot={pane.foot}
					gutter="px-4"
					className="enter grow basis-0"
					inner={!inside && shell.bottom ? "pb-28" : undefined}
				/>
				{!inside && shell.bottom}
			</div>
		);
	}
	return (
		<div ref={ref} className="flex min-w-0 flex-col gap-4">
			{choose ||
				(shown > 0 && (
					<div className="-ml-2 flex items-center gap-1">
						<Button kind="plain" icon="back" state={state} onClick={leave}>
							{from}
						</Button>
					</div>
				))}
			<Still
				key={shown}
				className={cn("enter", !choose && shown === 0 && UNCHOSEN)}
				head={pane.head}
				nodes={pane.children}
				foot={pane.foot}
			/>
		</div>
	);
}

export function SidebarNode({ id, end, side, foot, narrow = "drawer", label, children }: Sidebar) {
	const { steps } = useTree();
	const [ref, width] = useWidth<HTMLDivElement>();
	const fill = useFill();
	const shell = typeof fill === "object" ? fill : undefined;
	// 左边多半是目录，右边多半是要填的，宽一些
	const rem = (shell ? ROOMY : WIDTHS)[end ? "m" : "s"];
	const wide = width === 0 || width >= (rem + 26) * 16;
	const [open, setOpen] = useState(false);
	// 在抽屉里选好以后收起来
	useEffect(() => setOpen(false), [steps]);
	if (wide) {
		const aside = fill ? (
			<Rolling
				part={`${id}s`}
				top={!end && shell?.lead}
				nodes={side}
				foot={foot}
				gutter={shell && "px-4"}
				className={
					shell ? (end ? `${SHEET} my-4 mr-4 rounded-[38px] pt-5 shadow-[0_14px_30px_-14px_var(--shade)]` : "") : "-mx-3"
				}
			/>
		) : (
			<Still nodes={side} foot={foot} />
		);
		return (
			<div
				ref={ref}
				className={cn(
					"grid min-w-0",
					!shell && "gap-x-7",
					fill ? "min-h-0 grow basis-0 grid-rows-[minmax(0,1fr)]" : "items-start",
				)}
				style={{ gridTemplateColumns: end ? `minmax(0,1fr) ${rem}rem` : `${rem}rem minmax(0,1fr)` }}
			>
				{!end && aside}
				{fill ? (
					<Rolling
						part={`${id}m`}
						top={end && shell?.lead}
						nodes={children}
						gutter={shell && "px-6 xl:px-11"}
						className={shell ? (!end ? `${SHEET} rounded-l-[34px] pt-5 shadow-[0_0_26px_-14px_var(--shade)]` : "") : "-mx-3"}
						inner="gap-5"
					/>
				) : (
					<div className="flex min-w-0 flex-col gap-5">
						<Nodes nodes={children} />
					</div>
				)}
				{end && aside}
			</div>
		);
	}
	const content = (
		<>
			{narrow === "top" ? (
				<Still nodes={side} foot={foot} />
			) : (
				<div>
					<Button icon="more" onClick={() => setOpen(true)}>
						{label || "更多"}
					</Button>
					<Sheet open={open} onOpenChange={setOpen}>
						<SheetContent side={end ? "right" : "left"} aria-describedby={undefined} className="gap-0">
							<SheetTitle className="truncate py-5 pr-18 pl-5">{label || "更多"}</SheetTitle>
							<Rolling part={`${id}s`} nodes={side} foot={foot} gutter="px-5" className="grow" />
						</SheetContent>
					</Sheet>
				</div>
			)}
			<Nodes nodes={children} />
		</>
	);
	return shell ? (
		<div ref={ref} className="flex min-h-0 grow basis-0 flex-col">
			{shell.header}
			<Scroll className="grow" inner="flex flex-col gap-5 px-4 pt-1 pb-28">
				<Fill value={false}>{content}</Fill>
			</Scroll>
			{shell.bottom}
		</div>
	) : (
		<div ref={ref} className="flex min-w-0 flex-col gap-5">
			{content}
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
			"grid auto-cols-[minmax(4.25rem,1fr)] grid-flow-col gap-1.5 rounded-[26px] bg-strip p-2",
			"rounded-[20px] bg-paper shadow-[0_5px_12px_-5px_var(--shade)] -rotate-1",
			(o) => (
				<>
					<span className="block text-[15px]/5">{o.label}</span>
					{o.big && <span className="block text-2xl/8 font-semibold">{o.big}</span>}
					{o.note && <span className="block text-mut text-xs/4">{o.note}</span>}
				</>
			),
			"min-h-14 rounded-[20px] px-2 py-2 not-aria-pressed:hover:bg-[color-mix(in_oklab,var(--ink)_7%,transparent)]",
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
		"flex w-fit gap-1 rounded-[20px] bg-track p-1",
		"rounded-2xl bg-pick",
		(o) => (
			<>
				{o.label}
				{note(o)}
			</>
		),
		"h-10 rounded-2xl px-4 text-base not-aria-pressed:hover:bg-lilac aria-pressed:text-pick-ink",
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
