import type { compile } from "tailwindcss";
import { PARTS } from "#common/theme.ts";

/** 用得到时才下载 Tailwind，不写 CSS 的人不受影响 */
const tailwind = async () => {
	const [{ compile }, theme] = await Promise.all([import("tailwindcss"), import("tailwindcss/theme.css?raw")]);
	return { compile, theme: theme.default };
};
export type Tailwind = () => Promise<{ compile: typeof compile; theme: string }>;

/** 样式用在哪里：聊天窗口，或后台自己 */
export interface Place {
	/** 部位的名称换成的选择器，没有这个部位时为空 */
	part: (name: string) => string | undefined;
	/** 这里能用的 Tailwind 主题和变体 */
	setup: string;
}

/**
 * 站长写的内容里能用的写法，展开前先换成页面里的选择器。
 *
 * 网页上的 CSS 用 `mofubot-widget::part(bubble)`，同一段搬到后台也要能用；而 `::part()` 在自己的
 * Shadow DOM 里选不中自己的元素，所以换成属性选择器。后台没有 Shadow DOM，借用同样的写法。
 */
export function localize(css: string, { part }: Place) {
	return css
		.replace(/(?:\bmofubot-widget|:host)?::part\(\s*([\w-]+(?:\s+[\w-]+)*)\s*\)/g, (_, names: string) =>
			names
				.split(/\s+/)
				.map((name) => {
					const selector = part(name);
					if (!selector) throw new Error(`没有叫“${name}”的部位`);
					return selector;
				})
				.join(""),
		)
		.replace(/(^|[\s,{}])mofubot-widget(?=\s*[,{])/g, "$1:host");
}

/** Tailwind 已经在这里了，照着它的文档引用一次也不算错 */
const BUNDLED = /^tailwindcss(\/|$)/;

/** 主题的颜色也能当 Tailwind 的颜色用，例如 bg-surface。右边的变量名在窗口的 style.css 里 */
export const WINDOW: Place = {
	part: (name) => (PARTS.some((known) => known === name) ? `[part~="${name}"]` : undefined),
	setup: `
@custom-variant dark { :host([data-theme="dark"]) & { @slot; } }
@theme inline {
	--color-accent: var(--mb-tint);
	--color-window: var(--mb-bg);
	--color-surface: var(--mb-card);
	--color-ink: var(--mb-text);
	--color-muted: var(--mb-muted);
	--color-mine: var(--mb-mine);
}
`,
};

/** 展开 `@apply` 等 Tailwind 写法，得到能直接放进窗口的 CSS。写错时报出原因 */
export async function expand(css: string, place: Place, load: Tailwind = tailwind): Promise<string> {
	if (!css.trim()) return "";
	for (const [, id = ""] of css.replace(/\/\*[\s\S]*?\*\//g, "").matchAll(/@import\s+(?:url\(\s*)?["']?([^"'\s);]+)/g))
		if (!BUNDLED.test(id)) throw new Error(`不能用 @import 引用“${id}”，请把内容直接写进来`);
	const source = localize(css, place);
	const { compile, theme } = await load();
	try {
		const { build } = await compile(`${theme}${place.setup}${source}`, {
			loadStylesheet: async () => ({ path: "", base: "", content: "" }),
		});
		return registered(build([]));
	} catch (error) {
		const message = error instanceof Error ? error.message : String(error);
		const unknown = /unknown utility class `([^`]+)`/.exec(message)?.[1];
		throw new Error(unknown ? `没有“${unknown}”这个 Tailwind 类` : message);
	}
}

/**
 * Tailwind 的阴影、位移等靠 `@property` 给变量初值，而它在 Shadow DOM 里不起作用。
 * 它给旧浏览器准备了另一份初值，去掉外面的条件，所有浏览器都用那一份。
 */
const registered = (css: string) =>
	css.replace(/@property --tw-[\w-]+ \{[^}]*\}\s*/g, "").replace(/(@layer properties \{\s*)@supports [^{]*\{/, "$1@media all {");
