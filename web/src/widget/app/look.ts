import type { Theme } from "#common/theme.ts";
import { themed } from "#widget/shared/themed.ts";
import css from "./style.css?inline";

/** Shadow DOM 里的样式，依次是自带的、主题和后台里写的 CSS */
export class Look {
	readonly #theme = document.createElement("style");
	readonly #own = document.createElement("style");

	constructor(root: ShadowRoot) {
		const base = document.createElement("style");
		base.textContent = `@layer mofubot{${css}}`;
		// 确认卡片只取前两份，见 Sealed.tsx
		this.#own.dataset.own = "";
		root.append(base, this.#theme, this.#own);
	}

	set(color: string, theme?: Partial<Theme>) {
		this.#theme.textContent = `@layer mofubot{${themed(color, theme)}}`;
		this.#own.textContent = theme?.style ?? "";
	}
}
