import { execFileSync } from "node:child_process";
import { mkdirSync, writeFileSync } from "node:fs";
import { satteri } from "@astrojs/markdown-satteri";
import { defineConfig } from "astro/config";
import { titleFont } from "./src/lib/font.ts";
import { docsMarkdown } from "./src/lib/markdown.ts";

// 部署到 GitHub Pages 时由 .github/workflows/site.yml 传入域名和子路径，本地都在根目录。
const base = process.env.SITE_BASE || "/";

// 保持与 changelog/<版本>/ 相同的目录深度，让条目中的相对链接照常解析。
mkdirSync(".astro", { recursive: true });
writeFileSync(".astro/changelog.md", execFileSync("../scripts/release-notes.sh", ["--all"]));

export default defineConfig({
	site: process.env.SITE_ORIGIN || "http://localhost:4321",
	base,
	// 文件名就是地址，放在任何静态空间都不需要改写规则。
	build: { format: "preserve" },
	devToolbar: { enabled: false },
	integrations: [titleFont()],
	image: { service: { entrypoint: "astro/assets/services/sharp", config: { avif: { effort: 3 } } } },
	markdown: {
		shikiConfig: { theme: "css-variables" },
		processor: satteri({ hastPlugins: [docsMarkdown(base)] }),
	},
});
