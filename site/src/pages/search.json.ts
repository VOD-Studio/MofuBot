import { getEntry } from "astro:content";
import type { APIRoute } from "astro";
import { DOCS } from "../lib/docs.ts";

/** 一节内容。地址相对网站根目录。 */
export type Section = { page: string; title: string; url: string; text: string };

const ENTITIES: Record<string, string> = {
	lt: "<",
	gt: ">",
	quot: '"',
	"#39": "'",
	"#x27": "'",
	"#x3C": "<",
	"#x26": "&",
	amp: "&",
};
const plain = (html: string) =>
	html
		.replace(/<button.*?<\/button>|<[^>]+>/gs, " ")
		.replace(/&(#?\w+);/g, (all, name: string) => ENTITIES[name] ?? all)
		.replace(/\s+/g, " ")
		.trim();

/** 按小节建立索引，搜到后直接跳到那一节。 */
export const GET: APIRoute = async () => {
	const sections: Section[] = [];
	for (const doc of DOCS) {
		const html = (await getEntry("pages", doc.file))?.rendered?.html;
		if (!html) throw new Error(`没有读到 ${doc.file}`);
		for (const part of html.split(/(?=<h[23] )/)) {
			const [, id = "", title = ""] = /^<h[23] [^>]*?id="([^"]*)"[^>]*>(.*?)<\/h[23]>/s.exec(part) ?? [];
			const text = plain(part.replace(/^<h[23] .*?<\/h[23]>/s, ""));
			sections.push({ page: doc.title, title: plain(title), url: `docs/${doc.slug}.html${id ? `#${id}` : ""}`, text });
		}
	}
	return Response.json(sections);
};
