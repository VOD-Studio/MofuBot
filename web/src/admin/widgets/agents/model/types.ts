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
