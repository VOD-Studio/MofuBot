import type { Audience } from "#admin/entities/audience/model/audience.ts";

/** MofuBot 能读写的一个文件夹 */
export interface FileFolder {
	name: string;
	path: string;
	write: boolean;
}
export interface FileSettings extends Audience {
	enabled: boolean;
	folders: FileFolder[];
}
export interface FileEntry {
	name: string;
	dir: boolean;
	size: number;
	modified: string;
}
/** 外部智能体的一次任务 */
export interface AgentRun {
	id: string;
	agent: string;
	owner: string;
	task: string;
	status: "running" | "done" | "failed" | "stopped";
	steps: { title: string; kind: string; status: string }[];
	result: string;
	started_at: string;
	ended_at: string | null;
}
