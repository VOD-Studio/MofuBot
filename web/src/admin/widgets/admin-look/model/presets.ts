import type { Colors, Options } from "./types.ts";

export interface Preset {
	label: string;
	/** 没写的用默认的 */
	options: Partial<Options>;
}

const colors = (page: string, card: string, ink: string, mut: string): Colors => ({ page, card, ink, mut });

/** 和聊天窗口的几套风格对应，两边可以选成一套 */
export const PRESETS: Record<string, Preset> = {
	mofu: { label: "莫芙", options: {} },
	clean: {
		label: "清爽",
		options: {
			main: "#3b82f6",
			tone: 45,
			light: colors("#eef1f6", "#ffffff", "#1f2937", "#5f6b7a"),
			dark: colors("#0b1120", "#1f2937", "#f3f4f6", "#9ca3af"),
			font: "system",
			round: 60,
			pattern: "plain",
			surface: "flat",
			motion: "calm",
		},
	},
	paper: {
		label: "纸页",
		options: {
			main: "#b4532a",
			tone: 50,
			light: colors("#f0e8d8", "#fffdf7", "#3a2e22", "#75654f"),
			dark: colors("#1c1611", "#30271f", "#efe6d8", "#b5a48d"),
			font: "serif",
			round: 40,
			pattern: "plain",
			surface: "flat",
			icons: "line",
			motion: "calm",
		},
	},
	square: {
		label: "方格",
		options: {
			main: "#16a34a",
			tone: 30,
			light: colors("#f1f1f1", "#ffffff", "#111111", "#5c5c5c"),
			dark: colors("#0c0c0c", "#1a1a1a", "#f2f2f2", "#a0a0a0"),
			font: "mono",
			round: 0,
			surface: "flat",
			icons: "line",
			motion: "off",
		},
	},
};
