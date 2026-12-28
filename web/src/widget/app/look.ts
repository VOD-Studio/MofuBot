import type { Theme } from "#common/theme.ts";
import { themed } from "#widget/shared/themed.ts";
import css from "./style.css?inline";

/** Shadow DOM 里的样式，依次是自带的、主题和后台里写的 CSS */
export class Look {
	readonly #theme = document.createElement("style");
	readonly #own = document.createElement("style");
	#css = "";
	#paused = false;

	constructor(root: ShadowRoot) {
		const base = document.createElement("style");
		base.textContent = `@layer mofubot{${css}}`;
		// 确认卡片只取前两份，见 Sealed.tsx
		this.#own.dataset.own = "";
		root.append(base, this.#theme, this.#own);
	}

	set(color: string, theme?: Partial<Theme>) {
		this.#theme.textContent = `@layer mofubot{${themed(color, theme)}}`;
		this.#css = theme?.style ?? "";
		this.#apply();
	}

	/**
	 * 有操作等着确认时，先停用后台里写的 CSS。
	 *
	 * 确认卡片里面它选不中，但它能藏起整张卡片，或在上面盖一层别的字。主题可以从别处导入，所以这时只留颜色、圆角和字体。
	 */
	pause(value: boolean) {
		if (value === this.#paused) return;
		this.#paused = value;
		this.#apply();
	}

	#apply() {
		this.#own.textContent = this.#paused ? "" : this.#css;
	}
}
