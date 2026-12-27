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
export interface Connections {
	settings: { web: WebAccess; servers: McpServer[]; agents: ExternalAgent[] };
	status: { id: string; connected: boolean; error: string; tools: string[] }[];
	search_kinds: { id: string; label: string; help: string; default_base_url: string; needs_key: boolean }[];
}
