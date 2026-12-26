export interface TraceStep {
	kind: "model" | "tool";
	name: string;
	status: string;
	input?: string;
	output?: string;
	ms: number;
	tokens: { input: number; output: number; cached?: number };
	cost?: number;
}
export interface Trace {
	id: string;
	created_at: string;
	owner: string;
	question: string;
	reply: string;
	error?: string;
	ms: number;
	tokens: number;
	cost: number;
	system?: string;
	prompt?: string;
	steps?: TraceStep[];
}
