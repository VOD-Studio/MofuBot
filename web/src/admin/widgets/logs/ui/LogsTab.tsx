import { useState } from "react";
import { refresh, useData } from "#admin/shared/api/query.ts";
import { Mini } from "#admin/shared/ui/button.tsx";
import { Tag } from "#admin/shared/ui/display.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Scroll } from "#admin/shared/ui/scroll.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { type Level, parseLogs } from "../lib/logs.ts";

const LEVELS: Record<Level, { label: string; tone: "sky" | "lemon" | "pink" }> = {
	info: { label: "日常", tone: "sky" },
	warn: { label: "留意", tone: "lemon" },
	error: { label: "出错", tone: "pink" },
};

export function LogsTab() {
	const { lines } = useData<{ lines: string[] }>("logs");
	const [level, setLevel] = useState<Level | "all">("all");
	const shown = parseLogs(lines).filter((line) => level === "all" || line.level === level);
	return (
		<Card
			className="grow"
			title="运行日志"
			hint="最近 500 行，重启后清空。"
			actions={
				<>
					<Seg
						label="级别"
						value={level}
						onChange={setLevel}
						items={[
							["all", "全部"],
							["warn", "留意"],
							["error", "出错"],
						]}
					/>
					<Mini icon="refresh" label="刷新" onClick={() => refresh("logs")} className="hover:bg-sky" />
				</>
			}
		>
			<Scroll className="min-h-80 grow rounded-4xl bg-off max-lg:h-[70dvh] lg:basis-0" inner="p-5">
				<ol aria-label="运行日志" className="font-mono text-[13px]/6.5">
					{shown.length === 0 && <li className="text-mut">{level === "all" ? "还没有日志。" : "没有这一类日志。"}</li>}
					{shown.map((line, i) => (
						<li key={i} className="flex gap-3 max-sm:flex-wrap max-sm:gap-x-2">
							<time className="shrink-0 text-mut">{line.time}</time>
							<Tag tone={LEVELS[line.level].tone} className="font-sans">
								{LEVELS[line.level].label}
							</Tag>
							<span className="wrap-anywhere min-w-0 whitespace-pre-wrap max-sm:basis-full">{line.text}</span>
						</li>
					))}
				</ol>
			</Scroll>
		</Card>
	);
}
