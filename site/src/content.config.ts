import { defineCollection } from "astro:content";
import { glob } from "astro/loaders";
import { DOCS } from "./lib/docs.ts";

/** 文档来自仓库，更新日志由程序使用的解析器合成。 */
export const collections = {
	pages: defineCollection({
		loader: glob({
			base: "..",
			pattern: [...DOCS.map((d) => d.file), "site/.astro/changelog.md"],
			generateId: ({ entry }) => entry,
		}),
	}),
};
