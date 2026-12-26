import { type ComponentChild, render } from "preact";
import { Permissions } from "#widget/features/permissions/ui/Permissions.tsx";
import type { Confirmation } from "#widget/shared/model/confirmation.ts";
import { ConfirmCard } from "#widget/shared/ui/ConfirmCard.tsx";
import cards from "./cards.css?inline";
import css from "./style.css?inline";

/** 可以单独放进网页的卡片。样式隔离在 Shadow DOM 里，不依赖框架，也不需要连接 MofuBot */
abstract class Card extends HTMLElement {
	readonly #mount = document.createElement("div");
	#stop?: AbortController;

	constructor() {
		super();
		const style = document.createElement("style");
		style.textContent = css + cards;
		this.attachShadow({ mode: "open" }).append(style, this.#mount);
	}

	/** 可以用 JavaScript 赋值的属性 */
	protected abstract readonly properties: readonly string[];
	protected abstract view(): ComponentChild;

	connectedCallback() {
		// 框架可能在脚本加载完之前就赋了值，那时还没有这些读写方法，要重新设一次。
		for (const name of this.properties) {
			if (!Object.hasOwn(this, name)) continue;
			const value = Reflect.get(this, name);
			Reflect.deleteProperty(this, name);
			Reflect.set(this, name, value);
		}
		this.#stop = new AbortController();
		matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => this.draw(), { signal: this.#stop.signal });
		this.draw();
	}

	disconnectedCallback() {
		this.#stop?.abort();
		render(null, this.#mount);
	}

	attributeChangedCallback() {
		this.draw();
	}

	protected draw() {
		if (!this.isConnected) return;
		const theme = this.getAttribute("theme");
		const dark = theme === "dark" || (theme !== "light" && matchMedia("(prefers-color-scheme: dark)").matches);
		this.dataset.theme = dark ? "dark" : "light";
		render(this.view(), this.#mount);
	}
}

/**
 * 站长的授权页面 `<mofubot-permissions src="/mofubot/permissions">`，src 是网站自己的接口。
 * 授权改变后触发 `mofubot:granted`。
 */
export class PermissionsElement extends Card {
	static readonly observedAttributes = ["src", "theme"];
	protected readonly properties = ["src"];

	get src() {
		return this.getAttribute("src") ?? "";
	}
	set src(value: string | null) {
		if (value) this.setAttribute("src", value);
		else this.removeAttribute("src");
	}

	protected view() {
		if (!this.src) return null;
		const changed = (detail: unknown) => this.dispatchEvent(new CustomEvent("mofubot:granted", { detail, bubbles: true }));
		return <Permissions src={this.src} changed={changed} />;
	}
}

export type DecideHandler = (approve: boolean, id: string) => Promise<unknown> | unknown;

/** 卡片下面的话，没有时显示按钮 */
const RESULT = { approved: "已经同意", rejected: "没有同意", expired: "已经过期" } as const;
type Result = keyof typeof RESULT;
const isResult = (value: string | null): value is Result => value !== null && Object.hasOwn(RESULT, value);

/**
 * 请本人确认的卡片 `<mofubot-confirm>`，用在网站的聊天室、通知等地方。
 *
 * `confirmation` 是网站返回给 MofuBot 的那一份，也可以写成 JSON 放在同名属性里；`decide` 处理他的决定，应直接请求
 * 网站自己的接口。`state` 是已有的结果，`note` 是代替按钮的话，例如给旁观的人看的“等小明确认”。
 */
export class ConfirmElement extends Card {
	static readonly observedAttributes = ["confirmation", "state", "note", "theme"];
	protected readonly properties = ["confirmation", "decide"];
	#confirmation: Confirmation | null = null;
	#decide: DecideHandler | null = null;
	#sending = false;
	#error = "";
	/** 在这张卡片上做出的决定，换成另一件事时清空 */
	#result?: Result;
	#expiry?: ReturnType<typeof setTimeout>;

	get confirmation(): Confirmation | null {
		if (this.#confirmation) return this.#confirmation;
		try {
			return JSON.parse(this.getAttribute("confirmation") ?? "null");
		} catch {
			return null;
		}
	}
	set confirmation(value: Confirmation | string | null) {
		if (typeof value === "string") {
			this.#confirmation = null;
			this.setAttribute("confirmation", value);
			return;
		}
		if (value?.id !== this.#confirmation?.id) {
			this.#error = "";
			this.#result = undefined;
		}
		this.#confirmation = value ?? null;
		this.draw();
	}
	get decide() {
		return this.#decide;
	}
	set decide(value: DecideHandler | null) {
		this.#decide = value ?? null;
	}

	disconnectedCallback() {
		clearTimeout(this.#expiry);
		super.disconnectedCallback();
	}

	async #choose(value: Confirmation, approve: boolean) {
		this.#sending = true;
		this.#error = "";
		this.draw();
		try {
			if (!this.#decide) throw new Error("网站没有接入确认操作");
			await this.#decide(approve, value.id);
			this.#result = approve ? "approved" : "rejected";
			this.dispatchEvent(new CustomEvent("mofubot:decided", { detail: { id: value.id, approve }, bubbles: true }));
		} catch (error) {
			this.#error = error instanceof Error ? error.message : String(error);
		}
		this.#sending = false;
		this.draw();
	}

	protected view() {
		clearTimeout(this.#expiry);
		const value = this.confirmation;
		if (!value) return null;
		const left = Date.parse(value.expires_at) - Date.now();
		const state = this.getAttribute("state");
		const result = isResult(state) ? state : (this.#result ?? (left <= 0 && !this.#sending ? "expired" : undefined));
		// 到时间后按钮要收起来，太久的不用等
		if (!result && left < 2 ** 31) this.#expiry = setTimeout(() => this.draw(), Math.max(left, 0) + 100);
		return (
			<ConfirmCard
				key={value.id}
				value={value}
				sending={this.#sending}
				error={this.#error}
				note={result ? RESULT[result] : this.getAttribute("note")}
				decide={(approve) => void this.#choose(value, approve)}
			/>
		);
	}
}
