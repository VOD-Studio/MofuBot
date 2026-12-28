import { contrast, DEFAULT, type Palette, type Theme } from "#common/theme.ts";

const INK = "#43355f";

const FONTS: Record<Exclude<Theme["font"], "system" | "page">, string> = {
	serif: 'ui-serif, Georgia, "Songti SC", "Noto Serif SC", "Source Han Serif SC", SimSun, serif',
	round:
		'ui-rounded, "Yuanti SC", "Hiragino Maru Gothic ProN", "Arial Rounded MT Bold", "PingFang SC", "Microsoft YaHei", sans-serif',
	mono: 'ui-monospace, SFMono-Regular, Menlo, Consolas, "PingFang SC", "Microsoft YaHei", monospace',
};

const PATTERNS: Record<Exclude<Theme["pattern"], "dots">, string> = {
	plain: "none",
	grid: "linear-gradient(var(--mb-dot) 1px, transparent 1px) 0 0 / 22px 22px, linear-gradient(90deg, var(--mb-dot) 1px, transparent 1px) 0 0 / 22px 22px",
	glow: "radial-gradient(120% 70% at 0 0, var(--mb-dot), transparent), radial-gradient(90% 60% at 100% 100%, var(--mb-dot), transparent)",
};

/** 贴纸图标改成单色线条：去掉白边和颜色，只留轮廓 */
const LINE_ICONS =
	'.ico>g:first-child,.ico [stroke="none"]{display:none}' +
	".ico,.ico *{fill:none;stroke:currentColor;stroke-width:4;opacity:1;filter:none}";

const STILL =
	"*{animation-duration:.01ms!important;animation-delay:0s!important;transition-duration:.01ms!important;transition-delay:0s!important}.spinner,.dots i{animation-duration:2s!important}";

/** 深浅两套颜色里填了的几项。改了底色或气泡，跟着它们的边框、分隔也要重新推算 */
function colors({ background, surface, text, muted, mine }: Palette) {
	const vars: Record<string, string> = {};
	if (background) {
		vars.bg = background;
		vars.dot = `color-mix(in srgb, var(--mb-text) 12%, ${background})`;
	}
	if (surface) {
		vars.surface = surface;
		vars.soft = `color-mix(in srgb, var(--mb-text) 9%, ${surface})`;
	}
	if (surface || background) vars.edge = surface || background;
	if (text) vars.text = text;
	if (muted) vars.muted = muted;
	else if (text) vars.muted = `color-mix(in srgb, ${text} 68%, var(--mb-bg))`;
	if (mine) vars.mine = mine;
	return vars;
}

const rule = (selector: string, vars: Record<string, string>) => {
	const body = Object.entries(vars).map(([name, value]) => `--config-${name}:${value}`);
	return body.length > 0 ? `${selector}{${body.join(";")}}` : "";
};

/**
 * 后台的颜色和主题写成的 CSS。没有改过的项不写，由窗口的 style.css 里的默认值决定，
 * 所以没碰过主题的网站和以前一样。
 */
export function themed(color: string, theme: Partial<Theme> = {}): string {
	const t = { ...DEFAULT, ...theme };
	const vars: Record<string, string> = { accent: color };
	if (t.exact) {
		vars.tint = "var(--mb-accent)";
		vars.button = "var(--mb-accent)";
		vars["on-accent"] = contrast("#ffffff", color) > contrast(INK, color) ? "#fff" : INK;
	}
	if (t.font !== "system" && t.font !== "page") vars.font = FONTS[t.font];
	if (t.radius !== DEFAULT.radius) vars.radius = `${t.radius}px`;
	if (t.round !== DEFAULT.round) vars.round = String(t.round / 100);
	if (t.pattern !== "dots") vars.pattern = PATTERNS[t.pattern];
	if (t.bubble === "round") vars.tail = "var(--mb-bubble)";
	if (t.surface !== "shadow") {
		vars.shade = "transparent";
		vars.frame = "0px";
	}
	if (t.surface === "line") {
		vars.line = "color-mix(in srgb, var(--mb-text) 22%, transparent)";
		vars.frame = "1px";
	}
	if (t.motion !== "lively") {
		vars.spring = "var(--mb-out)";
		vars.play = "0";
	}
	return [
		rule(":host", vars),
		// 描边的样子里，窗口的边框也用线的颜色
		t.surface === "line" ? rule(":host", { edge: "color-mix(in srgb, var(--mb-text) 22%, var(--mb-bg))" }) : "",
		rule(':host(:not([data-theme="dark"]))', withLine(colors(t.light), t)),
		rule(':host([data-theme="dark"])', withLine(colors(t.dark), t)),
		t.font === "page" ? ":host{font-family:var(--mofubot-font,inherit)}" : "",
		t.icons === "line" ? LINE_ICONS : "",
		t.motion === "off" ? STILL : "",
	].join("");
}

function withLine({ edge, ...vars }: Record<string, string>, theme: Theme): Record<string, string> {
	return edge && theme.surface !== "line" ? { ...vars, edge } : vars;
}
