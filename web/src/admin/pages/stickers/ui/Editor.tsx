import { useState } from "react";
import type { Sticker } from "#admin/entities/sticker/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { change } from "#admin/shared/api/query.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { Hint, Problem } from "#admin/shared/ui/display.tsx";
import { Area, Field, Text } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";

export function Editor({ value, canAnalyze, onDone }: { value: Sticker; canAnalyze: boolean; onDone: () => void }) {
	const [emotions, setEmotions] = useState(value.emotions.join("，"));
	const [description, setDescription] = useState(value.description);
	const list = emotions
		.split(/[，,、]/)
		.map((v) => v.trim())
		.filter(Boolean);
	const changed = description !== value.description || list.join() !== value.emotions.join();
	const save = async (status: Sticker["status"]) => {
		if (status === "approved" && list.length === 0) throw new Error("先写上什么时候发，它才知道怎么挑");
		await change("PUT", `stickers/${value.id}`, { ...value, description, emotions: list, status });
		if (status !== value.status) onDone();
	};
	return (
		<Card dotted tape>
			<img
				src={`../v1/stickers/${value.id}`}
				alt={value.description || "表情"}
				className="mx-auto h-56 max-w-full rounded-3xl object-contain py-2"
			/>
			{value.note && <Problem>{value.note}</Problem>}
			<Field label="什么时候发" help="用逗号分开，挑表情时按它找。">
				<Text value={emotions} onChange={setEmotions} />
			</Field>
			<Field label="画的是什么">
				<Area rows={2} value={description} onChange={setDescription} />
			</Field>
			{canAnalyze ? (
				<Button
					onClick={async () => {
						const next = await api<Sticker>("POST", `stickers/${value.id}/analyze`);
						setEmotions(next.emotions.join("，"));
						setDescription(next.description);
					}}
				>
					重新识别
				</Button>
			) : (
				<Hint>没有能看图的模型，要自己写。</Hint>
			)}
			<div className="flex gap-2.5 [&>button:not(:first-child)]:flex-1">
				<Mini
					icon="trash"
					label="删除"
					confirm="删除这张表情？"
					className="bg-paper"
					onClick={async () => {
						await change("DELETE", `stickers/${value.id}`);
						onDone();
					}}
				/>
				{value.status !== "rejected" && <Button onClick={() => save("rejected")}>不用</Button>}
				{value.status === "approved" ? (
					<Button kind="primary" disabled={!changed} onClick={() => save("approved")}>
						保存
					</Button>
				) : (
					<Button kind="primary" onClick={() => save("approved")}>
						通过
					</Button>
				)}
			</div>
		</Card>
	);
}
