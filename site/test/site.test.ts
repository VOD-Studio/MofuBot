import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { parse, TEXT_NODE, walkSync } from "ultrahtml";
import { querySelectorAll } from "ultrahtml/selector";
import type { Section } from "../src/pages/search.json.ts";

// 检查构建结果，因此要先构建。带子路径构建时也能检查。
const dist = fileURLToPath(new URL("../dist", import.meta.url));
const base = (process.env.SITE_BASE || "/").replace(/\/?$/, "/");
const pages = readdirSync(dist, { recursive: true })
	.map(String)
	.filter((path) => path.endsWith(".html"))
	.map((path) => ({ path, html: readFileSync(join(dist, path), "utf8") }));
const ids = new Map(pages.map(({ path, html }) => [path, [...html.matchAll(/\sid="([^"]+)"/g)].map(([, id = ""]) => id)]));

const isFile = (name: string) => statSync(join(dist, name), { throwIfNoEntry: false })?.isFile() ?? false;

/** 站内地址有问题时返回原因。地址都从部署的子路径算起，在哪一级目录都一样。 */
function problem(page: string, url: string): string | undefined {
	const [file = "", hash] = url.split("#");
	if (file && !file.startsWith(base)) return "没有带上子路径";
	if (file.endsWith(".html")) return "地址带着 .html";
	const path = decodeURIComponent(file.slice(base.length));
	// 与 nginx.conf 查找文件的顺序相同
	const target = file ? [path, `${path}.html`, `${path}index.html`].find((name) => isFile(name)) : page;
	if (!target) return "文件不存在";
	if (hash && !ids.get(target)?.includes(decodeURIComponent(hash))) return "没有这个锚点";
}

test("站内链接、锚点和图片都存在", () => {
	assert.ok(pages.length > 10);
	const broken: string[] = [];
	const check = (from: string, url: string) => {
		if (/^(https?:|data:|mailto:)/.test(url)) return;
		const why = problem(from, url);
		if (why) broken.push(`${from} → ${url}（${why}）`);
	};
	// 代码示例里的地址不是链接
	for (const { path, html } of pages)
		for (const [, url = ""] of html.replace(/<code.*?<\/code>/gs, "").matchAll(/\s(?:href|src|srcset)="([^"]*)"/g))
			for (const one of url.split(", ")) check(path, one.replace(/ \d+w$/, ""));
	for (const name of readdirSync(join(dist, "_astro")).filter((file) => file.endsWith(".css")))
		for (const [, url = ""] of readFileSync(join(dist, "_astro", name), "utf8").matchAll(/url\(["']?([^"')]+)/g))
			check(name, url);
	const sections: Section[] = JSON.parse(readFileSync(join(dist, "search.json"), "utf8"));
	for (const { url } of sections) check("search.json", base + url);
	assert.deepEqual(broken, []);
});

test("更新页列出每个版本，与程序的版本顺序相同", () => {
	const versions = readdirSync(new URL("../../changelog/", import.meta.url)).sort((a, b) =>
		b.localeCompare(a, "en", { numeric: true }),
	);
	const html = pages.find((p) => p.path === "changelog.html")?.html ?? "";
	assert.ok(html.includes(`现在是 ${versions[0]}。`));
	assert.deepEqual(
		[...html.matchAll(/<h2\b[^>]*>(\d+\.\d+\.\d+)（/g)].map((m) => m[1]),
		versions,
	);
});

test("标题用到的字都在裁好的字体里", () => {
	for (const { path, html } of pages) {
		// 一种字体可能拆成西文和中文两份
		const range = [...html.matchAll(/unicode-range:([^}]+)}/g)].flatMap(([, list = ""]) => list.split(","));
		const known = new Set(range.map((code) => String.fromCodePoint(Number.parseInt(code.slice(2), 16))));
		assert.ok(known.size > 100, `${path} 没有标题字体`);
		let titles = "";
		for (const heading of querySelectorAll(parse(html), "h1,h2,h3")) {
			walkSync(heading, (node) => {
				if (node.type === TEXT_NODE) titles += node.value;
			});
		}
		assert.ok(titles.trim(), `${path} 没有标题文字`);
		assert.deepEqual(
			[...titles].filter((char) => /\p{Script=Han}/u.test(char) && !known.has(char)),
			[],
			path,
		);
	}
});

test("脚本里用到的图片都存在", () => {
	const scripts = fileURLToPath(new URL("../src/scripts", import.meta.url));
	const source = readdirSync(scripts).map((name) => readFileSync(join(scripts, name), "utf8"));
	const names = source.flatMap((text) => [...text.matchAll(/"([a-z]-[a-z]+)"/g)].map(([, name = ""]) => name));
	assert.ok(names.length > 10);
	assert.deepEqual(
		names.filter((name) => !existsSync(join(dist, `img/${name}.webp`))),
		[],
	);
});

test("每一页都有一个大标题，编号不重复，图片有替代文字和宽高", () => {
	for (const { path, html } of pages) {
		assert.equal(html.match(/<h1[ >]/g)?.length, 1, `${path} 的大标题不是一个`);
		const all = ids.get(path) ?? [];
		assert.equal(new Set(all).size, all.length, `${path} 有重复的编号`);
		for (const [tag] of html.matchAll(/<img [^>]*>/g))
			for (const name of ["alt", "width", "height"]) assert.match(tag, new RegExp(`\\s${name}\\b`), `${path}: ${tag}`);
	}
});
