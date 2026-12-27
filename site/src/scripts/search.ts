/** 文档搜索。索引在第一次点进搜索框时才下载。 */
import type { Section } from "../pages/search.json.ts";
import { $, el, picture, url } from "./dom.ts";
import { onPage } from "./page.ts";

let index: Promise<Section[]> | undefined;

const load = () => {
	index ??= fetch(url("search.json")).then((answer) => {
		if (!answer.ok) throw new Error(`索引下载失败：${answer.status}`);
		return answer.json();
	});
	return index;
};

const message = (text: string) => el("div", "none", picture("search-none", 180, 101), text);

onPage(".search", () => {
	const input = $<HTMLInputElement>("q");
	const hits = $("hits");

	async function show() {
		const typed = input.value;
		const words = typed.trim().toLowerCase().split(/\s+/).filter(Boolean);
		if (!words.length) return hits.replaceChildren();
		let sections: Section[];
		try {
			sections = await load();
		} catch {
			index = undefined;
			hits.replaceChildren(message("索引没有下载下来，请再试一次"));
			return;
		}
		// 等索引时又打了字，由后一次来显示
		if (input.value !== typed) return;
		const found = sections
			.map((section) => {
				const title = `${section.page} ${section.title}`.toLowerCase();
				const text = section.text.toLowerCase();
				const all = words.every((w) => title.includes(w) || text.includes(w));
				const score = words.reduce((n, w) => n + (title.includes(w) ? 10 : 0) + Math.min(5, text.split(w).length - 1), 0);
				return { section, score: all ? score : 0 };
			})
			.filter((hit) => hit.score > 0)
			.sort((a, b) => b.score - a.score)
			.slice(0, 8);
		if (!found.length) return hits.replaceChildren(message("地毯下面也没有，换个词试试"));
		hits.replaceChildren(
			...found.map(({ section }) => {
				const at = Math.max(0, section.text.toLowerCase().indexOf(words[0] ?? "") - 16);
				const link = el(
					"a",
					"",
					el("b", "", section.title ? `${section.page}：${section.title}` : section.page),
					el("span", "", (at ? "…" : "") + section.text.slice(at, at + 64)),
				);
				link.href = url(section.url);
				return link;
			}),
		);
	}

	input.addEventListener("focus", () => load().catch(() => (index = undefined)));
	input.addEventListener("input", show);
});
