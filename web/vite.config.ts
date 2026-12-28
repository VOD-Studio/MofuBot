import tailwindcss from "@tailwindcss/vite";
import { defineConfig, type Plugin } from "vite";
import { translate } from "./messages.ts";
import { rounded } from "./rounded.ts";
import { ICONS } from "./src/admin/shared/ui/icons.ts";

/** 字体包同时带有 woff2 和 woff，浏览器都支持前者，去掉后者可以让产物小一半 */
const woff2Only: Plugin = {
	name: "woff2-only",
	enforce: "pre",
	transform: (code, id) => (id.includes("@fontsource") ? code.replace(/, url\([^)]+\.woff\) format\('woff'\)/g, "") : undefined),
};

/** 入口很小，主程序要等它运行后才开始下载。写进页面里，浏览器读到页面就一起下载 */
const early: Plugin = {
	name: "early",
	transformIndexHtml: {
		order: "post",
		handler(_, { bundle = {}, chunk }) {
			const main = Object.values(bundle).find(
				(file) => file.type === "chunk" && chunk?.dynamicImports.includes(file.fileName) && MAIN.has(file.name),
			);
			if (main?.type !== "chunk") return [];
			const styles = [...(main.viteMetadata?.importedCss ?? [])];
			return [
				// 管理员换过的外观，由服务端提供。放在最前面，登录页一出现就是换过的样子
				{ tag: "link", attrs: { id: "look", rel: "stylesheet", href: LOOKS[main.name] } },
				{ tag: "link", attrs: { rel: "modulepreload", crossorigin: true, href: `./${main.fileName}` } },
				...styles.map((file) => ({ tag: "link", attrs: { rel: "preload", as: "style", href: `./${file}` } })),
			];
		},
	},
};
/** 后台和应用的主程序，由各自的入口在读到译文后启动 */
const MAIN = new Set(["app", "portal"]);
/** 应用给网站的用户看，只跟随颜色这些，不带管理员给后台写的 CSS */
const LOOKS: Record<string, string> = { app: "./look.css", portal: "../admin/base.css" };

/** 三个入口共用的字体样式是单独的一份，名称带哈希。独立前端只引用 kit.css，由它去引用 */
const fonted: Plugin = {
	name: "fonted",
	enforce: "post",
	generateBundle(_, bundle) {
		const kit = Object.values(bundle).find((file) => file.type === "chunk" && file.isEntry && file.name === "kit");
		const css = bundle["kit.css"];
		if (kit?.type !== "chunk" || css?.type !== "asset") throw new Error("没有构建出 kit");
		const others = [...(kit.viteMetadata?.importedCss ?? [])].filter((file) => file !== "kit.css");
		css.source = `${others.map((file) => `@import "./${file}";`).join("")}${css.source}`;
	},
};

/** 后台、应用和 kit 的圆角都跟着 --round 变 */
const scaled: Plugin = {
	name: "scaled",
	enforce: "post",
	generateBundle(_, bundle) {
		for (const file of Object.values(bundle))
			if (file.type === "asset" && file.fileName.endsWith(".css")) file.source = rounded(String(file.source));
	},
};

/** 插件用到的图标各写成一个文件，聊天窗口按名称去取，不用把整套图标带在脚本里 */
const stickers: Plugin = {
	name: "stickers",
	generateBundle() {
		for (const [name, shape] of Object.entries(ICONS))
			this.emitFile({
				type: "asset",
				fileName: `icons/${name}.svg`,
				source: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="-5 -5 74 74" fill="none" stroke="#43355f" stroke-width="3" stroke-linecap="round" stroke-linejoin="round">${shape}</svg>`,
			});
	},
};

/** 把后台源码里的中文换成按语言查表，服务端给的译文也在同一张表里 */
const localized: Plugin = {
	name: "localized",
	enforce: "pre",
	transform(code, id) {
		if (!/\/src\/(admin|portal|common)\/.*\.tsx?$/.test(id) || id.endsWith("/i18n.ts")) return;
		const out = translate(code, id);
		if (out.messages.length === 0) return;
		const runtime = new URL("./src/admin/shared/i18n/i18n.ts", import.meta.url).pathname;
		return { code: `${out.code}\nimport { rich as __rich, t as __t } from ${JSON.stringify(runtime)};`, map: null };
	},
};

// 后台、聊天窗口和 kit 的脚本、样式不带哈希：服务端每次都要求浏览器确认更新，别人引用的地址也不会变。
// 其余的都放在 files 里，名称带哈希，可以一直缓存。
const FIXED = new Set(["app", "kit"]);
/** 用 Preact 写的两份：网站引用的聊天窗口，和后台里预览它的那一份。后者写在后台的目录里，要在后台之后构建 */
const WIDGETS: Record<string, { outDir: string; entry: string; file: string }> = {
	widget: { outDir: "dist", entry: "src/widget/app/main.tsx", file: "widget.js" },
	preview: { outDir: "dist/admin", entry: "src/widget/app/preview.tsx", file: "preview.js" },
};
export default defineConfig(({ mode }) => ({
	// 聊天窗口要嵌进别人的网页，用体积小的 Preact；后台用 React 和 shadcn/ui。
	esbuild: { jsx: "automatic", jsxImportSource: WIDGETS[mode] ? "preact" : "react" },
	plugins: WIDGETS[mode] ? [] : [localized, woff2Only, early, fonted, scaled, stickers, tailwindcss()],
	base: "./",
	publicDir: WIDGETS[mode] ? false : "public",
	build: WIDGETS[mode]
		? {
				outDir: WIDGETS[mode].outDir,
				emptyOutDir: false,
				target: "es2022",
				lib: {
					entry: WIDGETS[mode].entry,
					formats: ["iife"],
					name: "__mofubotWidget",
					fileName: () => WIDGETS[mode]?.file ?? "",
				},
			}
		: {
				outDir: "dist/admin",
				emptyOutDir: true,
				target: "es2022",
				chunkSizeWarningLimit: 750,
				// 页面的安全策略不允许 data: 字体。
				assetsInlineLimit: 0,
				rollupOptions: {
					// 后台、插件的应用，和插件的独立前端可以引用的脚本与样式。三样共用字体和组件。
					input: { app: "index.html", shell: "portal.html", kit: "src/kit/kit.ts" },
					preserveEntrySignatures: "exports-only",
					// 组件库里的 "use client" 标记对打包没有影响。
					onwarn: (warning, warn) => warning.code !== "MODULE_LEVEL_DIRECTIVE" && warn(warning),
					output: {
						entryFileNames: ({ name }) => (FIXED.has(name) ? `${name}.js` : "files/[name]-[hash].js"),
						chunkFileNames: "files/[name]-[hash].js",
						assetFileNames: ({ names: [name = ""] }) =>
							name.endsWith(".css") && FIXED.has(name.slice(0, -4)) ? name : "files/[name]-[hash][extname]",
					},
				},
			},
	root: mode === "admin" ? undefined : ".",
}));
