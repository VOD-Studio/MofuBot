import type { CommandButton, CustomCommand } from "#admin/entities/connection/model/types.ts";

export const MAX_COMMANDS = 50;
export const MAX_BUTTONS = 10;

const COMMAND_NAME = /^[a-z][a-z0-9_]{0,31}$/;
const RESERVED = new Set([
	"help",
	"start",
	"skills",
	"quiet",
	"wake",
	"forget",
	"remember",
	"bind",
	"teach",
	"changelog",
	"apps",
]);

export const draftOf = (command?: CustomCommand): CustomCommand =>
	command
		? {
				access: command.access,
				sites: [...command.sites],
				people: [...(command.people ?? [])],
				rooms: command.rooms ? [...command.rooms] : null,
				enabled: command.enabled,
				name: command.name,
				description: command.description,
				reply: command.reply,
				buttons: (command.buttons ?? []).map((b) => ({ ...b })),
				no_preview: command.no_preview,
			}
		: {
				access: "all",
				sites: [],
				people: [],
				rooms: ["*"],
				enabled: true,
				name: "",
				description: "",
				reply: "",
				buttons: [],
				no_preview: true,
			};

export type CommandEdit =
	{ kind: "add"; draft: CustomCommand } | { kind: "edit"; name: string; draft: CustomCommand } | { kind: "remove"; name: string };

function cleanButtons(list: CommandButton[]): CommandButton[] {
	const out: CommandButton[] = [];
	for (const item of list) {
		const text = item.text.trim().replace(/\s+/g, " ");
		const url = item.url.trim();
		if (!text && !url) continue;
		if (!text || [...text].length > 40) throw new Error("按钮文字需要填写 1-40 字。");
		let parsed: URL;
		try {
			parsed = new URL(url);
		} catch {
			throw new Error("按钮链接需要填写有效的 HTTP(S) 地址。");
		}
		if ((parsed.protocol !== "https:" && parsed.protocol !== "http:") || !parsed.host) {
			throw new Error("按钮链接需要填写有效的 HTTP(S) 地址。");
		}
		out.push({ text, url });
	}
	if (out.length > MAX_BUTTONS) throw new Error(`单条指令最多添加 ${MAX_BUTTONS} 个链接按钮。`);
	return out;
}

function checked(draft: CustomCommand): CustomCommand {
	const name = draft.name.trim().replace(/^\/+/, "").toLowerCase();
	if (!COMMAND_NAME.test(name)) {
		throw new Error("指令名需以小写英文字母开头，只含小写字母、数字和下划线，最多 32 位。");
	}
	if (RESERVED.has(name)) throw new Error(`“/${name}”是内置保留指令，请换一个名称。`);
	const description = draft.description.trim().replace(/\s+/g, " ");
	if (!description || [...description].length > 120) throw new Error("请填写 1-120 字的简短说明。");
	const reply = draft.reply.trim();
	if (!reply || [...reply].length > 4000) throw new Error("请填写 1-4000 字的回复内容。");
	return {
		...draft,
		name,
		description,
		reply,
		buttons: cleanButtons(draft.buttons ?? []),
	};
}

/** 按当前名称更新，而不是沿用打开对话框时的列表顺序。 */
export function editCommands(commands: CustomCommand[], edit: CommandEdit): CustomCommand[] {
	if (edit.kind === "add") {
		if (commands.length >= MAX_COMMANDS) throw new Error(`最多保存 ${MAX_COMMANDS} 条自定义指令。`);
		const next = checked(edit.draft);
		if (commands.some((entry) => entry.name === next.name)) throw new Error(`指令“/${next.name}”已存在。`);
		return [...commands, next];
	}
	const index = commands.findIndex((entry) => entry.name === edit.name);
	if (index < 0) throw new Error("这条指令已不存在，请关闭窗口后重试。");
	if (edit.kind === "remove") return commands.toSpliced(index, 1);
	const next = checked(edit.draft);
	if (commands.some((entry, at) => at !== index && entry.name === next.name)) {
		throw new Error(`指令“/${next.name}”已存在。`);
	}
	return commands.map((entry, at) => (at === index ? next : entry));
}
