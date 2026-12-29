import { useMemo, useState, useTransition } from "react";
import { useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Digits } from "#admin/shared/ui/digits.tsx";
import { Empty, Hint } from "#admin/shared/ui/display.tsx";
import { Tape } from "#admin/shared/ui/icon.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { about, number, yuan } from "#common/format.ts";
import { type By, painter, slots, sum, trial } from "../lib/usage.ts";
import { SPANS, USAGE_DAYS, type UsageFailure, type UsageRow, usageOf } from "../model/types.ts";
import { Chart } from "./Chart.tsx";
import { DayLimits } from "./DayLimits.tsx";
import { Spending } from "./Entries.tsx";
import { Failures } from "./Failures.tsx";

const named = <T extends { model: string }>(list: T[] | null) => (list ?? []).map((r) => ({ ...r, model: r.model || trial() }));
/** 位数多时用小一些的字，不会写到外面 */
const big = (text: string) => (text.length > 7 ? "text-2xl sm:text-4xl" : "text-[32px] sm:text-[58px]");
const spanName = (span: number) => (span === 1 ? "今天" : `最近 ${span} 天`);

export function UsageTab() {
	const [span, setSpan] = useState(USAGE_DAYS);
	// 滑块马上过去，图等读到了再换，不闪成占位
	const [chosen, setChosen] = useState(span);
	const [, start] = useTransition();
	const data = useData<{ usage: UsageRow[] | null; failures: UsageFailure[] | null }>(usageOf(span));
	const [by, setBy] = useState<By>("task");
	const [picked, setPicked] = useState("");
	const all = useMemo(() => named(data.usage), [data]);
	const bars = useMemo(() => slots(all, span), [all, span]);
	// 颜色按整段时间分配，点某一天时同一项不变色
	const colorOf = useMemo(() => painter(all, by), [all, by]);
	const only = bars.find((b) => b.key === picked);
	const rows = only ? only.rows : all;
	const label = only ? only.title : spanName(span);
	const calls = number(sum(rows, "calls"));
	const cost = yuan(sum(rows, "cost"));
	const failures = named(data.failures).filter((f) => !only || span === 1 || f.day === only.key);
	return (
		<>
			<div className="flex flex-wrap items-start gap-3.5">
				<p className="sr-only" aria-live="polite">
					{label}，{calls} 次调用，{cost}
				</p>
				<div className="relative rounded-[30px] max-sm:w-[calc(50%-0.4375rem)] max-sm:px-4 max-sm:py-4 sm:h-33 sm:w-75 bg-pink px-6.5 py-5.5">
					<Tape left={30} width={82} />
					<Digits value={calls} className={cn("font-cute", big(calls))} />
					<div className="mt-2 truncate text-mut">{label}的调用</div>
				</div>
				<div className="rounded-[30px] max-sm:w-[calc(50%-0.4375rem)] max-sm:px-4 max-sm:py-4 sm:h-33 sm:w-75 bg-sky px-6.5 py-5.5">
					<span aria-hidden="true" className="flex items-end gap-1 font-cute sm:h-14.5">
						<span className="pb-0.5 text-xl/none sm:pb-1 sm:text-3xl/none">{cost.slice(0, 1)}</span>
						<Digits value={cost.slice(1)} className={big(cost.slice(1))} />
					</span>
					<div className="mt-2 text-mut">估算费用</div>
				</div>
				<div className="flex max-w-full flex-wrap items-center gap-2.5 max-sm:order-first max-sm:w-full sm:ml-auto">
					<Seg
						label="周期"
						value={String(chosen)}
						items={SPANS.map((days) => [String(days), days === 1 ? "今天" : `${days} 天`])}
						onChange={(next) => {
							setChosen(Number(next));
							start(() => {
								setSpan(Number(next));
								setPicked("");
							});
						}}
					/>
					<DayLimits />
				</div>
			</div>
			{all.length === 0 ? (
				<Empty title="还没有用量">{span === 1 ? "今天没有调用过模型。" : `最近 ${span} 天没有调用过模型。`}</Empty>
			) : (
				<>
					<Chart key={span} slots={bars} span={span} picked={only?.key ?? ""} by={by} colorOf={colorOf} onPick={setPicked} />
					<Card
						title={by === "task" ? "用在哪里" : "用了哪些模型"}
						help="费用是估算的，按 1 美元 = 7 元折算。"
						actions={
							<Seg
								label="分类方式"
								value={by}
								items={[
									["task", "按用途"],
									["model", "按模型"],
								]}
								onChange={setBy}
							/>
						}
					>
						{rows.length > 0 ? <Spending rows={rows} by={by} colorOf={colorOf} /> : <Empty>这段时间没有调用过模型。</Empty>}
						<div>
							<Hint>{`一共用了 ${about(sum(rows, "input") + sum(rows, "output"))} token，失败 ${number(sum(rows, "errors"))} 次。`}</Hint>
						</div>
					</Card>
					<Failures failures={failures} />
				</>
			)}
		</>
	);
}
