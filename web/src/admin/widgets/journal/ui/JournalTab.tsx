import { useState } from "react";
import type { JournalSettings, Settings } from "#admin/entities/site/model/types.ts";
import { change, useData } from "#admin/shared/api/query.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Empty, Problem, Tag } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Icon, type IconName, Tape } from "#admin/shared/ui/icon.tsx";
import { Item, List } from "#admin/shared/ui/list.tsx";
import { Detail } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { moment, when } from "#common/format.ts";
import type { JournalEntry } from "../model/types.ts";
import { JournalForm } from "./JournalForm.tsx";

export interface Journal {
	functions: { name: string; title: string }[];
	entries: JournalEntry[];
}

const STATUS = {
	running: { label: "正在写", tone: "sky" },
	done: { label: "已发布", tone: "mint" },
	skipped: { label: "没写", tone: "off" },
	failed: { label: "失败", tone: "pink" },
	unknown: { label: "结果未知", tone: "lemon" },
} as const;
const KIND: Record<JournalEntry["kind"], { label: string; icon: IconName }> = {
	diary: { label: "日记", icon: "diary" },
	moment: { label: "动态", icon: "chat" },
};

export function JournalTab({ base }: { base: string }) {
	const settings = useData<Settings>(`${base}/settings`);
	const data = useData<Journal>(`${base}/journal`, ({ entries }) => entries.some((e) => e.status === "running") && 3000);
	const [chosen, setChosen] = useState("");
	if (data.functions.length === 0)
		return <Empty title="还不能写日记">网站没有登记以 MofuBot 账号发布内容的功能。登记方法见接入协议里的 own。</Empty>;
	const write = async (kind: JournalEntry["kind"]) => {
		await change("POST", `${base}/journal/${kind}`);
		toast("开始写了，写好后出现在这里");
	};
	const entry = data.entries.find((e) => e.slot === chosen) ?? data.entries[0];
	return (
		<Columns
			at="xl"
			className="lg:max-xl:grid-cols-2 xl:grid-cols-[18rem_minmax(0,1fr)_24rem] 2xl:grid-cols-[20rem_minmax(0,1fr)_minmax(0,1fr)]"
		>
			<JournalForm base={base} settings={settings} functions={data.functions} />
			<Column
				label="写过的"
				className="gap-3"
				tools={
					<div className="grid grid-cols-2 gap-2.5">
						<Button kind="primary" onClick={() => write("diary")}>
							写一篇日记
						</Button>
						<Button kind="primary" onClick={() => write("moment")}>
							发一条动态
						</Button>
					</div>
				}
			>
				{data.entries.length === 0 && <Empty>还没有写过。</Empty>}
				<List label="写过的">
					{data.entries.map((e) => (
						<Item
							key={e.slot}
							media={<Icon name={KIND[e.kind].icon} size={40} />}
							title={`${KIND[e.kind].label}，${when(e.updated_at)}`}
							hint={e.content || served(e.message)}
							end={<Tag tone={STATUS[e.status].tone}>{STATUS[e.status].label}</Tag>}
							selected={e === entry}
							onClick={() => setChosen(e.slot)}
						/>
					))}
				</List>
			</Column>
			{entry && (
				<Detail
					title={KIND[entry.kind].label}
					view={entry.slot}
					open={entry.slot === chosen}
					onClose={() => setChosen("")}
					className="lg:max-xl:col-span-2"
				>
					<article className="lined relative flex min-h-120 flex-col rounded-[34px] px-7 pt-6 pb-5">
						<Tape width={116} left="calc(50% - 58px)" />
						<h2 className="font-cute text-[22px]/9">{KIND[entry.kind].label}</h2>
						<p className="wrap-anywhere grow whitespace-pre-wrap leading-9">{entry.content}</p>
						{entry.message &&
							(entry.status === "failed" ? (
								<Problem>{entry.message}</Problem>
							) : (
								<p className="wrap-anywhere text-mut text-sm">{served(entry.message)}</p>
							))}
						<p className="flex justify-between gap-3 pt-3 text-mut text-sm">
							<time>{moment(entry.updated_at)}</time>
							{STATUS[entry.status].label}
						</p>
					</article>
				</Detail>
			)}
		</Columns>
	);
}

/** 一天的时间轴：大点是写日记的时间，浅色一段是动态可能发出的时候 */
export const Timeline = ({ value }: { value: JournalSettings }) => {
	const [hour = 0, minute = 0] = value.diary_time.split(":").map(Number);
	return (
		<div aria-hidden="true" className="rounded-[26px] bg-sky px-6 pt-7 pb-3">
			<div className="relative h-2 rounded-full bg-paper">
				{value.moments > 0 && <span className="absolute inset-y-0 right-[12.5%] left-[41.67%] rounded-full bg-[#ff9dbb]" />}
				{value.diary && (
					<span
						className="absolute top-1/2 size-6 -translate-1/2 rounded-full border-4 border-paper bg-[#7cbcff] transition-[left] duration-500 ease-spring"
						style={{ left: `${((hour * 60 + minute) / 1440) * 100}%` }}
					/>
				)}
			</div>
			<div className="mt-4 flex justify-between text-[13px] text-mut">
				<span>0 点</span>
				<span>12 点</span>
				<span>24 点</span>
			</div>
		</div>
	);
};
