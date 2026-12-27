import { createHash } from "node:crypto";
import { readdir, readFile, writeFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import type { AstroIntegration } from "astro";
import subset from "subset-font";
import { ELEMENT_NODE, parse, TEXT_NODE, walkSync } from "ultrahtml";

const PACKAGE = "@fontsource/zcool-kuaile";
/** 占位的样式，构建结束时换成裁好的字体 */
export const SLOT = "/* title font */";

/** 用标题字体显示的文字：标题、按钮和加粗的小标题 */
function titles(html: string): string {
	let text = "";
	walkSync(parse(html), (node) => {
		if (node.type !== TEXT_NODE) return;
		for (let p = node.parent; p?.type === ELEMENT_NODE; p = p.parent) {
			if (/^(h[1-3]|b|a|button)$/.test(p.name)) {
				text += node.value;
				break;
			}
		}
	});
	return text.replace(/&#x([0-9a-f]+);/gi, (_, code: string) => String.fromCodePoint(Number.parseInt(code, 16)));
}

/**
 * 完整的中文标题字体有七百多 KB，页面只用到几百个字。构建结束后按实际用到的字裁出一份，所有页面共用。
 * 没有裁进去的字会换成系统字体。开发时直接用完整的。
 */
export function titleFont(): AstroIntegration {
	return {
		name: "title-font",
		hooks: {
			"astro:config:setup": ({ command, injectScript }) => {
				if (command === "dev") injectScript("page-ssr", `import "${PACKAGE}";`);
			},
			"astro:build:done": async ({ dir, logger }) => {
				const root = fileURLToPath(dir);
				const pages = (await readdir(root, { recursive: true })).filter((path) => path.endsWith(".html"));
				const html = await Promise.all(pages.map((path) => readFile(root + path, "utf8")));
				// 脚本也会写标题，它们的文字都写在源码里
				const scripts = new URL("../scripts/", import.meta.url);
				const code = await Promise.all((await readdir(scripts)).map((name) => readFile(new URL(name, scripts), "utf8")));
				const text = html.map(titles).join("") + code.join("").replace(/\/\*.*?\*\/|\/\/.*/gs, "");
				const chars = [...new Set(text)].filter((char) => char > "\u2000").sort();

				const full = fileURLToPath(import.meta.resolve(`${PACKAGE}/files/zcool-kuaile-chinese-simplified-400-normal.woff2`));
				const font = await subset(await readFile(full), chars.join(""), { targetFormat: "woff2" });
				const name = `_astro/title.${createHash("sha256").update(font).digest("hex").slice(0, 8)}.woff2`;
				await writeFile(root + name, font);
				const range = chars.map((char) => `U+${char.codePointAt(0)?.toString(16)}`).join();
				await Promise.all(
					pages.map((path, i) => {
						const page = html[i] ?? "";
						const base = /<html [^>]*data-base="([^"]*)"/.exec(page)?.[1] ?? "/";
						const face = `@font-face{font-family:"ZCOOL KuaiLe";font-display:swap;src:url(${base}${name}) format("woff2");unicode-range:${range}}`;
						return writeFile(root + path, page.replace(SLOT, face));
					}),
				);
				logger.info(`标题字体保留 ${chars.length} 个字，${Math.round(font.length / 1024)} KB`);
			},
		},
	};
}
