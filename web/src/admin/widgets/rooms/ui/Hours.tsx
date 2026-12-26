import { useRef, useState } from "react";
import type { ChatSettings } from "#admin/entities/site/model/types.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { useSettled } from "#admin/shared/ui/action.ts";
import { HOUR_LEVELS, hoursFrom, levelOf, periodsFrom } from "../lib/hours.ts";

const BARS = [
	{ height: 10, color: "var(--off-switch)" },
	{ height: 34, color: "#ffd257" },
	{ height: 62, color: "#7cbcff" },
	{ height: 96, color: "#ff8fae" },
] as const;

/** 24 根柱子表示一天里每个小时说多少，上下拖动调整，可以一次划过好几根 */
export function Hours({
	periods,
	onSave,
}: {
	periods: ChatSettings["periods"];
	onSave: (periods: ChatSettings["periods"]) => Promise<unknown>;
}) {
	const [draft, setDraft] = useSettled((hours: number[]) => onSave(periodsFrom(hours)));
	const [current, setCurrent] = useState(12);
	const [hover, setHover] = useState<number | null>(null);
	const box = useRef<HTMLDivElement>(null);
	const hours = draft ?? hoursFrom(periods);
	const set = (hour: number, level: number) => {
		const next = Math.min(HOUR_LEVELS.length - 1, Math.max(0, level));
		if (levelOf(hours[hour] ?? 1) === next) return;
		setDraft(hours.with(hour, HOUR_LEVELS[next]?.factor ?? 1));
	};
	const paint = (event: React.PointerEvent) => {
		const area = box.current?.getBoundingClientRect();
		if (!area) return;
		const hour = Math.min(23, Math.max(0, Math.floor(((event.clientX - area.left) / area.width) * 24)));
		setHover(hour);
		if (event.buttons !== 1) return;
		setCurrent(hour);
		set(hour, Math.floor((1 - (event.clientY - area.top) / area.height) * HOUR_LEVELS.length));
	};
	const shown = hover ?? null;
	return (
		<div className="mt-4">
			<h3 className="font-cute text-[19px]/6.5">什么时候话多</h3>
			<p className="h-5 text-mut text-sm">
				{shown === null ? "上下拖动调整，所有群共用" : `${shown} 点，${HOUR_LEVELS[levelOf(hours[shown] ?? 1)]?.label}`}
			</p>
			{/* biome-ignore lint/a11y/useSemanticElements: 一组滑杆，不需要 fieldset 的样式 */}
			<div
				ref={box}
				role="group"
				aria-label="每小时说多少"
				className="mt-3 grid touch-none grid-cols-[repeat(24,minmax(0,1fr))]"
				onPointerDown={(e) => {
					e.currentTarget.setPointerCapture(e.pointerId);
					paint(e);
				}}
				onPointerMove={paint}
				onPointerLeave={() => setHover(null)}
			>
				{hours.map((factor, hour) => {
					const level = levelOf(factor);
					const bar = BARS[level] ?? BARS[2];
					return (
						<div
							key={hour}
							role="slider"
							tabIndex={hour === current ? 0 : -1}
							aria-label={`${hour} 点`}
							aria-valuemin={0}
							aria-valuemax={HOUR_LEVELS.length - 1}
							aria-valuenow={level}
							aria-valuetext={HOUR_LEVELS[level]?.label}
							onFocus={() => setHover(hour)}
							onBlur={() => setHover(null)}
							onKeyDown={(e) => {
								const move = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
								const step = { ArrowUp: 1, ArrowDown: -1 }[e.key];
								if (!move && !step) return;
								e.preventDefault();
								if (step) return set(hour, level + step);
								const next = Math.min(23, Math.max(0, hour + (move ?? 0)));
								setCurrent(next);
								(box.current?.children[next] as HTMLElement | undefined)?.focus();
							}}
							className="flex h-24 cursor-ns-resize items-end rounded-full px-[1.5px]"
						>
							<span
								className={cn(
									"block w-full rounded-full transition-[height,background-color,filter] duration-300 ease-spring",
									hover === hour && "brightness-90",
								)}
								style={{ height: bar.height, background: bar.color }}
							/>
						</div>
					);
				})}
			</div>
			<div aria-hidden="true" className="mt-2 flex justify-between text-[13px] text-mut">
				<span>0 点</span>
				<span>12 点</span>
				<span>24 点</span>
			</div>
		</div>
	);
}
