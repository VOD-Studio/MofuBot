import { amend } from "#admin/shared/api/query.ts";
import type { Connections, ConversationSkill, CustomCommand, SkillDraft } from "../model/types.ts";

type ConnectionSettings = Omit<Connections["settings"], "skills" | "commands">;

/** 不提交 skills 和 commands，由服务端保留当前值，不覆盖其他标签页刚保存的内容。 */
export const updateConnections = (edit: (now: ConnectionSettings) => Partial<ConnectionSettings>) =>
	amend<Connections>(
		"connections",
		({ settings }) => ({ ...settings, ...edit(settings), skills: undefined, commands: undefined }),
		{
			cacheResponse: true,
		},
	);

export const updateSkills = (edit: (now: ConversationSkill[]) => SkillDraft[]) =>
	amend<Connections>("connections", ({ settings }) => ({ skills: edit(settings.skills) }), {
		to: "connections/skills",
		cacheResponse: true,
	});

export const updateCommands = (edit: (now: CustomCommand[]) => CustomCommand[]) =>
	amend<Connections>("connections", ({ settings }) => ({ commands: edit(settings.commands ?? []) }), {
		to: "connections/commands",
		cacheResponse: true,
	});
