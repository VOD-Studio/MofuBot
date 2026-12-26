import { useState } from "react";
import { within } from "#admin/entities/place/lib/room.ts";
import { change, useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Empty } from "#admin/shared/ui/display.tsx";
import { Field, Text } from "#admin/shared/ui/field.tsx";
import { LEAVING, useLeaving } from "#admin/shared/ui/leaving.ts";
import { Column } from "#admin/shared/ui/scroll.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import type { Learned } from "../model/types.ts";
import { Head } from "./Head.tsx";

const statuses = (): [Learned["status"], string][] => [
	["pending", "待看"],
	["approved", "在用"],
	["rejected", "不用"],
];

export function Expressions({ base, places }: { base: string; places: string[] }) {
	const { learned: all } = useData<{ learned: Learned[] }>(`${base}/learned`);
	const learned = all.filter(within(base, places));
	const [status, setStatus] = useState<Learned["status"]>("pending");
	const [editing, setEditing] = useState<Learned | null>(null);
	const [gone, leave] = useLeaving();
	const shown = learned.filter((v) => v.status === status);
	const save = (v: Learned) => change("PUT", `${base}/learned`, v);
	const mark = (v: Learned, next: Learned["status"]) => leave(v.id, () => save({ ...v, status: next }));
	return (
		<Column
			label="学到的说法"
			view={status}
			className="gap-3"
			pin={
				<Head title="学到的说法">
					<Seg
						label="状态"
						className="auto-cols-auto [&>button]:px-2.5 [&>button]:text-[15px]"
						value={status}
						onChange={setStatus}
						items={statuses().map(([id, label]) => [id, `${label} ${learned.filter((v) => v.status === id).length}`])}
					/>
				</Head>
			}
		>
			{shown.length === 0 && (
				<Empty>{learned.length === 0 ? "还没有学到。它会从群里慢慢学大家的口头禅和梗。" : "这里没有内容。"}</Empty>
			)}
			<ul aria-label="学到的说法" className="flex flex-col gap-2.5">
				{shown.map((v) => (
					<li
						key={v.id}
						data-gone={gone.includes(v.id)}
						className={cn("flex items-center gap-1 rounded-3xl bg-lilac py-2.5 pr-2 pl-4.5", LEAVING)}
					>
						<div className="min-w-0 flex-1">
							<div className="wrap-anywhere font-cute text-lg/6.5">{v.subject}</div>
							<p className="wrap-anywhere">{v.content}</p>
							<div className="wrap-anywhere text-mut text-sm">{`${v.room_name || v.room_id}，听过 ${v.seen} 次`}</div>
						</div>
						<div className="flex shrink-0">
							{v.status !== "approved" && (
								<Button kind="plain" icon="check" label={`用：${v.subject}`} onClick={() => mark(v, "approved")} />
							)}
							{v.status !== "rejected" && (
								<Button kind="plain" icon="close" label={`不用：${v.subject}`} onClick={() => mark(v, "rejected")} />
							)}
							<Button kind="plain" icon="edit" label={`编辑：${v.subject}`} onClick={() => setEditing(v)} />
						</div>
					</li>
				))}
			</ul>
			{editing && (
				<Dialog
					title="改一下说法"
					onClose={() => setEditing(null)}
					onSave={() => save(editing)}
					actions={
						<Button
							kind="danger"
							icon="trash"
							label="删除"
							onClick={async () => {
								await change("DELETE", `${base}/learned/${editing.id}`);
								setEditing(null);
							}}
						/>
					}
				>
					<Field label={editing.kind === "term" ? "词语" : "什么时候说"}>
						<Text value={editing.subject} onChange={(subject) => setEditing({ ...editing, subject })} />
					</Field>
					<Field label={editing.kind === "term" ? "意思" : "怎么说"}>
						<Text value={editing.content} onChange={(content) => setEditing({ ...editing, content })} />
					</Field>
				</Dialog>
			)}
		</Column>
	);
}
