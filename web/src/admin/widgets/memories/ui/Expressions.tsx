import { useState } from "react";
import { within } from "#admin/entities/place/lib/room.ts";
import { change, useData } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Empty } from "#admin/shared/ui/display.tsx";
import { Field, Text } from "#admin/shared/ui/field.tsx";
import { Strip } from "#admin/shared/ui/list.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import type { Learned } from "../model/types.ts";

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
	const shown = learned.filter((v) => v.status === status);
	const save = (v: Learned) => change("PUT", `${base}/learned`, v);
	const mark = (v: Learned, next: Learned["status"]) => save({ ...v, status: next });
	return (
		<Card
			title="学到的说法"
			actions={
				<Seg
					label="状态"
					value={status}
					onChange={setStatus}
					items={statuses().map(([id, label]) => [id, `${label} ${learned.filter((v) => v.status === id).length}`])}
				/>
			}
		>
			{shown.length === 0 && (
				<Empty>{learned.length === 0 ? "还没有学到。它会从群里慢慢学大家的口头禅和梗。" : "这里没有内容。"}</Empty>
			)}
			<ul aria-label="学到的说法" className="flex flex-col gap-3">
				{shown.map((v) => (
					<Strip
						key={v.id}
						tone="lilac"
						title={v.subject}
						hint={`${v.room_name || v.room_id}，听过 ${v.seen} 次`}
						actions={
							<>
								{v.status !== "approved" && (
									<Button kind="plain" icon="check" label={`用：${v.subject}`} onClick={() => mark(v, "approved")} />
								)}
								{v.status !== "rejected" && (
									<Button kind="plain" icon="close" label={`不用：${v.subject}`} onClick={() => mark(v, "rejected")} />
								)}
								<Button kind="plain" icon="edit" label={`编辑：${v.subject}`} onClick={() => setEditing(v)} />
							</>
						}
					>
						<p className="wrap-anywhere">{v.content}</p>
					</Strip>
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
		</Card>
	);
}
