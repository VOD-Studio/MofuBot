import { useEffect, useMemo, useState, useTransition } from "react";
import type { LogEntry } from "#admin/entities/service/model/types.ts";
import { type Site, siteName } from "#admin/entities/site/model/types.ts";
import { download } from "#admin/shared/api/client.ts";
import { useData } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Hint, Tag } from "#admin/shared/ui/display.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { describe, type Level, logsOf, sourceOf, stamp } from "../lib/logs.ts";

const LEVELS: Record<LogEntry["level"], { label: string; tone: "mint" | "lemon" | "pink" }> = {
	info: { label: "正常", tone: "mint" },
	warn: { label: "注意", tone: "lemon" },
	error: { label: "出错", tone: "pink" },
};
/** 手机上每条日志是一块，时间、情况和来自排在一行 */
const CELL = "px-4 py-2.75 align-middle max-md:p-0";

export function LogsTab() {
	const [level, setLevel] = useState<Level>("all");
	const [typed, setTyped] = useState("");
	const [path, setPath] = useState(() => logsOf(level, typed));
	const [reading, start] = useTransition();
	// 停下来再找，读到之前留着原来的结果
	useEffect(() => {
		const timer = setTimeout(() => start(() => setPath(logsOf(level, typed.trim()))), typed ? 250 : 0);
		return () => clearTimeout(timer);
	}, [level, typed]);
	const { entries } = useData<{ entries: LogEntry[] }>(path, () => 10_000);
	const { sites } = useData<{ sites: Site[] }>("sites");
	const names = useMemo(() => new Map(sites.map((s) => [s.id, siteName(s)])), [sites]);
	return (
		<>
			<div className="flex flex-wrap items-center gap-x-4 gap-y-3">
				<Seg
					label="看哪些"
					className="w-82 max-sm:w-full"
					value={level}
					onChange={setLevel}
					items={[
						["all", "全部"],
						["warn", "要注意的"],
						["error", "出错的"],
					]}
				/>
				<label className="field flex h-13 min-w-0 flex-[1_1_16rem] items-center gap-2 px-4">
					<Icon name="search" size={26} />
					<span className="sr-only">找日志</span>
					<input
						type="search"
						autoComplete="off"
						placeholder="找一句话、一个渠道或插件"
						className="h-11 min-w-0 flex-1 bg-transparent text-base outline-none md:text-[15px]"
						value={typed}
						onChange={(e) => setTyped(e.currentTarget.value)}
					/>
				</label>
				<Button onClick={() => download("logs/file")}>下载</Button>
			</div>
			{entries.length === 0 ? (
				<p className="rounded-3xl bg-off px-5 py-8 text-center text-mut">
					{path === logsOf("all", "") ? "还没有日志。" : "没有找到这样的日志。"}
				</p>
			) : (
				<div className="overflow-clip rounded-3xl bg-off" aria-busy={reading}>
					<table className="w-full table-fixed text-left max-md:block">
						<thead className="text-[13px] text-mut max-md:sr-only">
							<tr>
								<th className={`${CELL} w-[13%] font-normal`}>时间</th>
								<th className={`${CELL} w-[10%] font-normal`}>情况</th>
								<th className={`${CELL} w-[10%] font-normal`}>来自</th>
								<th className={`${CELL} w-[17%] font-normal`}>哪里</th>
								<th className={`${CELL} font-normal`}>经过</th>
							</tr>
						</thead>
						<tbody className="max-md:block">
							{entries.map((e, i) => {
								const { where, what } = describe(e, names);
								return (
									<tr
										key={`${e.at}-${i}`}
										className="border-card border-t-2 max-md:flex max-md:flex-wrap max-md:items-center max-md:gap-x-2.5 max-md:gap-y-1 max-md:px-4 max-md:py-3 max-md:first:border-t-0"
									>
										<th scope="row" className={`${CELL} font-normal text-mut text-sm tabular-nums`}>
											{stamp(e.at)}
										</th>
										<td className={CELL}>
											<Tag tone={LEVELS[e.level].tone}>{LEVELS[e.level].label}</Tag>
										</td>
										<td className={CELL}>{sourceOf(e)}</td>
										<td className={`${CELL} wrap-anywhere`}>{where}</td>
										<td className={`${CELL} wrap-anywhere whitespace-pre-wrap max-md:basis-full`}>{what}</td>
									</tr>
								);
							})}
						</tbody>
					</table>
				</div>
			)}
			<Hint>日志保留 7 天，不记录聊天内容，这里显示最近的 500 条。要看一次回答的完整经过，去“对话”里的回答过程。</Hint>
		</>
	);
}
