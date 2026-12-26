import { type CSSProperties, useState } from "react";
import type { Model, ThinkingLevel } from "#admin/entities/model/model/types.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Robot } from "./Robot.tsx";

type Level = Model["thinking"];

const LEVELS: { id: ThinkingLevel; label: string; hint: string; color: string; pale: string; face: number }[] = [
	{ id: "off", label: "不想", hint: "直接回答，最快也最省。", color: "#c9c0dc", pale: "#d8d0e6", face: 0 },
	{ id: "minimal", label: "极低", hint: "只想一下下，几乎不用等。", color: "#a5dfe8", pale: "#bdeaf1", face: 1 },
	{ id: "low", label: "低", hint: "稍微想一想。", color: "#8fcdff", pale: "#a9daff", face: 1 },
	{ id: "medium", label: "中", hint: "想清楚再说。", color: "#bda6f5", pale: "#cdbbfa", face: 2 },
	{ id: "high", label: "高", hint: "仔细推敲，要多等一会儿。", color: "#ff9dbb", pale: "#ffb3ca", face: 3 },
	{ id: "xhigh", label: "很高", hint: "反复推敲，要等得更久。", color: "#ffa77f", pale: "#ffbd9d", face: 3 },
	{ id: "max", label: "最高", hint: "想到底，最慢也最贵。", color: "#ffcf4d", pale: "#ffdf80", face: 4 },
];
/** 不知道模型支持哪几档时让人自己挑，保存时会确认 */
const COMMON: ThinkingLevel[] = ["off", "low", "medium", "high", "max"];

/** 换模型时留下仍然能用的设置，否则让模型自己定 */
export const supported = (value: Level | undefined, levels?: ThinkingLevel[]): Level =>
	value && (!levels || levels.includes(value)) ? value : "";

/** 思考程度的拖拉条，只列出 levels 里的档位。拖动时跟着手指走，松开后落到最近的一档。空值表示由模型自己决定 */
export function Thinking({
	value,
	levels = COMMON,
	onChange,
}: {
	value: Level;
	levels?: ThinkingLevel[];
	onChange: (value: Level) => void;
}) {
	// 已经保存的档位即使不在列表里也要显示出来
	const stops = LEVELS.filter((l) => l.id === value || levels.includes(l.id));
	const last = stops.length - 1;
	/** 没有设置时停在中间，只作示意 */
	const rest = Math.floor(last / 2);
	const chosen = stops.findIndex((l) => l.id === value);
	const level = chosen < 0 ? rest : chosen;
	const [drag, setDrag] = useState<number | null>(null);
	const at = drag ?? level;
	const shown = stops[Math.round(at)] ?? stops[rest];
	/** 只有一档时停在中间 */
	const place = (i: number) => (last > 0 ? i / last : 0.5);
	const idle = chosen < 0 && drag === null;
	const set = (next: number) => onChange(stops[Math.min(last, Math.max(0, Math.round(next)))]?.id ?? "");
	return (
		<div className="flex min-w-0 flex-col gap-1.5">
			<div className="flex items-center justify-between gap-3">
				<h3 id="thinking" className="font-cute text-lg/6.5">
					思考
				</h3>
				<button
					type="button"
					aria-pressed={chosen < 0}
					onClick={() => onChange(chosen < 0 ? (stops[rest]?.id ?? "") : "")}
					className="h-9 rounded-[14px] bg-off px-3 font-cute text-[15px] transition-colors not-aria-pressed:hover:bg-lilac aria-pressed:bg-sun aria-pressed:text-plum"
				>
					让模型自己定
				</button>
			</div>
			<div
				data-idle={idle}
				data-drag={drag !== null}
				className="slider relative mt-3 h-21 touch-pan-y select-none"
				style={
					{ "--at": place(at), "--level": shown?.color, "--stripe-a": shown?.color, "--stripe-b": shown?.pale } as CSSProperties
				}
			>
				<div className="absolute inset-x-0 top-3.5 h-7 overflow-hidden rounded-full bg-field">
					<div className="slider-fill striped h-full rounded-full" />
				</div>
				<div aria-hidden="true" className="absolute inset-x-7 inset-y-0">
					{stops.map((l, i) => (
						<span key={l.id} className="absolute top-0 flex w-0 flex-col items-center" style={{ left: `${place(i) * 100}%` }}>
							<span
								className={cn("mt-6 size-2.5 rounded-full transition-colors", i <= at && !idle ? "bg-white/85" : "bg-mut/35")}
							/>
							<span
								className={cn(
									"mt-6.5 font-cute text-base/5 whitespace-nowrap transition-colors",
									!idle && l === shown ? "text-ink" : "text-mut",
								)}
							>
								{l.label}
							</span>
						</span>
					))}
					<span className="slider-thumb absolute top-0">
						<Robot level={shown?.face ?? 0} />
					</span>
				</div>
				<input
					type="range"
					min={0}
					max={last}
					step="any"
					value={at}
					aria-labelledby="thinking"
					aria-valuetext={idle ? "让模型自己定" : shown?.label}
					onChange={(e) => setDrag(e.currentTarget.valueAsNumber)}
					onPointerDown={() => setDrag(level)}
					onPointerUp={(e) => {
						set(e.currentTarget.valueAsNumber);
						setDrag(null);
					}}
					onPointerCancel={() => setDrag(null)}
					onKeyDown={(e) => {
						const step = { ArrowLeft: -1, ArrowDown: -1, ArrowRight: 1, ArrowUp: 1, Home: -last, End: last, " ": 0 }[e.key];
						if (step === undefined) return;
						e.preventDefault();
						set(level + step);
					}}
					className="slider-input absolute inset-0 m-0 size-full cursor-grab appearance-none rounded-3xl bg-transparent opacity-0 active:cursor-grabbing"
				/>
				<span aria-hidden="true" className="slider-focus" />
			</div>
			<Hint>{idle ? "由模型自己决定想多久。" : shown?.hint}保存时会问一次服务商，不支持会告诉你。</Hint>
		</div>
	);
}
