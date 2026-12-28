const RADIUS = /((?:^|[;{\s])border-(?:(?:top|bottom|start|end)-(?:left|right|start|end)-)?radius:)([^;}]+)/g;
/** 大于它的是胶囊和圆，缩放之后还得是圆的 */
const PILL = 200;

/**
 * 把构建好的样式里的圆角都乘上 `--round`，后台的“外观”才能一起调。
 *
 * 圆角写在几百处 Tailwind 的类里，逐个改成变量容易漏，以后新写的也会漏，所以在这里统一换。
 * 4px 以下的是线条的端头，不换；数值写成 0 的本来就是直角。
 */
export const rounded = (css: string) =>
	css.replace(
		RADIUS,
		(_, name: string, value: string) =>
			name +
			value.replace(/(?<![\w.-])(\d*\.?\d+)px|var\(--radius-[\w-]+\)/g, (length, px?: string) =>
				px !== undefined && (Number(px) < 4 || Number(px) > PILL) ? length : `calc(${length} * var(--round))`,
			),
	);
