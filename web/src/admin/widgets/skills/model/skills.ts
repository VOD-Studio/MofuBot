import type { ConversationSkill, SkillDraft } from "#admin/entities/connection/model/types.ts";

export const MAX_SKILLS = 32;
const SKILL_KIB = 32;
const MAX_BYTES = SKILL_KIB * 1024;

export const draftOf = (skill?: ConversationSkill): SkillDraft =>
	skill
		? {
				access: skill.access,
				sites: skill.sites,
				people: skill.people,
				rooms: skill.rooms,
				enabled: skill.enabled,
				markdown: skill.markdown,
			}
		: { access: "admins", sites: [], people: [], rooms: [], enabled: false, markdown: "" };

export type SkillEdit =
	{ kind: "add"; draft: SkillDraft } | { kind: "edit"; name: string; draft: SkillDraft } | { kind: "remove"; name: string };

function checkSize(bytes: number) {
	if (bytes > MAX_BYTES) throw new Error(`技能正文不能超过 ${SKILL_KIB} KiB。`);
}

function checked(draft: SkillDraft) {
	if (!draft.markdown.trim()) throw new Error("请填写 SKILL.md 正文。");
	checkSize(new TextEncoder().encode(draft.markdown).length);
	return draft;
}

/** 只读 UTF-8 文本。名称和说明由服务端从文档提取。 */
export async function importSkill(file: Blob) {
	checkSize(file.size);
	try {
		return new TextDecoder("utf-8", { fatal: true }).decode(await file.arrayBuffer());
	} catch {
		throw new Error("无法读取文件，请选择 UTF-8 编码的 Markdown 文本。");
	}
}

/** 按当前名称更新，而不是沿用打开对话框时的列表顺序。 */
export function editSkills(skills: ConversationSkill[], edit: SkillEdit): SkillDraft[] {
	if (edit.kind === "add") {
		if (skills.length >= MAX_SKILLS) throw new Error(`最多保存 ${MAX_SKILLS} 个技能（包括内置技能）。`);
		return [...skills, checked(edit.draft)];
	}
	const index = skills.findIndex((skill) => skill.name === edit.name);
	const skill = skills[index];
	if (!skill) throw new Error("这个技能已不存在，请关闭窗口后重试。");
	if (edit.kind === "remove") {
		if (skill.builtin) throw new Error("不能删除内置技能。");
		return skills.toSpliced(index, 1);
	}
	const { draft } = edit;
	const next = skill.builtin ? { ...draft, name: skill.name, markdown: skill.markdown, builtin: true } : checked(draft);
	return skills.map((entry, at) => (at === index ? next : entry));
}
