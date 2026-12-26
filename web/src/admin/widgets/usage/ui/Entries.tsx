import { useState } from "react";
import { cn } from "#admin/shared/lib/utils.ts";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Text } from "#admin/shared/ui/field.tsx";
import { about, number, seconds, yuan } from "#common/format.ts";
import { type By, busiest, type Group, grouped, type Paint, priced, REST, SHOWN, sum } from "../lib/usage.ts";
import type { UsageRow } from "../model/types.ts";
import { Dot } from "./Dot.tsx";

const LINE = "flex min-h-11 w-full items-center gap-3 rounded-2xl px-3 text-left transition-colors hover:bg-off";
/** 一行：色点、名称、次数和费用 */
const Line = ({ name, cost, calls, color }: { name: string; cost: number; calls: number; color: string }) => (
	<>
		<Dot color={color} />
		<span className="min-w-0 flex-1 truncate">{name}</span>
		{cost > 0 && <span className="shrink-0 text-mut text-sm tabular-nums">{number(calls)} 次</span>}
		<span className="min-w-14 shrink-0 text-right font-cute text-lg tabular-nums">
			{cost > 0 ? yuan(cost) : `${number(calls)} 次`}
		</span>
	</>
);

/** 弹窗里的一项，点开看细节 */
function Entry({ group, color, by, open }: { group: Group; color: string; by: By; open: boolean }) {
	const { rows, calls } = group;
	const parts = grouped(rows, by === "model" ? "task" : "model");
	const facts: [string, string, boolean][] = [
		["调用", `${number(calls)} 次`, true],
		["平均用时", seconds(rows.reduce((total, r) => total + r.avg_ms * r.calls, 0) / calls), true],
		["输入", about(sum(rows, "input")), sum(rows, "input") > 0],
		["其中缓存", about(sum(rows, "cached")), sum(rows, "cached") > 0],
		["输出", about(sum(rows, "output")), sum(rows, "output") > 0],
		["失败", `${number(sum(rows, "errors"))} 次`, sum(rows, "errors") > 0],
		["中途取消", `${number(sum(rows, "stopped"))} 次`, sum(rows, "stopped") > 0],
	];
	return (
		<li className="min-w-0">
			<details open={open} className="rounded-2xl transition-colors open:bg-off">
				<summary className={cn(LINE, "list-none [&::-webkit-details-marker]:hidden")}>
					<Line {...group} color={color} />
				</summary>
				<div className="flex flex-col gap-3 px-3 pt-1 pb-4">
					<dl className="grid grid-cols-[repeat(auto-fill,minmax(6rem,1fr))] gap-x-4 gap-y-2.5">
						{facts.map(
							([label, value, show]) =>
								show && (
									<div key={label}>
										<dt className="text-mut text-sm">{label}</dt>
										<dd className="tabular-nums">{value}</dd>
									</div>
								),
						)}
					</dl>
					{parts.length > 1 && (
						<ul className="flex flex-col gap-1 text-sm">
							{parts.map((part) => (
								<li key={part.name} className="flex gap-3">
									<span className="min-w-0 flex-1 truncate">{part.name}</span>
									<span className="shrink-0 text-mut tabular-nums">{priced(part)}</span>
								</li>
							))}
						</ul>
					)}
				</div>
			</details>
		</li>
	);
}

/** 全部条目，可以按名称查找，focus 是打开时展开的一项 */
function Everything({
	groups,
	by,
	colorOf,
	focus,
	onClose,
}: {
	groups: Group[];
	by: By;
	colorOf: Paint;
	focus: string;
	onClose: () => void;
}) {
	const [query, setQuery] = useState("");
	const list = groups.filter((g) => g.name.toLowerCase().includes(query.trim().toLowerCase()));
	// 点开的那项放在最前面，不用往下找
	const order = [...list.filter((g) => g.name === focus), ...list.filter((g) => g.name !== focus)];
	return (
		<Dialog title={by === "model" ? "各模型的消耗" : "各用途的消耗"} onClose={onClose}>
			{groups.length > SHOWN && <Text value={query} onChange={setQuery} placeholder="查找" aria-label="查找" />}
			<ul className="-mx-3 flex min-w-0 flex-col gap-0.5">
				{order.map((g) => (
					<Entry key={g.name} group={g} color={colorOf(g.name)} by={by} open={g.name === focus} />
				))}
			</ul>
			{list.length === 0 && <Hint>没有找到。</Hint>}
			{list.some((g) => g.cost === 0) && <Hint>只写了次数的是免费，或者没有填价格。价格在“能力”的“模型”里填。</Hint>}
		</Dialog>
	);
}

/** 各项用了多少次，点一项看细节。项数再多也只占这么大 */
export function Spending({ rows, by, colorOf }: { rows: UsageRow[]; by: By; colorOf: Paint }) {
	const [focus, setFocus] = useState<string | null>(null);
	const all = grouped(rows, by);
	const rest = all.filter((g) => colorOf(g.name) === REST);
	const lines = busiest(all.filter((g) => colorOf(g.name) !== REST)).map((g) => ({ ...g, title: g.name }));
	if (rest.length > 0)
		lines.push({
			name: "",
			title: `其他 ${rest.length} 个`,
			rows: [],
			cost: rest.reduce((total, g) => total + g.cost, 0),
			calls: rest.reduce((total, g) => total + g.calls, 0),
		});
	const top = Math.max(1, ...lines.map((g) => g.calls));
	return (
		<>
			<ul className="-mx-3 grid grid-cols-2 gap-x-1 gap-y-1 sm:gap-x-4 lg:grid-cols-3">
				{lines.map((g) => (
					<li key={g.name} className="min-w-0">
						<button
							type="button"
							onClick={() => setFocus(g.name)}
							className="w-full rounded-2xl px-3 py-2.5 text-left transition-colors hover:bg-off"
						>
							<span className="flex items-baseline gap-2.5">
								<span className="min-w-0 flex-1 truncate">{g.title}</span>
								{g.cost > 0 && <span className="shrink-0 text-mut text-sm tabular-nums max-sm:hidden">{yuan(g.cost)}</span>}
								<span className="shrink-0 font-cute text-[19px]/6 tabular-nums">{number(g.calls)}</span>
							</span>
							<span aria-hidden="true" className="mt-1.5 block h-3 overflow-hidden rounded-full bg-off">
								<span
									className="block h-full rounded-full transition-transform duration-550 ease-out-soft"
									style={{
										background: colorOf(g.name),
										transform: `translateX(${(g.calls / top) * 100 - 100}%)`,
									}}
								/>
							</span>
						</button>
					</li>
				))}
			</ul>
			{focus !== null && <Everything groups={all} by={by} colorOf={colorOf} focus={focus} onClose={() => setFocus(null)} />}
		</>
	);
}
