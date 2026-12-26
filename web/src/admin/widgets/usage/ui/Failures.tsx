import { Link } from "@tanstack/react-router";
import { Problem } from "#admin/shared/ui/display.tsx";
import { Advanced } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import type { UsageFailure } from "../model/types.ts";

/** 失败的调用。还没恢复的直接列出来，之后又成功过的收起 */
export function Failures({ failures }: { failures: UsageFailure[] }) {
	const list = [...Map.groupBy(failures, (f) => f.model)].map(([name, all]) => {
		const reasons = [...Map.groupBy(all, (f) => f.error)]
			.map(([error, same]) => ({ error, count: same.reduce((total, f) => total + f.count, 0) }))
			.sort((a, b) => b.count - a.count);
		return {
			name,
			count: reasons.reduce((total, r) => total + r.count, 0),
			reason: reasons[0]?.error ?? "",
			// 改对配置之前的失败，之后成功过就算恢复了
			recovered: all.every((f) => f.recovered),
		};
	});
	const show = (recovered: boolean) =>
		list
			.filter((v) => v.recovered === recovered)
			.sort((a, b) => b.count - a.count)
			.map((v) => (
				<li key={v.name} className="min-w-0">
					<div className="flex items-baseline gap-3">
						<span className="min-w-0 flex-1 truncate font-cute text-lg/6.5">{v.name}</span>
						<span className="shrink-0 text-mut text-sm tabular-nums">{v.count} 次</span>
					</div>
					<div className="line-clamp-3">
						<Problem>{v.reason}</Problem>
					</div>
				</li>
			));
	const [broken, fixed] = [show(false), show(true)];
	const more = broken.splice(3);
	const rest = fixed.length > 0 && (
		<Advanced title={`${fixed.length} 个模型失败过，已经恢复`}>
			<ul className="flex flex-col gap-4">{fixed}</ul>
		</Advanced>
	);
	if (broken.length === 0) return rest;
	return (
		<>
			<Card
				tone="peach"
				title="有模型用不了"
				hint="最近一次还是失败，下面是最常见的原因"
				actions={
					<Link to="/skills/{-$tab}" params={{ tab: "models" }} className="rounded-md text-sm underline underline-offset-4">
						去看模型
					</Link>
				}
			>
				<ul className="flex flex-col gap-4">{broken}</ul>
				{more.length > 0 && (
					<Advanced title={`还有 ${more.length} 个`}>
						<ul className="flex flex-col gap-4">{more}</ul>
					</Advanced>
				)}
			</Card>
			{rest}
		</>
	);
}
