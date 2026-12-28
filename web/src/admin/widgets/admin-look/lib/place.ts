import type { Place } from "#admin/shared/lib/stylesheet.ts";
import { PARTS } from "../model/types.ts";

/** 后台的颜色也能当 Tailwind 的颜色用。右边的变量在 shared/ui/tokens.css 里，存下来的样式引用着它们，不要改名 */
export const ADMIN: Place = {
	part: (name) => (Object.hasOwn(PARTS, name) ? PARTS[name] : undefined),
	setup: `
@theme inline {
	--color-main: var(--hot);
	--color-accent: var(--accent);
	--color-page: var(--page);
	--color-card: var(--card);
	--color-ink: var(--ink);
	--color-muted: var(--mut);
}
`,
};
