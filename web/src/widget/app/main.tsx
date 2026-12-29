import type { IdentitySource } from "#widget/features/chat/api/client.ts";
import { APP_TAG, MofuBotAppElement } from "./app-element.tsx";
import {
	type ConfirmHandler,
	MofuBotElement,
	type NavigateHandler,
	type OpenAppOptions,
	type ResolvedAppInfo,
	TAG,
} from "./element.tsx";

/** 用一行脚本接入时，网站页面通过它操作聊天窗口与插件应用 */
export interface MofuBotWidget {
	/** 提供当前用户的身份令牌，访客返回空值 */
	identity(source: IdentitySource): void;
	/** 用户登录或退出后调用，重新读取身份并清空窗口 */
	refresh(): void;
	/** 处理用户对操作的确认，应直接请求网站自己的接口 */
	confirm(handler: ConfirmHandler): void;
	/** 实现一项页面功能，名称与网站登记的一致。返回取消函数 */
	on(name: string, handler: (args: never) => unknown): () => void;
	/** 点击站内链接时使用网站的路由，返回 true 表示已处理 */
	navigate(handler: NavigateHandler): void;
	theme(value: "light" | "dark" | "auto"): void;
	open(): void;
	close(): void;
	/** 打开窗口并发送一条消息 */
	send(text: string): void;
	/** 在统一弹出层（或新标签）中打开插件应用，传入路径或本站 #mofubot-app= 链接 */
	openApp(path: string, options?: OpenAppOptions): Promise<void>;
	/** 关闭正在展示的插件应用弹出层 */
	closeApp(): void;
	/** 查询插件应用的公开展示信息（标题、说明、图标、可见范围） */
	appInfo(path: string): Promise<ResolvedAppInfo | null>;
	/** 窗口是否可用，未配置模型或已停用时为 false */
	readonly ready: boolean;
}

const script = document.currentScript as HTMLScriptElement | null;
if (script?.src) MofuBotElement.defaultEndpoint = new URL(".", script.src).href;
if (!customElements.get(TAG)) customElements.define(TAG, MofuBotElement);
if (!customElements.get(APP_TAG)) customElements.define(APP_TAG, MofuBotAppElement);

/** 脚本带有 data-site 时自动放一个悬浮窗口，并提供 window.MofuBot */
function start(source: HTMLScriptElement, site: string) {
	const element = document.createElement(TAG) as MofuBotElement;
	element.site = site;
	element.endpoint = new URL(".", source.src).href;
	element.theme = (source.dataset.theme as "light" | "dark") ?? null;
	element.launcher = source.dataset.launcher === "none" ? "none" : null;
	const bot: MofuBotWidget = {
		identity(value) {
			// 先清空，标签才会按换了身份处理
			element.identity = null;
			element.identity = value;
		},
		refresh: () => element.refresh(),
		confirm(handler) {
			element.confirm = handler;
		},
		on: (name, handler) => element.on(name, handler),
		navigate(handler) {
			element.navigate = handler;
		},
		theme(value) {
			element.theme = value;
		},
		open: () => element.open(),
		close: () => element.close(),
		send: (text) => element.send(text),
		openApp: (path, options) => element.openApp(path, options),
		closeApp: () => element.closeApp(),
		appInfo: (path) => element.appInfo(path),
		get ready() {
			return element.ready;
		},
	};
	element.addEventListener("mofubot:available", () => dispatchEvent(new CustomEvent("mofubot:available", { detail: bot })));
	Object.assign(window, { MofuBot: bot });
	dispatchEvent(new CustomEvent("mofubot:ready", { detail: bot }));
	document.body.append(element);
}

if (script?.dataset.site && !("MofuBot" in window)) {
	const { site } = script.dataset;
	const run = () => start(script, site);
	if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", run, { once: true });
	else run();
}
