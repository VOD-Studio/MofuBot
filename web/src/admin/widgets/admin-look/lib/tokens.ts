import { contrast } from "#common/theme.ts";
import { type Colors, DEFAULT, type Options } from "../model/types.ts";

const PLUM = "#43355f";
/** shared/ui/tokens.css 里的默认颜色，浅色在前。只改一边时另一边要照原样写出来 */
export const BUILT_IN: { [K in keyof Colors]: [string, string] } = {
	page: ["#c3e2ff", "#1d1929"],
	card: ["#ffffff", "#2a2438"],
	ink: ["#43355f", "#f3edfb"],
	mut: ["#6c5f8a", "#c4b9d9"],
};

const FONTS: Record<Exclude<Options["font"], "cute">, string> = {
	system: "var(--han)",
	serif: 'ui-serif, Georgia, "Songti SC", "Noto Serif SC", "Source Han Serif SC", SimSun, serif',
	mono: "ui-monospace, SFMono-Regular, Menlo, Consolas, var(--han)",
};

const LINE_ICONS =
	'svg.sticker-img[stroke] [stroke="none"]{display:none}' +
	"svg.sticker-img[stroke],svg.sticker-img[stroke] *{fill:none;stroke:currentColor;stroke-width:4;opacity:1;filter:none}";
const STILL =
	"*,::before,::after{animation-duration:.01ms!important;transition-duration:.01ms!important;transition-delay:0s!important}" +
	// 转圈表示正在进行，停住会被当成卡死
	".spinner{animation-duration:2s!important}";

/** 主色在这一套底色上做文字和细线够不够清楚，不够时往文字的颜色靠 */
const readable = (main: string, card: string, ink: string) =>
	contrast(main, card) >= 3 ? main : `color-mix(in srgb, ${main} 55%, ${ink})`;

/**
 * 把选项写成盖在 tokens.css 上的 CSS，没改过的不写。
 *
 * 后台的样式表比它晚加载，所以选择器要写得比 `:root` 重一点；插件的应用按 data-tone 换的底色比它更重，仍然有效。
 */
export function written(options: Partial<Options>): string {
	const o = { ...DEFAULT, ...options };
	const vars: Record<string, string> = {};
	const pick = (name: keyof Colors): [string, string] => [o.light[name] || BUILT_IN[name][0], o.dark[name] || BUILT_IN[name][1]];
	for (const name of ["page", "card", "ink", "mut"] as const)
		if (o.light[name] || o.dark[name]) vars[name] = `light-dark(${pick(name).join(", ")})`;
	const [card, ink] = [pick("card"), pick("ink")];
	if (vars.card || vars.ink) {
		// 由底色和文字推算的几档灰
		const mix = (light: number, dark = light) => {
			const at = (share: number) => `color-mix(in srgb, var(--ink) ${share}%, var(--card))`;
			return light === dark ? at(light) : `light-dark(${at(light)}, ${at(dark)})`;
		};
		vars.paper = mix(0, 9);
		vars.off = mix(5);
		vars["off-deep"] = mix(15);
		vars["off-switch"] = mix(28);
		vars.thumb = mix(0, 15);
	}
	if (o.main) {
		const dark = contrast("#ffffff", o.main) > contrast(PLUM, o.main);
		vars.hot = o.main;
		vars["hot-edge"] = `color-mix(in srgb, ${o.main} 80%, #000)`;
		vars.sun = o.main;
		vars.plum = dark ? "#fff" : PLUM;
		vars.cool = `color-mix(in srgb, ${o.main} 16%, var(--card))`;
		vars["cool-edge"] = `color-mix(in srgb, ${o.main} 34%, var(--card))`;
		vars.accent = `light-dark(${readable(o.main, card[0], ink[0])}, ${readable(o.main, card[1], ink[1])})`;
		vars["tape-a"] = `color-mix(in srgb, ${o.main} 60%, #fff)`;
		vars["tape-b"] = `color-mix(in srgb, ${o.main} 35%, #fff)`;
	}
	if (o.tone !== DEFAULT.tone) vars.tone = `${o.tone}%`;
	if (o.font !== "cute") {
		vars.sans = FONTS[o.font];
		vars.cute = FONTS[o.font];
	}
	if (o.round !== DEFAULT.round) vars.round = String(o.round / 100);
	if (o.pattern === "plain") vars.check = "transparent";
	if (o.surface === "flat") {
		vars.press = "0px";
		vars.shade = "transparent";
	}
	if (o.motion !== "lively") {
		vars.spring = "var(--out)";
		vars.slide = "var(--out)";
		vars.play = "0";
	}
	const body = Object.entries(vars).map(([name, value]) => `--${name}:${value}`);
	// 页面开头写死了一个底色，换了颜色时要一起换，否则滚过头会露出来
	if (vars.page) body.push("background-color:var(--page)");
	return [
		body.length > 0 ? `html:root{${body.join(";")}}` : "",
		o.icons === "line" ? LINE_ICONS : "",
		o.motion === "off" ? STILL : "",
	].join("");
}
