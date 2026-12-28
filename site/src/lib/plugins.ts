import { existsSync, readdirSync, readFileSync } from "node:fs";
import { type Entry, inChinese, merge, type Plugin, parseIndex } from "./plugin-index.ts";
import { KINDS } from "./plugin-notes.ts";
import { read } from "./site.ts";

/** 官方扩展的目录。连不上时可以先下载，再把 PLUGIN_INDEX 设成文件的路径。 */
export const INDEX = "https://vod-studio.github.io/MofuBot-Plugins/index.json";

async function official(): Promise<Entry[]> {
	const file = process.env.PLUGIN_INDEX;
	if (file) return parseIndex(readFileSync(file, "utf8"));
	let reason: unknown;
	for (let wait = 1000; wait <= 4000; wait *= 2) {
		try {
			const answer = await fetch(INDEX, { signal: AbortSignal.timeout(10_000) });
			if (!answer.ok) throw new Error(String(answer.status));
			return parseIndex(await answer.text());
		} catch (error) {
			reason = error;
			await new Promise((resolve) => setTimeout(resolve, wait));
		}
	}
	// 发布时宁可停下，也不能让官方扩展从网站上消失
	if (process.env.CI) throw new Error(`没有读到官方插件目录 ${INDEX}`, { cause: reason });
	console.warn(`没有读到官方插件目录，这次只列出自带的插件：${reason}`);
	return [];
}

function bundled(): Entry[] {
	const dirs = existsSync("../plugins")
		? readdirSync("../plugins", { withFileTypes: true })
				.filter((entry) => entry.isDirectory())
				.map(({ name }) => `plugins/${name}`)
		: [];
	return [...dirs, "examples/plugin-toolbox"].map((dir) => {
		const manifest = JSON.parse(read(`${dir}/plugin.json`));
		return { id: manifest.id, ...inChinese(manifest) } as Entry;
	});
}

export const plugins = merge(bundled(), await official());
/** 有插件的分类才显示 */
export const kinds = [...KINDS, "其他" as const].filter((kind) => plugins.some((p) => p.kind === kind));
export const origin = (p: Plugin) => (p.official ? "官方扩展" : "镜像自带");
