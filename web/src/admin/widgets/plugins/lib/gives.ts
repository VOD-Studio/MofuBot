import { said } from "#admin/entities/plugin/lib/text.ts";
import type { Capabilities, Described } from "#admin/entities/plugin/model/types.ts";
import type { Language } from "#admin/shared/i18n/i18n.ts";

const HOOKS: Record<string, string> = {
	before: "对话前",
	context: "补充背景",
	after: "回答后",
	state: "角色状态",
	decide: "行为建议",
	voice: "语音演绎",
};

/** 插件带来的几类东西，写成短标签。short 只写种类不写数量 */
export function gives({ tools, commands, hooks, models }: Capabilities, pages: Described["pages"], short = false) {
	const count = (list: unknown[] | null | undefined, name: string, counted: (n: number) => string) =>
		list?.length ? [short ? name : counted(list.length)] : [];
	return [
		...count(tools, "工具", (n) => `工具 ${n}`),
		...count(commands, "命令", (n) => `命令 ${n}`),
		...count(pages, "页面", (n) => `页面 ${n}`),
		...count(models, "模型", (n) => `模型 ${n}`),
		...(hooks ?? []).map((hook) => HOOKS[hook] ?? hook),
	];
}

/** 装上以后多了什么，每类一行 */
export function details({ tools, commands, models }: Capabilities, pages: Described["pages"], language: Language) {
	const all: [string, string[]][] = [
		["工具", (tools ?? []).map((t) => said(language, t.title || t.name, t.locales))],
		["命令", (commands ?? []).map((c) => `/${c.name}`)],
		["页面", (pages ?? []).map((p) => said(language, p.title, p.locales))],
		["模型", (models ?? []).map((m) => m.label)],
	];
	return all.filter(([, list]) => list.length > 0).map(([name, list]) => `${name}：${list.join("，")}`);
}
