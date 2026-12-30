import { useState } from "react";
import { api } from "#admin/shared/api/client.ts";
import { change, refresh, useData } from "#admin/shared/api/query.ts";
import { useAction } from "#admin/shared/ui/action.ts";
import { Button, FileButton } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Area, Field, Text } from "#admin/shared/ui/field.tsx";
import { Strip } from "#admin/shared/ui/list.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Scroll } from "#admin/shared/ui/scroll.tsx";
import { date } from "#common/format.ts";
import type { AddedDocument } from "../model/types.ts";

/** 编码不对时报错，不把乱码存进去 */
async function readText(file: File) {
	const data = await file.arrayBuffer();
	try {
		return new TextDecoder("utf-8", { fatal: true }).decode(data);
	} catch {
		throw new Error(`${file.name} 不是 UTF-8 编码的文本`);
	}
}

export function Added({ base }: { base: string }) {
	const { documents } = useData<{ documents: AddedDocument[] }>(`${base}/documents`);
	const [editing, setEditing] = useState<Partial<AddedDocument> | null>(null);
	const [draft, setDraft] = useState({ title: "", body: "", url: "" });
	const [state, run] = useAction();
	const importFiles = async (files: File[]) => {
		try {
			for (const file of files) {
				const title = file.name.replace(/\.[^.]+$/, "");
				await api("PUT", `${base}/documents`, { title, body: await readText(file), url: "" });
			}
			toast(`已导入 ${files.length} 份资料`);
		} finally {
			await refresh(`${base}/documents`, "sites");
		}
	};
	return (
		<Card dotted tape title="补充资料" hint="网站上没有、但它该知道的。谁都可能问到，别放不能公开的。">
			{documents.length > 0 && (
				<Scroll className="max-h-96">
					<ul aria-label="补充资料" className="flex flex-col gap-2.5">
						{documents.map((d) => (
							<Strip
								key={d.id}
								tone="paper"
								title={d.title}
								hint={date(d.updated_at)}
								actions={
									<>
										<Button
											kind="plain"
											icon="edit"
											label={`编辑 ${d.title}`}
											onClick={async () => setEditing(await api<AddedDocument>("GET", `${base}/documents/${d.id}`))}
										/>
										<Button
											kind="plain"
											icon="trash"
											label={`删除 ${d.title}`}
											confirm={`删除“${d.title}”？`}
											onClick={() => change("DELETE", `${base}/documents/${d.id}`)}
										/>
									</>
								}
							/>
						))}
					</ul>
				</Scroll>
			)}
			<form
				className="flex flex-col gap-2.5"
				onSubmit={(e) => {
					e.preventDefault();
					void run(async () => {
						await change("PUT", `${base}/documents`, draft);
						setDraft({ title: "", body: "", url: "" });
					});
				}}
			>
				<Text
					required
					aria-label="标题"
					placeholder="标题，比如：退货怎么算"
					value={draft.title}
					onChange={(title) => setDraft({ ...draft, title })}
				/>
				<Area
					required
					aria-label="正文"
					placeholder="写在这里，或者直接导入文件"
					value={draft.body}
					onChange={(body) => setDraft({ ...draft, body })}
				/>
				<Text
					type="url"
					aria-label="出处"
					placeholder="出处链接，可以不填"
					value={draft.url}
					onChange={(url) => setDraft({ ...draft, url })}
				/>
				<div className="grid grid-cols-2 gap-2.5">
					<FileButton accept=".txt,.md,.markdown,text/plain,text/markdown" multiple onFiles={importFiles}>
						导入文件
					</FileButton>
					<Button type="submit" kind="primary" state={state}>
						添加
					</Button>
				</div>
			</form>
			{editing && (
				<Dialog title="编辑资料" onClose={() => setEditing(null)} onSave={() => change("PUT", `${base}/documents`, editing)}>
					<Field label="标题">
						<Text required value={editing.title ?? ""} onChange={(title) => setEditing({ ...editing, title })} />
					</Field>
					<Field label="正文" help="纯文本或 Markdown。">
						<Area required rows={10} value={editing.body ?? ""} onChange={(body) => setEditing({ ...editing, body })} />
					</Field>
					<Field label="出处" help="可以不填。填写后，回答会附上这个链接。">
						<Text
							type="url"
							placeholder="https://"
							value={editing.url ?? ""}
							onChange={(url) => setEditing({ ...editing, url })}
						/>
					</Field>
				</Dialog>
			)}
		</Card>
	);
}
