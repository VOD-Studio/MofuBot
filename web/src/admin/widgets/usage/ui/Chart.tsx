import { memo, useEffect, useLayoutEffect, useRef, useState } from "react";
import { cn } from "#admin/shared/lib/utils.ts";
import { number } from "#common/format.ts";
import { type By, busiest, grouped, type Paint, priced, type Slot, sideOf, stack, sum, ticks, WEEK } from "../lib/usage.ts";
import { Dot } from "./Dot.tsx";

/** 说明里最多列出的项数 */
const TIP = 8;
/** 最高的柱子上方留出的高度，放得下框 */
const HEAD = 26;
/** 说明和框之间的空隙 */
const GAP = 16;
/** 说明可以伸进页面右边留白里的宽度 */
const BLEED = 14;

/** 元素现在的大小，还没有量到时是 0 */
function useSize<T extends HTMLElement>() {
	const ref = useRef<T>(null);
	const [size, setSize] = useState({ w: 0, h: 0 });
	useLayoutEffect(() => {
		const el = ref.current;
		if (!el) return;
		const measure = () =>
			setSize((now) => (now.w === el.offsetWidth && now.h === el.offsetHeight ? now : { w: el.offsetWidth, h: el.offsetHeight }));
		measure();
		const observer = new ResizeObserver(measure);
		observer.observe(el);
		return () => observer.disconnect();
	}, []);
	return [ref, size] as const;
}

/**
 * 每天或每小时一根柱子。指着一根时，框和说明滑到它那里并跟着变大小，说明放在有空的一边；
 * 点中后由 onPick 让整页只看它，再点一次看全部
 */
export function Chart({
	slots,
	span,
	picked,
	by,
	colorOf,
	onPick,
}: {
	slots: Slot[];
	span: number;
	picked: string;
	by: By;
	colorOf: Paint;
	onPick: (key: string) => void;
}) {
	const [chart, { w: width, h: height }] = useSize<HTMLDivElement>();
	const [body, tip] = useSize<HTMLDivElement>();
	const [at, setAt] = useState(slots.length - 1);
	// jump 时直接放好，不从上一次的地方滑过来
	const [show, setShow] = useState<"" | "jump" | "on">("");
	const side = useRef<1 | -1>(1);
	const hiding = useRef(0);
	useEffect(() => () => clearTimeout(hiding.current), []);
	useEffect(() => {
		if (show !== "jump") return;
		// 先画出放好的样子，再打开过渡
		let frame = requestAnimationFrame(() => {
			frame = requestAnimationFrame(() => setShow("on"));
		});
		return () => cancelAnimationFrame(frame);
	}, [show]);
	useEffect(() => {
		if (!show) return;
		// 触屏上没有移开，点别处就收起
		const outside = (e: PointerEvent) => !chart.current?.contains(e.target as Node) && setShow("");
		document.addEventListener("pointerdown", outside);
		return () => document.removeEventListener("pointerdown", outside);
	}, [show, chart]);

	const over = (i: number) => {
		clearTimeout(hiding.current);
		setAt(i);
		setShow((now) => now || "jump");
	};
	// 从一根移到另一根时会先离开，等一下再收起
	const leave = () => {
		clearTimeout(hiding.current);
		hiding.current = window.setTimeout(() => setShow(""), 90);
	};

	const count = slots.length;
	const slot = slots[Math.min(at, count - 1)] as Slot;
	const step = width / count;
	const bar = Math.max(2, Math.min(64, step * 0.76));
	const peak = Math.max(1, ...slots.map((s) => sum(s.rows, "calls")));
	const pad = count > 60 ? 4 : 7;
	const center = step * (Math.min(at, count - 1) + 0.5);
	const half = bar / 2 + pad + GAP;
	const tall = (sum(slot.rows, "calls") / peak) * Math.max(0, height - HEAD);
	side.current = sideOf(side.current, { center, half, width: tip.w, room: width + BLEED });
	const left = side.current === 1 ? center + half : center - half - tip.w;
	const x = Math.max(0, Math.min(left, width + BLEED - tip.w));
	const y = Math.min(Math.max(height - tall - 12, -10), height - tip.h);
	const groups = busiest(grouped(slot.rows, by));
	const more = groups.slice(TIP);
	const labels = ticks(count, span);
	const still = show !== "on";
	return (
		<div>
			<p className="mb-2 text-mut text-sm">{span === 1 ? "每小时的调用次数" : "每天的调用次数"}</p>
			{/* biome-ignore lint/a11y/useSemanticElements: fieldset 会改变里面的定位 */}
			<div
				ref={chart}
				role="group"
				aria-label={span === 1 ? "每小时的调用次数" : "每天的调用次数"}
				className="relative h-70 sm:h-85"
				onPointerLeave={(e) => e.pointerType === "mouse" && leave()}
			>
				<span
					aria-hidden="true"
					className={cn(
						"pointer-events-none absolute -bottom-1.75 left-0 rounded-[14px] bg-cool ease-out-soft",
						still ? "transition-opacity duration-200" : "transition-[transform,width,height,opacity] duration-380",
						!show && "opacity-0",
					)}
					style={{
						width: bar + pad * 2,
						height: Math.max(16, tall + 18),
						transform: `translateX(${center - bar / 2 - pad}px)`,
					}}
				/>
				<Bars slots={slots} peak={peak} picked={picked} by={by} colorOf={colorOf} onOver={over} onLeave={leave} onPick={onPick} />
				<div
					aria-hidden="true"
					className={cn(
						"pointer-events-none absolute top-0 left-0 z-10 overflow-hidden rounded-3xl bg-paper shadow-[0_14px_30px_-10px_var(--shade),0_0_0_4px_var(--sky)] ease-out-soft",
						still ? "transition-opacity duration-200" : "transition-[transform,width,height,opacity] duration-420",
						!show && "opacity-0",
					)}
					style={{ width: tip.w, height: tip.h, transform: `translate(${x}px, ${y}px)` }}
				>
					<div ref={body} className="absolute top-0 left-0 w-max min-w-52 max-w-72 px-4.5 pt-3.5 pb-4">
						<p className="flex items-baseline gap-2 whitespace-nowrap">
							<span className="font-cute text-[19px]/6.5">{slot.title}</span>
							<span className="text-mut text-sm">{slot.note}</span>
						</p>
						<p className="text-mut whitespace-nowrap tabular-nums">
							{slot.rows.length > 0 ? priced({ cost: sum(slot.rows, "cost"), calls: sum(slot.rows, "calls") }) : "没有调用过模型"}
						</p>
						{groups.length > 0 && (
							<ul className="mt-1.5">
								{groups.slice(0, TIP).map((g) => (
									<li key={g.name} className="flex h-6.75 items-center gap-2.5">
										<Dot color={colorOf(g.name)} />
										<span className="min-w-0 flex-1 truncate pr-4">{g.name}</span>
										<span className="font-cute tabular-nums">{number(g.calls)}</span>
									</li>
								))}
								{more.length > 0 && (
									<li className="text-mut text-sm">
										另外 {more.length} 个，共 {number(more.reduce((total, g) => total + g.calls, 0))} 次
									</li>
								)}
							</ul>
						)}
					</div>
				</div>
			</div>
			<div aria-hidden="true" className="relative mt-3.5 h-5 text-mut text-xs sm:text-sm">
				{labels.map((i) => {
					const spread = count <= WEEK || (i > 0 && i < count - 1);
					return (
						<span
							key={i}
							className={cn("absolute top-0 whitespace-nowrap", spread ? "-translate-x-1/2" : i > 0 && "right-0")}
							style={spread ? { left: `${((i + 0.5) / count) * 100}%` } : undefined}
						>
							{slots[i]?.tick}
						</span>
					);
				})}
			</div>
		</div>
	);
}

/** 柱子不随指着的那根变化，单独记住，移动时只更新框和说明 */
const Bars = memo(
	function Bars({
		slots,
		peak,
		picked,
		by,
		colorOf,
		onOver,
		onLeave,
		onPick,
	}: {
		slots: Slot[];
		peak: number;
		picked: string;
		by: By;
		colorOf: Paint;
		onOver: (i: number) => void;
		onLeave: () => void;
		onPick: (key: string) => void;
	}) {
		return (
			<div className="absolute inset-0 flex">
				{slots.map((s, i) => {
					const calls = sum(s.rows, "calls");
					return (
						<button
							key={s.key}
							type="button"
							aria-pressed={s.key === picked}
							aria-label={`${s.title}，${number(calls)} 次`}
							onPointerEnter={() => onOver(i)}
							onFocus={(e) => e.currentTarget.matches(":focus-visible") && onOver(i)}
							onBlur={onLeave}
							onClick={() => {
								onOver(i);
								onPick(s.key === picked ? "" : s.key);
							}}
							className={cn(
								"flex min-w-0 flex-1 flex-col items-center justify-end rounded-xl transition-opacity duration-250",
								picked && s.key !== picked && "opacity-35",
							)}
						>
							<span
								className="flex w-[76%] min-w-0.5 max-w-16 origin-bottom flex-col-reverse gap-0.5"
								style={{
									height: calls > 0 ? `calc((100% - ${HEAD}px) * ${calls / peak})` : 3,
									animation: `grow .6s var(--spring) ${Math.round((i * 420) / slots.length)}ms both`,
								}}
							>
								{calls === 0 && <span className="grow rounded-full bg-off-deep" />}
								{stack(grouped(s.rows, by), colorOf).map((part) => (
									<span
										key={part.color}
										className={cn("min-h-0.5 basis-0", slots.length > 60 ? "rounded-xs" : "rounded-md")}
										style={{ flexGrow: part.calls, background: part.color }}
									/>
								))}
							</span>
						</button>
					);
				})}
			</div>
		);
	},
	// 几个回调每次都是新的，但做的事一样
	(a, b) => a.slots === b.slots && a.picked === b.picked && a.by === b.by && a.colorOf === b.colorOf,
);
