import type { LogEntry } from "#admin/entities/service/model/types.ts";
import { locale, moment } from "#common/format.ts";

export type Level = "all" | "warn" | "error";

/** 读取日志的地址，warn 包括出错的 */
export function logsOf(level: Level, text: string) {
	const query = new URLSearchParams();
	if (level !== "all") query.set("level", level);
	if (text) query.set("q", text);
	return query.size > 0 ? `logs?${query}` : "logs";
}
export const LOGS = logsOf("all", "");

const MODELS = new Set(["models", "llm", "spend", "draw", "voice", "cover", "songbook"]);
const TALKING = new Set([
	"assistant",
	"chat",
	"broker",
	"memory",
	"mood",
	"journal",
	"knowledge",
	"persona",
	"sticker",
	"meme",
	"reminder",
	"updates",
]);

/** 是哪个部分写下的 */
export function sourceOf({ source }: LogEntry) {
	if (MODELS.has(source)) return "模型";
	if (TALKING.has(source)) return "机器人";
	if (source === "platform") return "渠道";
	if (source === "plugin" || source === "rpc") return "插件";
	if (source === "connect" || source === "browse") return "工具";
	return "系统";
}

/** 最能说明在哪里的在前 */
const PLACES = ["name", "plugin", "model", "provider", "server", "agent", "host", "platform"];
/** 已经在别处显示，或者只有程序用得到 */
const HIDDEN = new Set(["site", "account", "error", "room", "conversation"]);

/** 分成“哪里”和“经过”，names 是网站的名字 */
export function describe({ text, about = {} }: LogEntry, names: Map<string, string>) {
	const key = PLACES.find((k) => about[k]);
	const where = (key && about[key]) || names.get(about.site ?? "") || "";
	const rest = Object.entries(about)
		.filter(([k]) => k !== key && !HIDDEN.has(k) && !(k === "platform" && about.name))
		.map(([k, v]) => `${k}=${v}`);
	return { where, what: [[text, about.error].filter(Boolean).join("："), ...rest].join(" ") };
}

/** 今天的只写几点，精确到秒 */
export function stamp(at: string) {
	const time = new Date(at);
	return time.toDateString() === new Date().toDateString() ? time.toLocaleTimeString(locale, { hour12: false }) : moment(at);
}
