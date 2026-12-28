import { useState } from "react";
import { AudienceFields } from "#admin/entities/audience/ui/AudienceFields.tsx";
import type { ConversationSkill, SkillDraft } from "#admin/entities/connection/model/types.ts";
import type { Site } from "#admin/entities/site/model/types.ts";
import { Button, FileButton } from "#admin/shared/ui/button.tsx";
import { Code } from "#admin/shared/ui/copy.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Advanced, Area, Check, Field } from "#admin/shared/ui/field.tsx";
import { draftOf, importSkill } from "../model/skills.ts";

const example = () => `---
name: summarize-thread
description: 把长对话整理成要点和待办。
---

# 整理对话

1. 摘出已经确认的事实和决定。
2. 列出待办和还没解决的问题。`;

export function SkillEditor({
	skill,
	sites,
	onClose,
	onSave,
	onDelete,
}: {
	skill?: ConversationSkill;
	sites: Site[];
	onClose: () => void;
	onSave: (draft: SkillDraft) => Promise<unknown>;
	onDelete?: () => Promise<unknown>;
}) {
	const [draft, setDraft] = useState(() => draftOf(skill));
	const patch = (next: Partial<SkillDraft>) => setDraft((current) => ({ ...current, ...next }));
	return (
		<Dialog
			title={skill ? "技能设置" : "添加技能"}
			onClose={onClose}
			onSave={() => onSave(draft)}
			actions={
				skill &&
				!skill.builtin &&
				onDelete && (
					<Button
						kind="danger"
						icon="trash"
						label="删除"
						confirm={`删除技能“${skill.name}”？`}
						onClick={async () => {
							await onDelete();
							onClose();
						}}
					/>
				)
			}
		>
			{skill && <p className="wrap-anywhere font-cute text-lg">{skill.name}</p>}
			{skill?.builtin ? (
				<Hint>内置技能的正文只读，可以启停和调整使用范围。</Hint>
			) : (
				<>
					<div>
						<FileButton
							icon="upload"
							accept=".md,.markdown,.txt,text/markdown,text/plain"
							onFiles={async ([file]) => file && patch({ markdown: await importSkill(file) })}
						>
							导入 SKILL.md
						</FileButton>
					</div>
					<Field
						label="SKILL.md 正文"
						help="name 最多 64 个字符，只能用小写英文字母、数字和短横线，短横线不能连续或放在首尾。"
						note="可在此粘贴或编写。开头用 YAML 写 name 和 description，单个文件最多 32 KiB。"
					>
						<div className="[&>textarea]:max-h-80">
							<Area required rows={8} value={draft.markdown} onChange={(markdown) => patch({ markdown })} />
						</div>
					</Field>
					<Advanced title="SKILL.md 示例">
						<Code>{example()}</Code>
					</Advanced>
				</>
			)}
			<Check label="启用" value={draft.enabled} onChange={(enabled) => patch({ enabled })} />
			<AudienceFields value={draft} sites={sites} onChange={patch} />
		</Dialog>
	);
}

export function SkillSource({ skill, onClose }: { skill: ConversationSkill; onClose: () => void }) {
	const download = () => {
		const link = document.createElement("a");
		link.href = URL.createObjectURL(new Blob([skill.markdown], { type: "text/markdown;charset=utf-8" }));
		link.download = `${skill.name}.md`;
		link.click();
		setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
	};
	return (
		<Dialog
			title="技能正文"
			onClose={onClose}
			actions={
				<Button icon="download" onClick={download}>
					下载
				</Button>
			}
		>
			<p className="wrap-anywhere font-cute text-lg">{skill.name}</p>
			<Code>{skill.markdown}</Code>
		</Dialog>
	);
}
