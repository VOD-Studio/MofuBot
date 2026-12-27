import { type Kind, NOTES } from "./plugin-notes.ts";

/** 没有配图标的插件用这一个 */
const PUZZLE =
	"M15.39 4.39a1 1 0 0 0 1.68-.474 2.5 2.5 0 1 1 3.014 3.015 1 1 0 0 0-.474 1.68l1.683 1.682a2.414 2.414 0 0 1 0 3.414L19.61 15.39a1 1 0 0 1-1.68-.474 2.5 2.5 0 1 0-3.014 3.015 1 1 0 0 1 .474 1.68l-1.683 1.682a2.414 2.414 0 0 1-3.414 0L8.61 19.61a1 1 0 0 0-1.68.474 2.5 2.5 0 1 1-3.014-3.015 1 1 0 0 0 .474-1.68l-1.683-1.682a2.414 2.414 0 0 1 0-3.414L4.39 8.61a1 1 0 0 1 1.68.474 2.5 2.5 0 1 0 3.014-3.015 1 1 0 0 1-.474-1.68l1.683-1.682a2.414 2.414 0 0 1 3.414 0z";

export interface Plugin {
	id: string;
	name: string;
	description: string;
	/** 从官方目录安装的才有自己的版本，自带的跟着 MofuBot 更新 */
	version?: string;
	homepage?: string;
	official: boolean;
	icon: string;
	kind: Kind | "其他";
	commands: string[];
	data?: [string, string];
}
export type Entry = Pick<Plugin, "id" | "name" | "description"> & { version?: string; homepage?: string };

/** 名称和说明默认是英文，中文写在 locales.zh 里。以前的写法直接是中文，照用。 */
export function inChinese({ name, description, locales }: { name?: unknown; description?: unknown; locales?: { zh?: object } }) {
	return { name, description, ...locales?.zh };
}

const numbers = (version: string) => version.split(/[-+]/)[0]?.split(".").map(Number) ?? [];
/** 最新的正式版，与后台市场默认装的一致；带连字符的是测试版，没有正式版时才用。目录不保证排好顺序。 */
export function latest(versions: string[]): string | undefined {
	const stable = versions.filter((v) => !v.includes("-"));
	return (stable.length ? stable : versions).toSorted((a, b) => {
		const x = numbers(a);
		const y = numbers(b);
		const at = x.findIndex((n, i) => n !== (y[i] ?? 0));
		return at < 0 ? y.length - x.length : (y[at] ?? 0) - (x[at] ?? 0);
	})[0];
}

/** 目录在别处维护，写法不对时说清楚是哪一项，不把坏数据印到页面上。 */
export function parseIndex(text: string): Entry[] {
	const list: unknown = JSON.parse(text)?.plugins;
	if (!Array.isArray(list)) throw new Error("插件目录里没有 plugins");
	return list.map((item) => {
		const { id, homepage, versions } = item ?? {};
		const { name, description } = inChinese(item ?? {});
		const version = Array.isArray(versions)
			? latest(versions.map((v) => String(v?.version ?? "")).filter(Boolean))
			: item?.version;
		const entry = { id, name, description, version };
		for (const [key, value] of Object.entries(entry))
			if (typeof value !== "string" || !value.trim()) throw new Error(`插件目录里的 ${id ?? "某一项"} 缺少 ${key}`);
		return { ...entry, homepage: /^https:\/\//.test(homepage) ? homepage : undefined } as Entry;
	});
}

/** 合并两处的插件，再补上官网自己的图标和分类。 */
export function merge(own: Entry[], extra: Entry[]): Plugin[] {
	const order = Object.keys(NOTES);
	const place = (id: string) => (order.includes(id) ? order.indexOf(id) : order.length);
	const taken = new Set(own.map((p) => p.id));
	return [
		...own.map((p) => ({ ...p, official: false })),
		...extra.filter((p) => !taken.has(p.id)).map((p) => ({ ...p, official: true })),
	]
		.map((p) => ({ icon: PUZZLE, kind: "其他" as const, commands: [], ...p, ...NOTES[p.id] }))
		.sort((a, b) => place(a.id) - place(b.id));
}
