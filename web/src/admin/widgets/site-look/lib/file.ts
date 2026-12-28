import type { EditableTheme } from "#admin/entities/site/model/types.ts";
import { DEFAULT, type Palette, type Theme } from "#common/theme.ts";

/** 导出的文件。版本号给以后的改动留着，现在只认 1 */
interface ThemeFile {
	mofubot_theme: 1;
	color: string;
	theme: Omit<EditableTheme, "style">;
}

const HEX = /^#[0-9a-f]{6}$/i;
const CHOICES: { [K in "font" | "pattern" | "bubble" | "surface" | "icons" | "motion"]: Theme[K][] } = {
	font: ["system", "page", "serif", "round", "mono"],
	pattern: ["dots", "plain", "grid", "glow"],
	bubble: ["tail", "round"],
	surface: ["shadow", "flat", "line"],
	icons: ["sticker", "line"],
	motion: ["lively", "calm", "off"],
};

export function write(color: string, { style: _, ...theme }: EditableTheme) {
	return JSON.stringify({ mofubot_theme: 1, color, theme } satisfies ThemeFile, null, 2);
}

/** 读取导出的文件。别人改过的也可能拿来导入，所以只取认识的项，不对的用默认值 */
export function parse(text: string): { color: string; theme: EditableTheme } {
	let file: Partial<Record<keyof ThemeFile, unknown>> | null = null;
	try {
		file = JSON.parse(text);
	} catch {
		// 和认不出的内容一样处理
	}
	if (file?.mofubot_theme !== 1 || typeof file.color !== "string" || !HEX.test(file.color))
		throw new Error("这不是 MofuBot 的主题文件");
	const from = (file.theme ?? {}) as Record<string, unknown>;
	const palette = (value: unknown): Palette => {
		const given = (value ?? {}) as Record<string, unknown>;
		const read = (name: keyof Palette) => (HEX.test(String(given[name])) ? String(given[name]) : "");
		return {
			background: read("background"),
			surface: read("surface"),
			text: read("text"),
			muted: read("muted"),
			mine: read("mine"),
		};
	};
	const choice = <K extends keyof typeof CHOICES>(name: K): Theme[K] =>
		CHOICES[name].find((option) => option === from[name]) ?? DEFAULT[name];
	const number = (name: "radius" | "round", max: number) => {
		const value = from[name];
		return typeof value === "number" && value >= 0 && value <= max ? Math.round(value) : DEFAULT[name];
	};
	return {
		color: file.color,
		theme: {
			exact: from.exact === true,
			light: palette(from.light),
			dark: palette(from.dark),
			font: choice("font"),
			radius: number("radius", 40),
			round: number("round", 130),
			pattern: choice("pattern"),
			bubble: choice("bubble"),
			surface: choice("surface"),
			icons: choice("icons"),
			motion: choice("motion"),
			css: typeof from.css === "string" ? from.css : "",
			style: "",
		},
	};
}
