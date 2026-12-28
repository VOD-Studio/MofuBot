export interface Colors {
	/** 都是 #rrggbb，空字符串用默认的 */
	page: string;
	card: string;
	ink: string;
	mut: string;
}

/** 后台外观里的选项 */
export interface Options {
	/** 主色：按钮、选中的一项和聚焦的线。空字符串用默认的粉和黄 */
	main: string;
	/** 六种色块有多浓，百分比 */
	tone: number;
	light: Colors;
	dark: Colors;
	font: "cute" | "system" | "serif" | "mono";
	/** 圆角的倍数，百分比 */
	round: number;
	pattern: "check" | "plain";
	surface: "raised" | "flat";
	icons: "sticker" | "line";
	motion: "lively" | "calm" | "off";
}

const auto: Colors = { page: "", card: "", ink: "", mut: "" };
export const DEFAULT: Options = {
	main: "",
	tone: 100,
	light: auto,
	dark: auto,
	font: "cute",
	round: 100,
	pattern: "check",
	surface: "raised",
	icons: "sticker",
	motion: "lively",
};

/** 数据的地址 */
export const LOOK = "look";
/** 服务端保存的。base 由 options 写成，style 由 css 展开，服务端只检查这两份 */
export interface AdminLook {
	options: Partial<Options>;
	css: string;
	base: string;
	style: string;
}

export const CHOICES: { [K in "font" | "pattern" | "surface" | "icons" | "motion"]: Options[K][] } = {
	font: ["cute", "system", "serif", "mono"],
	pattern: ["check", "plain"],
	surface: ["raised", "flat"],
	icons: ["sticker", "line"],
	motion: ["lively", "calm", "off"],
};

/**
 * 后台里可以单独改样式的部位，写 `::part(名称)`，保存时换成右边的选择器。
 *
 * 名称写进了文档，存下来的样式里是右边的选择器，两边都只加不改。
 */
export const PARTS: Record<string, string> = {
	nav: '[data-part="nav"]',
	page: '[data-part="page"]',
	title: '[data-part="title"]',
	tabs: '[data-part="tabs"]',
	card: '[data-part="card"]',
	segment: '[data-part="segment"]',
	field: ".field",
	button: '[data-slot="button"]',
	"button-primary": '[data-slot="button"][data-variant="default"]',
	dialog: ':is([data-slot="dialog-content"], [data-slot="alert-dialog-content"], [data-slot="sheet-content"])',
};
