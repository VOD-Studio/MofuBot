import { Suspense, useState } from "react";
import type { Settings } from "#admin/entities/site/model/types.ts";
import { amend, refresh, useData } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Empty, Skeleton } from "#admin/shared/ui/display.tsx";
import { Check } from "#admin/shared/ui/field.tsx";
import { Item, List } from "#admin/shared/ui/list.tsx";
import { Card, Detail } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { moment, seconds } from "#common/format.ts";
import type { Trace } from "../model/types.ts";
import { Steps } from "./Steps.tsx";

export function TracesTab({ base }: { base: string }) {
	const settings = useData<Settings>(`${base}/settings`);
	const { traces } = useData<{ traces: Trace[] }>(`${base}/traces`);
	const [chosen, setChosen] = useState("");
	const trace = traces.find((t) => t.id === chosen) ?? traces[0];
	return (
		<Columns className="lg:grid-cols-[22rem_minmax(0,1fr)]">
			<Column
				label="最近的回答"
				className="gap-3.5"
				tools={
					<Card tone="lemon" className="gap-1!">
						<Check
							label="记录回答过程"
							value={settings.trace}
							onChange={(trace) => amend<Settings>(`${base}/settings`, (now) => ({ ...now, trace }), { cacheResponse: true })}
						/>
						<div className="flex items-end justify-between gap-3">
							<p className="text-mut text-sm">
								会存下用户的问题和工具返回的内容，查完记得关。只留 7 天，用户删除对话时一起删除。
							</p>
							<Button kind="plain" icon="refresh" label="刷新" onClick={() => refresh(`${base}/traces`)} />
						</div>
					</Card>
				}
			>
				<List label="最近的回答">
					{traces.map((t) => (
						<Item
							key={t.id}
							title={t.question}
							hint={`${t.owner}，${moment(t.created_at)}`}
							end={<span className="font-cute text-lg">{t.error ? "失败" : seconds(t.ms)}</span>}
							selected={t === trace}
							onClick={() => setChosen(t.id)}
						/>
					))}
				</List>
			</Column>
			{trace ? (
				<Detail
					title={trace.question}
					view={trace.id}
					pin={<h2 className="wrap-anywhere line-clamp-3 font-cute text-2xl/8.5">{trace.question}</h2>}
					open={trace.id === chosen}
					onClose={() => setChosen("")}
				>
					<Suspense key={trace.id} fallback={<Waiting />}>
						<Steps path={`${base}/traces/${trace.id}`} />
					</Suspense>
				</Detail>
			) : (
				<Empty>{settings.trace ? "还没有记录，等有人来聊。" : "打开“记录回答过程”之后，这里会显示它是怎么一步步回答的。"}</Empty>
			)}
		</Columns>
	);
}

const Waiting = () => (
	<div role="status" aria-label="正在读取" className="flex flex-col gap-6">
		{[0, 1, 2, 3].map((i) => (
			<Skeleton key={i} className="h-18 w-full rounded-3xl" />
		))}
	</div>
);
