import { createElement, Fragment, type ReactNode, useSyncExternalStore } from "react";
import { setLocale } from "#common/format.ts";

/** 译文。ui 的键是源码里的中文，server 的键是服务端返回的中文，{0} 是代入的内容 */
export interface Table {
	ui: Record<string, string>;
	server: Record<string, string>;
}

const KEY = "mofubot:language";
export const LANGUAGES = [
	{ value: "zh-CN", label: "中文", short: "中" },
	{ value: "en", label: "English", short: "EN", table: () => import("./locales/en.json") },
	{ value: "ja", label: "日本語", short: "あ", table: () => import("./locales/ja.json") },
] as const;
export type Language = (typeof LANGUAGES)[number]["value"];

/** 选过的语言，没选过时跟随浏览器 */
export function language(chosen = localStorage.getItem(KEY), preferred: readonly string[] = navigator.languages): Language {
	for (const tag of [chosen ?? "", ...preferred]) {
		const found = LANGUAGES.find(({ value }) => value.slice(0, 2) === tag.slice(0, 2).toLowerCase());
		if (found) return found.value;
	}
	return "en";
}

const watching = new Set<() => void>();
/** 当前的语言。用它的组件在换语言后重新显示，里面的组件也跟着重新取译文 */
export const useLanguage = () =>
	useSyncExternalStore(
		(changed) => {
			watching.add(changed);
			return () => watching.delete(changed);
		},
		() => shown,
	);

/** 换界面的语言，译文读到之后才换，页面上填了一半的内容都留着 */
export async function switchLanguage(value: Language) {
	if (!(await load(value))) return;
	localStorage.setItem(KEY, value);
	for (const changed of watching) changed();
}

const TITLE = "MofuBot 后台";
const none: Table = { ui: {}, server: {} };
let table = none;
let patterns: { match: RegExp; text: string; size: number }[] = [];

export function use(next: Table) {
	table = next;
	patterns = Object.entries(next.server)
		.filter(([key]) => /\{\d+\}/.test(key))
		.map(([key, text]) => ({
			match: new RegExp(`^${key.replace(/[.*+?^$()|[\]\\]/g, "\\$&").replace(/\{\d+\}/g, "(.+?)")}$`, "s"),
			text,
			size: key.length,
		}))
		.toSorted((a, b) => b.size - a.size); // 越具体的越先匹配
}

let shown: Language = "zh-CN";
let wanted: Language = shown;
/** 换成 code 的译文。读取时又选了别的语言，就不再换，返回 false */
export async function load(code: Language) {
	wanted = code;
	const found = LANGUAGES.find(({ value }) => value === code);
	const next = found && "table" in found ? (await found.table()).default : none;
	if (wanted !== code) return false;
	use(next);
	shown = code;
	setLocale(code);
	document.documentElement.lang = code;
	document.title = t(TITLE);
	return true;
}

/** 代入内容。{0|model|models} 按第 0 项是不是 1 选用单数或复数 */
function fill<T>(text: string, args: T[]): (string | T)[] {
	return text.split(/(\{\d+(?:\|[^{}|]*\|[^{}|]*)?\})/).map((part) => {
		const [, at, one, many] = /^\{(\d+)(?:\|([^|]*)\|([^|]*))?\}$/.exec(part) ?? [];
		if (at === undefined) return part;
		const value = args[Number(at)] as T;
		return one === undefined ? value : String(value) === "1" ? one : (many ?? "");
	});
}

export const t = (text: string, ...args: unknown[]) => fill(table.ui[text] ?? text, args).join("");
/** 同上，代入的内容可以是元素 */
export const rich = (text: string, ...args: ReactNode[]) =>
	createElement(Fragment, null, ...fill<ReactNode>(table.ui[text] ?? text, args));

/** 翻译服务端返回的说明和错误。错误常由几段接成，逐段查找，没有译文的保持原样 */
export function served(text: string): string {
	const whole = table.server[text];
	if (whole !== undefined) return whole;
	for (const { match, text: translated } of patterns) {
		const found = match.exec(text);
		if (found) return fill(translated, found.slice(1).map(served)).join("");
	}
	for (const { index, 0: mark } of text.matchAll(/: |：|\n/g)) {
		const head = served(text.slice(0, index));
		if (head !== text.slice(0, index)) return `${head}${mark === "\n" ? mark : ": "}${served(text.slice(index + mark.length))}`;
	}
	return text;
}

/** 翻译一份数据里由服务端写好的说明，names 是这些字段的名称 */
export function servedIn<T>(value: T, names: ReadonlySet<string>, inside = false): T {
	if (typeof value === "string") return (inside ? served(value) : value) as T;
	if (Array.isArray(value)) return value.map((v) => servedIn(v, names, inside)) as T;
	if (value === null || typeof value !== "object") return value;
	return Object.fromEntries(Object.entries(value).map(([key, v]) => [key, servedIn(v, names, inside || names.has(key))])) as T;
}
