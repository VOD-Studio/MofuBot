import { useState } from "react";
import { updateSkills } from "#admin/entities/connection/api/settings.ts";
import type { Connections, ConversationSkill } from "#admin/entities/connection/model/types.ts";
import type { Site } from "#admin/entities/site/model/types.ts";
import { useData } from "#admin/shared/api/query.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { Empty, Hint, Tag } from "#admin/shared/ui/display.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Strip } from "#admin/shared/ui/list.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { editSkills, MAX_SKILLS, type SkillEdit } from "../model/skills.ts";
import { SkillEditor, SkillSource } from "./SkillDialogs.tsx";

type Dialog = { kind: "add" } | { kind: "edit" | "view"; skill: ConversationSkill };

export function SkillsTab() {
	const { settings } = useData<Connections>("connections");
	const { sites } = useData<{ sites: Site[] }>("sites");
	const [dialog, setDialog] = useState<Dialog | null>(null);
	const close = () => setDialog(null);
	const { skills } = settings;
	const full = skills.length >= MAX_SKILLS;
	const save = (edit: SkillEdit) => updateSkills((skills) => editSkills(skills, edit));

	return (
		<>
			<Card
				title="对话技能"
				hint="莫芙按技能里的文字步骤处理对话，不安装或运行脚本，也不会因此获得新权限。请勿放入密钥、密码或其他秘密。"
				actions={
					<Button kind="primary" icon="add" disabled={full} onClick={() => setDialog({ kind: "add" })}>
						添加技能
					</Button>
				}
			>
				{full && <Hint>{`最多保存 ${MAX_SKILLS} 个技能（包括内置技能）。`}</Hint>}
				{skills.length > 0 && (
					<ul aria-label="技能" className="flex flex-col gap-3">
						{skills.map((skill) => (
							<Strip
								key={skill.name}
								tone={skill.enabled ? "mint" : "off"}
								media={<Icon name="doc" size={44} />}
								title={skill.name}
								hint={skill.description}
								actions={
									<>
										{skill.builtin && <Tag tone="paper">内置</Tag>}
										<Tag tone="paper">{skill.enabled ? "已启用" : "已停用"}</Tag>
										<Mini icon="doc" label={`查看 ${skill.name} 的正文`} onClick={() => setDialog({ kind: "view", skill })} />
										<Mini icon="edit" label={`设置 ${skill.name}`} onClick={() => setDialog({ kind: "edit", skill })} />
									</>
								}
							/>
						))}
					</ul>
				)}
				{skills.every((skill) => skill.builtin) && (
					<Empty title="还没有自定义技能">添加一个 SKILL.md 文件，或者从示例开始写。</Empty>
				)}
			</Card>
			{dialog?.kind === "add" && <SkillEditor sites={sites} onClose={close} onSave={(draft) => save({ kind: "add", draft })} />}
			{dialog?.kind === "edit" && (
				<SkillEditor
					skill={dialog.skill}
					sites={sites}
					onClose={close}
					onSave={(draft) => save({ kind: "edit", name: dialog.skill.name, draft })}
					onDelete={() => save({ kind: "remove", name: dialog.skill.name })}
				/>
			)}
			{dialog?.kind === "view" && <SkillSource skill={dialog.skill} onClose={close} />}
		</>
	);
}
