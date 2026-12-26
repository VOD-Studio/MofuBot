import { useState } from "react";
import { useData } from "#admin/shared/api/query.ts";
import { Empty, Hint } from "#admin/shared/ui/display.tsx";
import { Card, Page } from "#admin/shared/ui/page.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { about, number, yuan } from "#common/format.ts";
import { type By, COLORS, dayOf, grouped, lastDays, REST, sum, trial, WEEK } from "../lib/usage.ts";
import { USAGE, USAGE_DAYS, type UsageFailure, type UsageRow } from "../model/types.ts";
import { Spending } from "./Entries.tsx";
import { Failures } from "./Failures.tsx";
import { Trend } from "./Trend.tsx";

const Stat = ({ value, label, className }: { value: string; label: string; className: string }) => (
	<div className={`flex min-w-0 flex-col-reverse rounded-4xl px-6 py-4 ${className}`}>
		<dt className="text-mut text-sm">{label}</dt>
		<dd className="truncate font-cute max-sm:text-2xl text-4xl/12 tabular-nums">{value}</dd>
	</div>
);

export function UsagePage() {
	const data = useData<{ usage: UsageRow[] | null; failures: UsageFailure[] | null }>(USAGE);
	const named = <T extends { model: string }>(list: T[] | null) => (list ?? []).map((r) => ({ ...r, model: r.model || trial() }));
	const [by, setBy] = useState<By>("model");
	const [month, setMonth] = useState(false);
	const [picked, setDay] = useState("");
	const all = named(data.usage);
	const recent = lastDays(USAGE_DAYS);
	const today = recent.at(-1) ?? "";
	const used = new Set(all.map((r) => r.day));
	// 刚开始用的时候，前面空着的日子不画
	const first = recent.findIndex((d) => used.has(d));
	const days = recent.slice(month ? Math.min(Math.max(first, 0), USAGE_DAYS - WEEK) : -WEEK);
	const day = days.includes(picked) ? picked : "";
	const within = (r: { day: string }) => (day ? r.day === day : days.includes(r.day));
	const rows = all.filter(within);
	// 颜色按图里这几天的合计分配，点某一天时同一个模型不变色
	const order = grouped(
		all.filter((r) => days.includes(r.day)),
		by,
	).map((g) => g.name);
	const colorOf = (name: string) => COLORS[order.indexOf(name)] ?? REST;
	const label = day ? (day === today ? "今天" : dayOf(day)) : `最近 ${month ? USAGE_DAYS : WEEK} 天`;
	const range = day === today && !month ? "today" : month ? "month" : "week";
	return (
		<Page
			title="用量"
			actions={
				<Seg
					label="时间"
					value={range}
					items={[
						["today", "今天"],
						["week", `${WEEK} 天`],
						["month", `${USAGE_DAYS} 天`],
					]}
					onChange={(next) => {
						setMonth(next === "month");
						setDay(next === "today" ? today : "");
					}}
				/>
			}
		>
			{all.length === 0 ? (
				<Empty title="还没有用量">最近 {USAGE_DAYS} 天没有调用过模型。</Empty>
			) : (
				<>
					<dl className="grid grid-cols-2 gap-3 xl:grid-cols-4">
						<Stat label={`${label}的调用`} value={number(sum(rows, "calls"))} className="bg-pink" />
						<Stat label="估算费用" value={yuan(sum(rows, "cost"))} className="bg-sky" />
						<Stat label="token" value={about(sum(rows, "input") + sum(rows, "output"))} className="bg-lemon" />
						<Stat label="失败" value={number(sum(rows, "errors"))} className="bg-mint" />
					</dl>
					<Card
						title="消耗"
						actions={
							<Seg
								label="分类方式"
								value={by}
								items={[
									["model", "按模型"],
									["task", "按用途"],
								]}
								onChange={setBy}
							/>
						}
					>
						{rows.length > 0 ? <Spending rows={rows} by={by} colorOf={colorOf} /> : <Empty>这段时间没有调用过模型。</Empty>}
						<Trend rows={all} days={days} day={day} by={by} colorOf={colorOf} onDay={setDay} />
						<Hint>点一天只看那天，点一行看细节。费用是估算的，按 1 美元 = 7 元折算。</Hint>
					</Card>
					<Failures failures={named(data.failures).filter(within)} />
				</>
			)}
		</Page>
	);
}
