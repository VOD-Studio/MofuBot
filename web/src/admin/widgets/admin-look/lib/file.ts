import { CHOICES, type Colors, DEFAULT, type Options } from "../model/types.ts";

const HEX = /^#[0-9a-f]{6}$/i;

export const write = (options: Options, css: string) => JSON.stringify({ mofubot_admin_theme: 1, options, css }, null, 2);

/** 只取认识的选项，不对的用默认值。服务端保存的和别人给的文件都经过这里 */
export function options(value: unknown): Options {
	const from = (value ?? {}) as Record<string, unknown>;
	const hex = (given: unknown) => (HEX.test(String(given)) ? String(given) : "");
	const colors = (given: unknown): Colors => {
		const { page, card, ink, mut } = (given ?? {}) as Record<string, unknown>;
		return { page: hex(page), card: hex(card), ink: hex(ink), mut: hex(mut) };
	};
	const choice = <K extends keyof typeof CHOICES>(name: K): Options[K] =>
		CHOICES[name].find((option) => option === from[name]) ?? DEFAULT[name];
	const share = (name: "tone" | "round") => {
		const given = from[name];
		return typeof given === "number" && given >= 0 && given <= 100 ? Math.round(given) : DEFAULT[name];
	};
	return {
		main: hex(from.main),
		tone: share("tone"),
		light: colors(from.light),
		dark: colors(from.dark),
		font: choice("font"),
		round: share("round"),
		pattern: choice("pattern"),
		surface: choice("surface"),
		icons: choice("icons"),
		motion: choice("motion"),
	};
}

export function parse(text: string): { options: Options; css: string } {
	let file: { mofubot_admin_theme?: unknown; options?: unknown; css?: unknown } | null = null;
	try {
		file = JSON.parse(text);
	} catch {
		// 和认不出的内容一样处理
	}
	if (file?.mofubot_admin_theme !== 1) throw new Error("这不是 MofuBot 后台的主题文件");
	return { options: options(file.options), css: typeof file.css === "string" ? file.css : "" };
}
