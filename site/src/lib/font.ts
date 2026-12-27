import { createHash } from "node:crypto";
import { readdir, readFile, writeFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import type { AstroIntegration } from "astro";
import subset from "subset-font";
import { ELEMENT_NODE, parse, TEXT_NODE, walkSync } from "ultrahtml";

interface TitleFont {
	/** 样式里写的名字 */
	family: string;
	package: string;
	/** 包里按字符范围拆开的几份，各裁各的 */
	parts: string[];
	/** 脚本也会写标题时，把脚本里的字一起留下 */
	scripts?: boolean;
}

/** 两种外观各用一种标题字体。都按 OFL-1.1 授权，许可全文跟字体放在一起。 */
const FONTS = {
	kuaile: {
		family: "ZCOOL KuaiLe",
		package: "@fontsource/zcool-kuaile",
		parts: ["zcool-kuaile-chinese-simplified-400-normal"],
		scripts: true,
	},
	// 得意黑保留了自己的名字，裁剪过的要换一个名字
	smiley: {
		family: "MofuBot Title",
		package: "@fontsource/smiley-sans",
		parts: ["smiley-sans-latin-400-italic", "smiley-sans-chinese-simplified-400-italic", "smiley-sans-extra-400-italic"],
	},
} satisfies Record<string, TitleFont>;

/** 占位的样式，构建结束时换成裁好的字体。每页用一种。 */
export const slot = (name: keyof typeof FONTS) => `/* title font: ${name} */`;

/** 用标题字体显示的文字：标题、按钮、加粗的小标题和钟点 */
function titles(html: string): string {
	let text = "";
	walkSync(parse(html), (node) => {
		if (node.type !== TEXT_NODE) return;
		for (let p = node.parent; p?.type === ELEMENT_NODE; p = p.parent) {
			if (/^(h[1-3]|b|a|button)$/.test(p.name) || p.attributes.class?.split(" ").includes("clock")) {
				text += node.value;
				break;
			}
		}
	});
	return text.replace(/&#x([0-9a-f]+);/gi, (_, code: string) => String.fromCodePoint(Number.parseInt(code, 16)));
}

const read = (font: TitleFont, file: string) => readFile(new URL(file, import.meta.resolve(font.package)));

/** 这一份字体里有哪些字，写在包自带的样式里。 */
async function covers(font: TitleFont, part: string): Promise<(char: string) => boolean> {
	const range = (await read(font, "index.css"))
		.toString()
		.split("@font-face")
		.find((face) => face.includes(`${part}.woff2`))
		?.match(/unicode-range:([^;}]+)/)?.[1];
	if (!range) return () => true;
	const spans = [...range.matchAll(/U\+([0-9a-f]+)(?:-([0-9a-f]+))?/gi)].map(([, from = "", to = from]) => [
		Number.parseInt(from, 16),
		Number.parseInt(to, 16),
	]);
	return (char) => spans.some(([from = 0, to = 0]) => from <= (char.codePointAt(0) ?? 0) && (char.codePointAt(0) ?? 0) <= to);
}

/**
 * 完整的中文标题字体有七百多 KB，页面只用到几百个字。构建结束后按实际用到的字裁出一份，用同一种字体的页面共用。
 * 没有裁进去的字会换成系统字体。开发时直接用完整的。
 */
export function titleFont(): AstroIntegration {
	return {
		name: "title-font",
		hooks: {
			"astro:config:setup": ({ command, injectScript }) => {
				if (command === "dev")
					injectScript(
						"page-ssr",
						Object.values(FONTS)
							.map((font) => `import "${font.package}";`)
							.join(""),
					);
			},
			"astro:build:done": async ({ dir, logger }) => {
				const root = fileURLToPath(dir);
				const paths = (await readdir(root, { recursive: true })).filter((path) => path.endsWith(".html"));
				const pages = await Promise.all(paths.map(async (path) => ({ path, html: await readFile(root + path, "utf8") })));
				// 脚本写的标题，文字都在源码里
				const scripts = new URL("../scripts/", import.meta.url);
				const code = await Promise.all((await readdir(scripts)).map((name) => readFile(new URL(name, scripts), "utf8")));
				const written = code.join("").replace(/\/\*.*?\*\/|\/\/.*/gs, "");

				for (const [key, font] of Object.entries<TitleFont>(FONTS)) {
					const mark = slot(key as keyof typeof FONTS);
					const users = pages.filter(({ html }) => html.includes(mark));
					const text = users.map(({ html }) => titles(html)).join("") + (font.scripts ? written : "0123456789");
					// 旧外观的西文用另一种字体；新外观的步骤编号由样式写出，数字要留全
					const wanted = [...new Set(text)].filter((char) => char > (font.scripts ? "\u2000" : " ")).sort();
					const license = `_astro/${key}-OFL.txt`;
					await writeFile(root + license, await read(font, "LICENSE"));
					const faces: { name: string; range: string }[] = [];
					let size = 0;
					for (const part of font.parts) {
						const has = await covers(font, part);
						const chars = wanted.filter(has);
						if (!chars.length) continue;
						const file = await subset(await read(font, `files/${part}.woff2`), chars.join(""), {
							targetFormat: "woff2",
						});
						const name = `_astro/${key}.${createHash("sha256").update(file).digest("hex").slice(0, 8)}.woff2`;
						await writeFile(root + name, file);
						size += file.length;
						faces.push({ name, range: chars.map((char) => `U+${char.codePointAt(0)?.toString(16)}`).join() });
					}
					for (const { path, html } of users) {
						const base = /<html [^>]*data-base="([^"]*)"/.exec(html)?.[1] ?? "/";
						const css = faces
							.map(
								({ name, range }) =>
									`@font-face{font-family:"${font.family}";font-display:swap;src:url(${base}${name}) format("woff2");unicode-range:${range}}`,
							)
							.join("");
						await writeFile(root + path, html.replace(mark, `/* OFL-1.1, ${base}${license} */${css}`));
					}
					logger.info(`${font.family} 保留 ${wanted.length} 个字，${Math.round(size / 1024)} KB`);
				}
			},
		},
	};
}
