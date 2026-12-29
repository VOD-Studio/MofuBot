import { said } from "#admin/entities/plugin/lib/text.ts";
import type { Capabilities, Described } from "#admin/entities/plugin/model/types.ts";
import type { Language } from "#admin/shared/i18n/i18n.ts";
import { screenPlace } from "./powers.ts";

export interface CapabilityItem {
	id: string;
	name: string;
	text?: string;
	place?: string;
	admin?: boolean;
	confirm?: boolean;
	command?: boolean;
}

export interface CapabilityGroup {
	id: string;
	name: string;
	tag: string;
	text: string;
	items?: (language: Language) => CapabilityItem[];
}

const HOOKS: Record<string, Pick<CapabilityGroup, "name" | "text">> = {
	before: { name: "对话前", text: "先看一眼对方的话，能处理的由它回答。" },
	context: { name: "补充背景", text: "聊到相关的事时，给它补充资料。" },
	after: { name: "回答后", text: "回答以后再做些后续处理。" },
	state: { name: "角色状态", text: "提供角色当前状态，影响参与意愿与语气。" },
	decide: { name: "行为建议", text: "决定是否开口之前，给出参与建议。" },
	voice: { name: "语音演绎", text: "合成语音前调整语气、重音与声音细节。" },
	message: { name: "聊天消息", text: "在机器人处理消息前，接收聊天平台的新消息。" },
	member: { name: "成员变化", text: "接收聊天平台的群成员变化，例如加入或离开。" },
	press: { name: "按钮点击", text: "接收用户点按这个插件发出的按钮。" },
};

/** 标签和说明用同一顺序；点开后才读取条目，列表卡片不用展开每个插件的命令等。 */
export function gives({ tools, commands, hooks, models, events, services }: Capabilities, { pages, ui }: Described) {
	const groups: CapabilityGroup[] = [];
	if (tools?.length)
		groups.push({
			id: "tools",
			name: "工具",
			tag: `工具 ${tools.length}`,
			text: "不用记，聊到的时候它自己会用。",
			items: (language) =>
				tools.map((t) => ({
					id: t.name,
					name: said(language, t.title || t.name, t.locales),
					admin: t.admin,
					confirm: !t.read_only && !t.own_data,
				})),
		});
	const example = commands?.[0];
	if (commands && example)
		groups.push({
			id: "commands",
			name: "命令",
			tag: `命令 ${commands.length}`,
			text: `在聊天里直接发，后面可以接着写内容，例如 /${example.name}。`,
			items: (language) =>
				commands.map((c) => ({
					id: c.name,
					name: `/${c.name}`,
					text: said(language, c.description, c.locales),
					admin: c.admin,
					command: true,
				})),
		});
	const screens = (ui?.length ?? 0) + (pages?.length ?? 0);
	if (screens)
		groups.push({
			id: "screens",
			name: "界面",
			tag: `界面 ${screens}`,
			text: "在后台或聊天窗口提供可以打开的应用和界面。",
			items: (language) => [
				...(ui ?? []).map((u) => ({ id: `ui/${u.id}`, name: said(language, u.title, u.locales), place: screenPlace(u)?.title })),
				...(pages ?? []).map((p) => ({
					id: `page/${p.id}`,
					name: said(language, p.title, p.locales),
					place: screenPlace(p)?.title,
				})),
			],
		});
	if (models?.length)
		groups.push({
			id: "models",
			name: "模型",
			tag: `模型 ${models.length}`,
			text: "在“能力”的“模型”里添加来源时可以选它。",
			items: () => models.map((m) => ({ id: m.id, name: m.label })),
		});
	if (events?.length)
		groups.push({
			id: "events",
			name: "事件",
			tag: `事件 ${events.length}`,
			text: "订阅这些事件，发生时由 MofuBot 通知插件。",
			items: () => events.map((name) => ({ id: name, name })),
		});
	if (services?.length)
		groups.push({
			id: "services",
			name: "服务",
			tag: `服务 ${services.length}`,
			text: "向其他插件提供可以调用的服务。",
			items: () => services.map((s) => ({ id: s.name, name: s.name, text: s.description })),
		});
	for (const hook of hooks ?? []) {
		const entry = Object.hasOwn(HOOKS, hook) ? HOOKS[hook] : undefined;
		const name = entry?.name ?? hook;
		groups.push({
			id: `hook/${hook}`,
			name,
			tag: name,
			text: entry?.text ?? "插件声明了这个钩子，暂时没有更多说明。",
		});
	}
	return groups;
}
