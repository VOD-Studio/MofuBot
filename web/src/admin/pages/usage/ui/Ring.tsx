import { cn } from "#admin/shared/lib/utils.ts";
import { number, yuan } from "#common/format.ts";
import type { Group } from "../lib/usage.ts";
import { stack } from "./Trend.tsx";

const RADIUS = 42;
const ROUND = 2 * Math.PI * RADIUS;
/** 段与段之间的空隙 */
const GAP = 2;

/** 各项占多少的环形图，指着一段在中间显示它，平时显示合计 */
export function Ring({
	groups,
	colorOf,
	active,
	onActive,
}: {
	groups: Group[];
	colorOf: (name: string) => string;
	active: string;
	onActive: (color: string) => void;
}) {
	const key = groups.some((g) => g.cost > 0) ? "cost" : "calls";
	const total = groups.reduce((all, g) => all + g[key], 0);
	const say = (value: number) => (key === "cost" ? yuan(value) : number(value));
	const parts = stack(groups, key, colorOf);
	const part = parts.find((v) => v.color === active);
	const same = groups.filter((g) => g[key] > 0 && colorOf(g.name) === active);
	let from = 0;
	return (
		<div className="relative mx-auto size-48 shrink-0">
			<svg viewBox="0 0 100 100" aria-hidden="true" className="size-full -rotate-90">
				{parts.map(({ color, value }) => {
					const length = (value / total) * ROUND;
					const gap = parts.length > 1 ? Math.min(GAP, length / 2) : 0;
					const start = from;
					from += length;
					return (
						<circle
							key={color}
							cx="50"
							cy="50"
							r={RADIUS}
							fill="none"
							strokeWidth="13"
							strokeDasharray={`${length - gap} ${ROUND}`}
							strokeDashoffset={-start}
							style={{ stroke: color }}
							className={cn("transition-opacity", part && color !== active && "opacity-30")}
							onPointerEnter={() => onActive(color)}
							onPointerLeave={(e) => e.pointerType === "mouse" && onActive("")}
						/>
					);
				})}
			</svg>
			<div className="pointer-events-none absolute inset-9 flex flex-col items-center justify-center text-center">
				<span className="font-cute text-3xl/9 tabular-nums">{say(part ? part.value : total)}</span>
				<span className="line-clamp-2 wrap-anywhere text-mut text-xs/4">
					{part ? `${same.length === 1 ? same[0]?.name : "其他"} ${Math.round((part.value / total) * 100)}%` : "合计"}
				</span>
			</div>
		</div>
	);
}
