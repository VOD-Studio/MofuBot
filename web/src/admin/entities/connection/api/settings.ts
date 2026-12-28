import { amend } from "#admin/shared/api/query.ts";
import type { Connections, ConversationSkill, SkillDraft } from "../model/types.ts";

type ConnectionSettings = Omit<Connections["settings"], "skills">;

/** 不提交 skills，由服务端保留当前值，不覆盖其他标签页刚保存的技能。 */
export const updateConnections = (edit: (now: ConnectionSettings) => Partial<ConnectionSettings>) =>
	amend<Connections>("connections", ({ settings }) => ({ ...settings, ...edit(settings), skills: undefined }), {
		cacheResponse: true,
	});

export const updateSkills = (edit: (now: ConversationSkill[]) => SkillDraft[]) =>
	amend<Connections>("connections", ({ settings }) => ({ skills: edit(settings.skills) }), {
		to: "connections/skills",
		cacheResponse: true,
	});
