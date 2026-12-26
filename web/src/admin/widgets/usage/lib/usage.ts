import { date, number, weekday, yuan } from "#common/format.ts";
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
export const busiest = (groups: Group[]) => groups.toSorted((a, b) => b.calls - a.calls || b.cost - a.cost);

/** 图里单独上色的几项，其余合并成灰色 */
const COLORS = ["#ff8fb0", "#7dbfff", "#ffd254", "#bfa8fb", "#86dfc0", "#ffb98a"];
export const REST = "var(--off-deep)";
/** 页面上最多列出的项数，多出来的合并成最后一项 */
export const SHOWN = COLORS.length;
/** 按次数的先后给颜色 */
export function painter(rows: UsageRow[], by: By) {
	const names = busiest(grouped(rows, by)).map((g) => g.name);
	const colors = names.length > SHOWN ? COLORS.slice(0, -1) : COLORS;
	return (name: string) => colors[names.indexOf(name)] ?? REST;
}
export type Paint = ReturnType<typeof painter>;

/** 一根柱子从下到上的各段，同色的合成一段 */
export const stack = (groups: Group[], colorOf: Paint) =>
	[...COLORS, REST]
		.map((color) => ({ color, calls: groups.reduce((all, g) => (colorOf(g.name) === color ? all + g.calls : all), 0) }))
		.filter((part) => part.calls > 0);

export const priced = ({ cost, calls }: Pick<Group, "cost" | "calls">) =>
	cost > 0 ? `${yuan(cost)}，${number(calls)} 次` : `${number(calls)} 次`;

/** 图里的一根柱子：一天或者一小时 */
export interface Slot {
	key: string;
	title: string;
	/** 跟在标题后面的小字 */
	note: string;
	/** 横轴上的写法 */
	tick: string;
	rows: UsageRow[];
}

/** 把用量分到柱子里。只看一天时按小时，到现在这一小时为止 */
export function slots(rows: UsageRow[], span: number, now = new Date()): Slot[] {
	if (span === 1) {
		const byHour = Map.groupBy(rows, (r) => r.hour);
		return Array.from({ length: now.getHours() + 1 }, (_, h) => ({
			key: String(h),
			title: `${h} 点到 ${h + 1} 点`,
			note: "",
			tick: `${h} 点`,
			rows: byHour.get(h) ?? [],
		}));
	}
	const byDay = Map.groupBy(rows, (r) => r.day);
	const days = lastDays(span);
	// 刚开始用的时候，前面空着的日子不画
	const first = days.findIndex((d) => byDay.has(d));
	return days.slice(Math.min(Math.max(first, 0), span - WEEK)).map((d) => {
		const today = d === days.at(-1);
		return {
			key: d,
			title: dayOf(d),
			note: today ? "今天" : weekday(`${d}T00:00`),
			tick: today ? "今天" : dayOf(d),
			rows: byDay.get(d) ?? [],
		};
	});
}

/** 横轴上写字的几根，隔得够开，不会叠在一起 */
export function ticks(count: number, span: number) {
	const last = count - 1;
	if (count <= WEEK) return Array.from({ length: count }, (_, i) => i);
	if (span === 1) return [0, 6, 12, 18].filter((h) => last - h > 2).concat(last);
	return [0, Math.floor(last / 2), last];
}

/** 说明放在柱子的哪一边。原来那边放得下就不换，两边都放不下时也不动 */
export function sideOf(
	now: 1 | -1,
	{ center, half, width, room }: { center: number; half: number; width: number; room: number },
): 1 | -1 {
	const right = center + half + width <= room;
	const left = center - half - width >= 0;
	if (now === 1) return !right && left ? -1 : 1;
	return !left && right ? 1 : -1;
}
