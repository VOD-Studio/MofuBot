import { defineCollection } from "astro:content";
import { glob } from "astro/loaders";
import { DOCS } from "./lib/docs.ts";

/** 直接读仓库里的 Markdown，不另存一份。编号就是文件路径。 */
export const collections = {
	pages: defineCollection({
		loader: glob({ base: "..", pattern: [...DOCS.map((d) => d.file), "CHANGELOG.md"], generateId: ({ entry }) => entry }),
	}),
};
