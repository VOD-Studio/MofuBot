import { existsSync } from "node:fs";
import { dirname, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { defineHastPlugin } from "satteri";
import { DOCS } from "./docs.ts";
import { REPO } from "./project.ts";

const root = fileURLToPath(new URL("../../../", import.meta.url));

/** 仓库里的相对链接：站内有的指向站内，其余指向源码。指到不存在的文件时构建失败。 */
export function resolveLink(base: string, file: string, href: string): string {
	if (/^(https?:|mailto:|#)/.test(href)) return href;
	const [path = "", hash] = href.split("#");
	const target = resolve(dirname(file), decodeURIComponent(path));
	if (!existsSync(target)) throw new Error(`${relative(root, file)} 里的链接指向不存在的文件：${href}`);
	const name = relative(root, target);
	const doc = DOCS.find((d) => d.file === name);
	const home = base.replace(/\/?$/, "/");
	const page = doc
		? `${home}docs/${doc.slug}.html`
		: name === "CHANGELOG.md"
			? `${home}changelog.html`
			: `${REPO}/blob/main/${name}`;
	return hash ? `${page}#${hash}` : page;
}

/** 让仓库里给 GitHub 看的 Markdown 适合放进网站：标题由页面自己写，代码能复制，宽表格能横向滚动。 */
export const docsMarkdown = (base: string) =>
	defineHastPlugin({
		name: "mofubot-docs",
		element: [
			{
				filter: ["h1"],
				visit: (node, ctx) => ctx.removeNode(node),
			},
			{
				filter: ["a"],
				visit(node, ctx) {
					const href = node.properties.href;
					if (typeof href === "string" && ctx.fileURL)
						ctx.setProperty(node, "href", resolveLink(base, fileURLToPath(ctx.fileURL), href));
				},
			},
			{
				filter: ["pre"],
				visit: (node, ctx) =>
					ctx.wrapNode(node, { raw: '<div class="code"><button class="copy" type="button">复制</button></div>' }),
			},
			{
				filter: ["table"],
				visit: (node, ctx) => ctx.wrapNode(node, { raw: '<div class="scroll"></div>' }),
			},
		],
	});
