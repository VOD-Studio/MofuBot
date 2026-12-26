import { useState } from "react";
import { cn } from "#admin/shared/lib/utils.ts";
import { Popover, PopoverAnchor, PopoverContent } from "#admin/shared/ui/base/popover.tsx";
import { number, yuan } from "#common/format.ts";
import { type By, COLORS, dayOf, type Group, grouped, priced, REST, sum, WEEK } from "../lib/usage.ts";
import type { UsageRow } from "../model/types.ts";
import { Dot } from "./Dot.tsx";

/** 提示框里最多列出的项数 */
const TIP = 8;

/** 每天一根柱子，指着或点一下列出当天各项的消耗，点中后整页只看那天 */
export function Trend({
	rows,
	days,
	day,
	by,
	colorOf,
	onDay,
}: {
	rows: UsageRow[];
	days: string[];
	day: string;
	by: By;
	colorOf: (name: string) => string;
	onDay: (day: string) => void;
}) {
	const [tip, setTip] = useState("");
	const byDay = Map.groupBy(rows, (r) => r.day);
	const paid = days.some((d) => sum(byDay.get(d) ?? [], "cost") > 0);
	const key = paid ? "cost" : "calls";
	const say = (value: number) => (paid ? yuan(value) : number(value));
	const peak = Math.max(...days.map((d) => sum(byDay.get(d) ?? [], key)));
	const labelled = days.length <= WEEK;
	const today = days.length - 1;
	return (
		<div className="flex flex-col gap-2">
			<p className="text-mut text-sm">
				{paid ? "每天的费用" : "每天的调用次数"}
				{!labelled && `，最多的一天 ${say(peak)}`}
			</p>
			<div className={cn("flex h-52 items-stretch", labelled ? "gap-2 sm:gap-4" : "gap-1 sm:gap-1.5")}>
				{days.map((d, i) => {
					const list = byDay.get(d) ?? [];
					const value = sum(list, key);
					const groups = grouped(list, by);
					const over = groups.slice(TIP);
					const shown = labelled || i === 0 || i === today || i === Math.floor(today / 2);
					return (
						<Popover key={d} open={tip === d} onOpenChange={(open) => !open && setTip((now) => (now === d ? "" : now))}>
							<PopoverAnchor asChild>
								<button
									type="button"
									aria-pressed={d === day}
									aria-label={`${dayOf(d)}，${say(value)}`}
									disabled={list.length === 0}
									onPointerEnter={(e) => e.pointerType === "mouse" && setTip(d)}
									onPointerLeave={(e) => e.pointerType === "mouse" && setTip("")}
									onFocus={(e) => e.currentTarget.matches(":focus-visible") && setTip(d)}
									onBlur={() => setTip("")}
									onClick={() => {
										setTip(d);
										onDay(d === day ? "" : d);
									}}
									className={cn(
										"group relative flex min-w-0 flex-1 flex-col rounded-xl pb-6 transition-opacity disabled:cursor-default",
										day && d !== day && "opacity-40 hover:opacity-100",
									)}
								>
									<span className="flex min-h-0 w-full flex-1 flex-col items-center justify-end">
										{labelled && value > 0 && <span className="text-mut text-xs tabular-nums sm:text-sm">{say(value)}</span>}
										{value === 0 ? (
											<span className="h-1 w-full max-w-14 rounded-full bg-off-deep" />
										) : (
											<span
												className="mt-1 flex min-h-1.5 w-full max-w-14 origin-bottom flex-col-reverse gap-0.5 overflow-hidden rounded-lg"
												style={{ height: `${(value / peak) * 100}%`, animation: "grow .6s var(--out) both" }}
											>
												{stack(groups, key, colorOf).map((part) => (
													<span
														key={part.color}
														className="min-h-0.5 basis-0"
														style={{ flexGrow: part.value / value, background: part.color }}
													/>
												))}
											</span>
										)}
									</span>
									{shown && (
										<span
											aria-hidden="true"
											className={cn(
												"absolute bottom-0 whitespace-nowrap text-xs sm:text-sm",
												d === day ? "text-ink" : "text-mut",
												labelled || (i !== 0 && i !== today) ? "left-1/2 -translate-x-1/2" : i === 0 ? "left-0" : "right-0",
											)}
										>
											{i === today ? "今天" : labelled ? Number(d.slice(8)) : dayOf(d)}
										</span>
									)}
								</button>
							</PopoverAnchor>
							<PopoverContent
								side="top"
								align="center"
								collisionPadding={12}
								onOpenAutoFocus={(e) => e.preventDefault()}
								onCloseAutoFocus={(e) => e.preventDefault()}
								className="pointer-events-none w-72 max-w-[calc(100vw-1.5rem)] px-4.5 py-3.5"
							>
								<p className="flex items-baseline justify-between gap-3 pb-1.5">
									<span className="font-cute text-lg">{dayOf(d)}</span>
									<span className="text-sm tabular-nums">
										{priced({ name: "", rows: list, cost: sum(list, "cost"), calls: sum(list, "calls") })}
									</span>
								</p>
								<ul className="flex flex-col gap-1 text-sm">
									{groups.slice(0, TIP).map((g) => (
										<li key={g.name} className="flex items-center gap-2">
											<Dot color={colorOf(g.name)} />
											<span className="min-w-0 flex-1 truncate">{g.name}</span>
											<span className="shrink-0 text-mut tabular-nums">{priced(g)}</span>
										</li>
									))}
									{over.length > 0 && (
										<li className="text-mut">
											另外 {over.length} 个，共 {number(over.reduce((total, g) => total + g.calls, 0))} 次
										</li>
									)}
								</ul>
							</PopoverContent>
						</Popover>
					);
				})}
			</div>
		</div>
	);
}

/** 一根柱子从下到上的各段，同色的合成一段 */
export const stack = (groups: Group[], key: "cost" | "calls", colorOf: (name: string) => string) =>
	[...COLORS, REST]
		.map((color) => ({
			color,
			value: groups.reduce((total, g) => (colorOf(g.name) === color ? total + g[key] : total), 0),
		}))
		.filter((part) => part.value > 0);
