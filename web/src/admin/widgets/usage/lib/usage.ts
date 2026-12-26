import { date, number, yuan } from "#common/format.ts";
import type { UsageRow } from "../model/types.ts";

const TASKS: Record<string, string> = {
	chat: "对话",
	light: "判断与整理",
	vision: "看图",
	embedding: "内容检索",
	image: "画图",
	speech: "说话",
	song: "唱歌",
	cover: "翻唱",
	hearing: "听语音",
	search: "联网",
	test: "测试",
};
export const trial = () => "添加模型时的试用";
export const WEEK = 7;

export type Field = "calls" | "input" | "output" | "cached" | "cost" | "errors" | "stopped";
export const sum = (rows: UsageRow[], key: Field) => rows.reduce((total, row) => total + row[key], 0);

/** 到今天为止的日期，写法和服务端的 day 一致 */
export const lastDays = (count: number) =>
	Array.from({ length: count }, (_, i) => {
		const at = new Date();
		at.setDate(at.getDate() - (count - 1 - i));
		return [at.getFullYear(), at.getMonth() + 1, at.getDate()].map((v) => String(v).padStart(2, "0")).join("-");
	});
/** 日期按当地时间理解，直接交给 Date 会当成 UTC */
export const dayOf = (day: string) => date(`${day}T00:00`);

const BY = {
	model: (r: UsageRow) => r.model,
	task: (r: UsageRow) => TASKS[r.task] ?? r.task,
};
export type By = keyof typeof BY;
export type Group = { name: string; rows: UsageRow[]; cost: number; calls: number };
/** 费用高的在前，没有费用的按次数 */
export const grouped = (rows: UsageRow[], by: By): Group[] =>
	[...Map.groupBy(rows, BY[by])]
		.map(([name, list]) => ({ name, rows: list, cost: sum(list, "cost"), calls: sum(list, "calls") }))
		.sort((a, b) => b.cost - a.cost || b.calls - a.calls);

/** 图里单独上色的几项，其余合并成灰色 */
export const COLORS = ["#ec6690", "#4a96ea", "#c79312", "#8f74e8", "#2ba27c"];
export const REST = "var(--off-deep)";
export const priced = ({ cost, calls }: Group) => (cost > 0 ? `${yuan(cost)}，${number(calls)} 次` : `${number(calls)} 次`);
