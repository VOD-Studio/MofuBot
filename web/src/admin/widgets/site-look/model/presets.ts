import { DEFAULT, type Palette, type Theme } from "#common/theme.ts";

export interface Preset {
	label: string;
	color: string;
	/** 没写的用默认的 */
	theme: Partial<Theme>;
}

const palette = (background: string, surface: string, text: string, muted: string, mine: string): Palette => ({
	background,
	surface,
	text,
	muted,
	mine,
});

/** 几套现成的风格，选了之后每一项都还能改 */
export const PRESETS: Record<string, Preset> = {
	mofu: { label: "莫芙", color: "#ff9dbb", theme: {} },
	aurora: { label: "极光", color: "#7cc6ff", theme: { pattern: "glow", radius: 28 } },
	clean: {
		label: "清爽",
		color: "#3b82f6",
		theme: {
			exact: true,
			light: palette("#f4f6fa", "#ffffff", "#1f2937", "#5f6b7a", "#dbeafe"),
			dark: palette("#111827", "#1f2937", "#f3f4f6", "#9ca3af", "#1e3a8a"),
			radius: 20,
			round: 60,
			pattern: "plain",
			bubble: "round",
			surface: "flat",
			icons: "line",
			motion: "calm",
		},
	},
	paper: {
		label: "纸页",
		color: "#b4532a",
		theme: {
			exact: true,
			light: palette("#faf5ea", "#fffdf7", "#3a2e22", "#75654f", "#f0e2c8"),
			dark: palette("#241d17", "#30271f", "#efe6d8", "#b5a48d", "#4a3826"),
			font: "serif",
			radius: 14,
			round: 40,
			pattern: "plain",
			bubble: "round",
			surface: "line",
			icons: "line",
			motion: "calm",
		},
	},
	square: {
		label: "方格",
		color: "#16a34a",
		theme: {
			exact: true,
			light: palette("#ffffff", "#ffffff", "#111111", "#5c5c5c", "#ecfdf3"),
			dark: palette("#0c0c0c", "#151515", "#f2f2f2", "#a0a0a0", "#12301e"),
			font: "mono",
			radius: 0,
			round: 0,
			pattern: "grid",
			bubble: "round",
			surface: "line",
			icons: "line",
			motion: "off",
		},
	},
};

/** 选一套风格，站长写的 CSS 留着 */
export const applied = <T extends Theme>(theme: T, preset: Preset): T => ({
	...theme,
	...DEFAULT,
	...preset.theme,
	style: theme.style,
});
