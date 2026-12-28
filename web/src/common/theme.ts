/** 聊天窗口的主题。字段和服务端 internal/settings 的 Theme 一致，后台填写，窗口显示 */
export interface Palette {
	/** 都是 #rrggbb，空字符串由主题色推算 */
	background: string;
	surface: string;
	text: string;
	muted: string;
	mine: string;
}

export interface Theme {
	/** 主题色原样使用，不调到浅色的范围里 */
	exact: boolean;
	light: Palette;
	dark: Palette;
	font: "system" | "page" | "serif" | "round" | "mono";
	/** 窗口的圆角，像素 */
	radius: number;
	/** 窗口里其他圆角的倍数，百分比 */
	round: number;
	pattern: "dots" | "plain" | "grid" | "glow";
	bubble: "tail" | "round";
	surface: "shadow" | "flat" | "line";
	icons: "sticker" | "line";
	motion: "lively" | "calm" | "off";
	/** 展开了 Tailwind、可以直接用的 CSS，由后台从站长写的内容得到 */
	style: string;
}

const auto: Palette = { background: "", surface: "", text: "", muted: "", mine: "" };
export const DEFAULT: Theme = {
	exact: false,
	light: auto,
	dark: auto,
	font: "system",
	radius: 34,
	round: 100,
	pattern: "dots",
	bubble: "tail",
	surface: "shadow",
	icons: "sticker",
	motion: "lively",
	style: "",
};

/**
 * 窗口里可以单独改样式的部位，网页用 `mofubot-widget::part(名称)`，后台里写 `::part(名称)`。
 *
 * 写进了文档，别人的样式引用着它们，只加不改。确认卡片有意不在里面。
 */
export const PARTS = [
	"launcher",
	"window",
	"header",
	"avatar",
	"name",
	"status",
	"icon-button",
	"menu",
	"messages",
	"bubble",
	"bubble-bot",
	"bubble-user",
	"suggestion",
	"process",
	"source",
	"picture",
	"sticker",
	"file",
	"composer",
	"input",
	"send",
	"notice",
	"list-item",
] as const;

/** 一个颜色有多亮，按 WCAG 的相对亮度，0 到 1 */
function luminance(color: string) {
	const [r = 0, g = 0, b = 0] = [1, 3, 5].map((at) => {
		const v = Number.parseInt(color.slice(at, at + 2), 16) / 255;
		return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
	});
	return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** 两个颜色的对比度，1 到 21，正文至少要 4.5 */
export function contrast(a: string, b: string) {
	const [x, y] = [luminance(a), luminance(b)];
	return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

/** 后台发给预览页的内容，见 widget/app/preview.tsx */
export interface Showing {
	color: string;
	position: "left" | "right";
	theme: Theme;
	dark: boolean;
	/** 窗口是展开的，还是只有角落的按钮 */
	open: boolean;
	name: string;
	avatar: string;
}
