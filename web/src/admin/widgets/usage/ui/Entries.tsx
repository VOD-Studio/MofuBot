import { useState } from "react";
import { cn } from "#admin/shared/lib/utils.ts";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Text } from "#admin/shared/ui/field.tsx";
import { about, number, seconds, yuan } from "#common/format.ts";
import { type By, COLORS, type Group, grouped, priced, REST, sum } from "../lib/usage.ts";
import type { UsageRow } from "../model/types.ts";
import { Dot } from "./Dot.tsx";
import { Ring } from "./Ring.tsx";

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
	colorOf: (name: string) => string;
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

/** 页面上最多列出的行数，多出来的合并成一行，条目再多也不会变长 */
const SHOWN = COLORS.length + 1;

/** 各项的消耗：环形图加列表，点一行看细节 */
export function Spending({ rows, by, colorOf }: { rows: UsageRow[]; by: By; colorOf: (name: string) => string }) {
	const [active, setActive] = useState("");
	const [focus, setFocus] = useState<string | null>(null);
	const all = grouped(rows, by);
	const rest = all.filter((g) => colorOf(g.name) === REST);
	const lines = all.length <= SHOWN ? all : all.filter((g) => colorOf(g.name) !== REST);
	const line = (key: string, name: string, cost: number, calls: number, color: string, target: string) => (
		<li key={key} className="min-w-0">
			<button
				type="button"
				className={LINE}
				onClick={() => setFocus(target)}
				onPointerEnter={(e) => e.pointerType === "mouse" && cost > 0 && setActive(color)}
				onPointerLeave={(e) => e.pointerType === "mouse" && setActive("")}
			>
				<Line name={name} cost={cost} calls={calls} color={color} />
			</button>
		</li>
	);
	return (
		<div className="flex flex-col gap-x-8 gap-y-4 sm:flex-row sm:items-center">
			<Ring groups={all} colorOf={colorOf} active={active} onActive={setActive} />
			<ul className="-mx-3 flex min-w-0 flex-1 flex-col gap-0.5 sm:mx-0">
				{lines.map((g) => line(g.name, g.name, g.cost, g.calls, colorOf(g.name), g.name))}
				{all.length > SHOWN &&
					line(
						"",
						`其他 ${rest.length} 个`,
						rest.reduce((total, g) => total + g.cost, 0),
						rest.reduce((total, g) => total + g.calls, 0),
						REST,
						"",
					)}
			</ul>
			{focus !== null && <Everything groups={all} by={by} colorOf={colorOf} focus={focus} onClose={() => setFocus(null)} />}
		</div>
	);
}
