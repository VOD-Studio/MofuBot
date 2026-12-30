import type { Audience } from "#admin/entities/audience/model/audience.ts";

export interface WebAccess extends Audience {
	read: boolean;
	/** 也看网页里的图 */
	images: boolean;
	search: string;
	base_url: string;
	api_key: string;
	/** 远程浏览器的调试地址 */
	browser: string;
}
export interface McpServer extends Audience {
	id: string;
	name: string;
	enabled: boolean;
	url: string;
	headers: Record<string, string>;
	command: string[];
	env: Record<string, string>;
}
/** 能独立完成任务的外部智能体 */
export interface ExternalAgent extends Audience {
	id: string;
	name: string;
	enabled: boolean;
	/** 它擅长什么，模型据此决定交给谁 */
	skill: string;
	url: string;
	headers: Record<string, string>;
	command: string[];
	env: Record<string, string>;
	dir: string;
}
export interface SkillDraft extends Audience {
	enabled: boolean;
	markdown: string;
}
/** 名称和说明来自服务端从 SKILL.md 解析的结果。 */
export interface ConversationSkill extends SkillDraft {
	name: string;
	description: string;
	builtin?: boolean;
}
export interface CommandButton {
	text: string;
	url: string;
}
export interface CustomCommand extends Audience {
	enabled: boolean;
	name: string;
	description: string;
	reply: string;
	buttons: CommandButton[];
	no_preview: boolean;
}
export interface Connections {
	settings: {
		web: WebAccess;
		servers: McpServer[];
		agents: ExternalAgent[];
		skills: ConversationSkill[];
		commands: CustomCommand[];
	};
	status: { id: string; connected: boolean; error: string; tools: string[] }[];
	search_kinds: { id: string; label: string; help: string; default_base_url: string; needs_key: boolean }[];
}
