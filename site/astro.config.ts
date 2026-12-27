import { execFileSync } from "node:child_process";
import { mkdirSync, writeFileSync } from "node:fs";
import { satteri } from "@astrojs/markdown-satteri";
import { defineConfig } from "astro/config";
import { titleFont } from "./src/lib/font.ts";
import { docsMarkdown } from "./src/lib/markdown.ts";

// 默认放在根目录，域名由 nginx.conf 按访问的地址填写。部署在子路径下时传入 SITE_ORIGIN 和 SITE_BASE。
const base = process.env.SITE_BASE || "/";

// 保持与 changelog/<版本>/ 相同的目录深度，让条目中的相对链接照常解析。
mkdirSync(".astro", { recursive: true });
writeFileSync(".astro/changelog.md", execFileSync("../scripts/release-notes.sh", ["--all"]));

export default defineConfig({
	site: process.env.SITE_ORIGIN || "http://localhost:4321",
	base,
	// 每页一个文件，由 nginx.conf 去掉地址里的 .html，并让旧地址跳过来。GitHub Pages 这类静态空间自己会处理。
	build: { format: "preserve" },
	devToolbar: { enabled: false },
	integrations: [titleFont()],
	image: { service: { entrypoint: "astro/assets/services/sharp", config: { avif: { effort: 3 } } } },
	markdown: {
		shikiConfig: { theme: "css-variables" },
		processor: satteri({ hastPlugins: [docsMarkdown(base)] }),
	},
});
