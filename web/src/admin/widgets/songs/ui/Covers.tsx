import { useEffect, useRef } from "react";
import { change, refresh } from "#admin/shared/api/query.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { Mini } from "#admin/shared/ui/button.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import type { Cover } from "../model/types.ts";
import { useCovers } from "../model/useCovers.ts";

const STAGES: Record<NonNullable<Cover["stage"]>, string> = {
	queue: "正在准备",
	download: "第一次使用，正在下载模型文件",
	separate: "正在分开人声和伴奏",
	convert: "正在换声",
	mix: "正在混音",
};

/** 还没有做好的翻唱，都做好时不显示 */
export function CoverQueue({ personas }: { personas: Map<string, string> }) {
	const { covers } = useCovers();
	const left = useRef(covers.length);
	useEffect(() => {
		// 少了一首就是做好了，歌单要重新读
		if (covers.length < left.current) void refresh("songs", "covers");
		left.current = covers.length;
	}, [covers.length]);
	if (covers.length === 0) return null;
	return (
		<ul aria-label="正在做的翻唱" className="flex flex-col gap-2">
			{covers.map((c) => (
				<li key={c.id} className="flex items-center gap-3 rounded-3xl bg-lemon py-2.5 pr-2.5 pl-4">
					<Icon name="mic" size={34} />
					<span className="min-w-0 flex-1">
						<span className="block truncate">{c.version ? `${c.title}（${c.version}）` : c.title}</span>
						<span className="wrap-anywhere block text-mut text-sm tabular-nums">
							{personas.get(c.persona) ?? "已经删除的机器人"}，{progress(c)}
						</span>
					</span>
					{c.state === "failed" && (
						<Mini icon="refresh" label={`重新做 ${c.title}`} onClick={() => change("POST", `covers/${c.id}/retry`)} />
					)}
					<Mini
						icon="close"
						label={c.state === "failed" ? `移除 ${c.title}` : `取消 ${c.title}`}
						confirm={c.state === "working" ? `“${c.title}”正在做，取消后要从头再来。取消？` : undefined}
						onClick={() => change("DELETE", `covers/${c.id}`)}
					/>
				</li>
			))}
		</ul>
	);
}

function progress({ state, error, stage, progress = 0 }: Cover) {
	if (state === "failed") return `没有做成：${served(error ?? "")}`;
	if (state === "waiting" || !stage) return "排队中";
	return progress > 0 && progress < 1 ? `${STAGES[stage]} ${Math.round(progress * 100)}%` : STAGES[stage];
}
