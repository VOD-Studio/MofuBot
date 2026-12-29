import { render } from "preact";
import { Api, type Config, type IdentitySource } from "#widget/features/chat/api/client.ts";
import { Chat, type HostHooks, unanswered } from "#widget/features/chat/model/chat.ts";
import { Widget } from "#widget/features/chat/ui/Widget.tsx";
import { parseAppLink, pickLocale } from "#widget/shared/app-link.ts";
import {
	type AppHost,
	notifyHostChange,
	type OpenAppOptions,
	type ResolvedAppInfo,
	registerHost,
	unregisterHost,
} from "./app-host.ts";
import { AppSheetController } from "./app-sheet.tsx";
import { Look } from "./look.ts";

export const TAG = "mofubot-widget";
export type { OpenAppOptions, ResolvedAppInfo };

export type ConfirmHandler = (id: string, approve: boolean) => Promise<void> | void;
/** 返回 true 表示网站已经处理了跳转 */
export type NavigateHandler = (url: string) => boolean | undefined;

const PROPERTIES = ["site", "endpoint", "theme", "launcher", "mode", "identity", "confirm", "navigate"] as const;

const WANTED = "mofubot:app";
/** 想打开的应用。去登录多半要离开这个页面，所以记在标签页里；过了十分钟再登录就不是为了它 */
const wanted = {
	keep(path: string) {
		try {
			if (path) sessionStorage.setItem(WANTED, `${Date.now()} ${path}`);
			else sessionStorage.removeItem(WANTED);
		} catch {
			// 浏览器禁用存储时要自己再打开一次
		}
	},
	path() {
		try {
			const raw = sessionStorage.getItem(WANTED) ?? "";
			const sep = raw.indexOf(" ");
			if (sep <= 0) return;
			const at = raw.slice(0, sep);
			const path = raw.slice(sep + 1);
			return Date.now() - Number(at) < 600_000 ? path : undefined;
		} catch {
			return;
		}
	},
};

/** 一次连接。标签移除或换了网站后作废，迟到的结果不再生效 */
interface Session {
	api: Api;
	chat: Chat;
	config?: Config;
	stop: AbortController;
}

/**
 * 聊天窗口标签 `<mofubot-widget site="…">`。放进页面后连接，移除后断开；在页面里挪动位置不会断开。
 *
 * 样式表里用 `:host([mode="inline"])` 区分嵌在页面里的窗口，解析后的明暗写在 `data-theme`。
 */
export class MofuBotElement extends HTMLElement {
	static readonly observedAttributes = ["site", "endpoint", "theme", "launcher", "mode"];
	/** 没有写 endpoint 时使用脚本所在的地址 */
	static defaultEndpoint = "";

	readonly #mount = document.createElement("div");
	readonly #look: Look;
	readonly #hooks: HostHooks;
	readonly #appHost: AppHost;
	readonly #sheet: AppSheetController;
	#identity: IdentitySource | null = null;
	#navigate: NavigateHandler | null = null;
	#session?: Session;
	/** 当前连接的地址和网站，没有连接时为空 */
	#target = "";
	#opened = false;
	#queued = "";
	#queuedApp?: { path: string; options?: OpenAppOptions };
	#sessionWaiters: Array<(session: Session | null) => void> = [];
	#authRev = 0;
	#locked = false;

	constructor() {
		super();
		this.#hooks = {
			functions: new Map(),
			openApp: (path, options) => this.openApp(path, options),
		};
		this.#appHost = {
			openApp: (path, options) => this.openApp(path, options),
			closeApp: () => this.closeApp(),
			appUrl: (path, options) => {
				if (!this.#session) throw new Error("MofuBot 尚未连接");
				return this.#session.api.app(path, {
					embed: options?.embed,
					theme: options?.embed ? this.#resolvedTheme() : undefined,
				});
			},
			appInfo: (path) => this.appInfo(path),
			signedIn: () => (this.#session ? this.#session.api.signedIn().catch(() => false) : Promise.resolve(false)),
			theme: () => this.#resolvedTheme(),
			revision: () => this.#authRev,
			remember: (path) => wanted.keep(path),
		};
		this.#sheet = new AppSheetController(this.#appHost);
		const root = this.attachShadow({ mode: "open" });
		this.#look = new Look(root);
		root.append(this.#mount);
	}

	connectedCallback() {
		// 框架可能在脚本加载完之前就给标签设了属性，那时还没有这些读写方法，要重新设一次。
		for (const name of PROPERTIES) {
			if (!Object.hasOwn(this, name)) continue;
			const value = this[name];
			delete this[name];
			Object.assign(this, { [name]: value });
		}
		this.#sync();
	}

	disconnectedCallback() {
		this.#sync();
	}

	attributeChangedCallback(name: string) {
		if (name === "site" || name === "endpoint") this.#sync();
		else if (name === "theme") this.#applyTheme();
		else this.#draw();
	}

	/** 站点 ID */
	get site() {
		return this.getAttribute("site") ?? "";
	}
	set site(value: string | null) {
		this.#attribute("site", value);
	}
	/** MofuBot 的地址，默认与脚本相同 */
	get endpoint() {
		return this.getAttribute("endpoint") ?? "";
	}
	set endpoint(value: string | null) {
		this.#attribute("endpoint", value);
	}
	get theme(): "light" | "dark" | "auto" {
		const value = this.getAttribute("theme");
		return value === "light" || value === "dark" ? value : "auto";
	}
	set theme(value: "light" | "dark" | "auto" | null) {
		this.#attribute("theme", value);
	}
	/** 为 none 时不显示按钮，由网站调用 open() */
	get launcher(): "auto" | "none" {
		return this.getAttribute("launcher") === "none" ? "none" : "auto";
	}
	set launcher(value: "auto" | "none" | null) {
		this.#attribute("launcher", value);
	}
	/** floating 悬浮在页面角落，inline 占据标签所在的位置并一直展开 */
	get mode(): "floating" | "inline" {
		return this.getAttribute("mode") === "inline" ? "inline" : "floating";
	}
	set mode(value: "floating" | "inline" | null) {
		this.#attribute("mode", value);
	}

	/** 提供当前用户的身份令牌，访客返回空值。换人登录后要调用 refresh() */
	get identity() {
		return this.#identity;
	}
	set identity(value: IdentitySource | null) {
		// 框架每次渲染都可能传来新的函数，只换函数时不重新请求。
		const changed = Boolean(value) !== Boolean(this.#identity);
		this.#identity = value ?? null;
		if (!changed || !this.#session) return;
		const { api, chat, config } = this.#session;
		api.forget();
		this.#authRev++;
		notifyHostChange(this.#appHost);
		// SPA 页面常在 connect 之后、config 返回之前才接上 identity，先恢复待打开的应用再等聊天窗口配置。
		void this.#enter();
		if (!config) return;
		// 服务端渲染的页面往往在窗口出现之后才接上身份，这时补上登录用户上次的对话。
		if (value && !chat.state.conversationId && !chat.state.busy) void this.#restore(this.#session);
		void chat.checkNotices();
	}
	/** 处理用户对操作的确认，应直接请求网站自己的接口 */
	get confirm() {
		return this.#hooks.confirm ?? null;
	}
	set confirm(value: ConfirmHandler | null) {
		this.#hooks.confirm = value ?? undefined;
	}
	/** 点击站内链接时使用网站的路由 */
	get navigate() {
		return this.#navigate;
	}
	set navigate(value: NavigateHandler | null) {
		this.#navigate = value ?? null;
		this.#draw();
	}

	/** 窗口是否可用，未配置模型或已停用时为 false */
	get ready() {
		return Boolean(this.#session?.config);
	}

	/** 实现一项页面功能，名称与网站登记的一致。返回取消函数 */
	on(name: string, handler: (args: never) => unknown): () => void {
		const { functions } = this.#hooks;
		functions.set(name, handler);
		return () => {
			if (functions.get(name) === handler) functions.delete(name);
		};
	}

	/** 用户登录或退出后调用，重新读取身份并清空窗口 */
	refresh() {
		if (!this.#session) return;
		const { api, chat, config } = this.#session;
		api.forget();
		chat.reset();
		this.#authRev++;
		this.#sheet.close();
		notifyHostChange(this.#appHost);
		if (config) void chat.checkNotices();
		void this.#enter();
	}

	open() {
		this.#setOpen(true);
	}

	close() {
		this.#setOpen(false);
	}

	/** 在顶层统一弹出层（或新标签）中打开插件 Mini-App，独立于悬浮挂件是否显示 */
	async openApp(pathOrUrl: string, options?: OpenAppOptions) {
		const path = parseAppLink(pathOrUrl);
		if (!path) return;
		if (!this.#session) {
			this.#queuedApp = { path, options };
			return;
		}
		await this.#sheet.open(path, options);
	}

	/** 关闭正在展示的 Mini-App 弹出层 */
	closeApp() {
		this.#sheet.close();
	}

	/** 查询插件应用的公开展示信息（标题、说明、图标、可见范围），供宿主自定义卡片或 <mofubot-app> 使用 */
	async appInfo(pathOrUrl: string): Promise<ResolvedAppInfo | null> {
		const path = parseAppLink(pathOrUrl);
		if (!path) return null;
		const session = this.#session ?? (await this.#waitSession());
		if (!session) return null;
		const raw = await session.api.appInfo(path);
		if (!raw) return null;
		const icon = raw.icon || "plugin";
		return {
			plugin: raw.plugin,
			id: raw.id,
			name: raw.name,
			title: pickLocale(raw.title || raw.name, raw.locales),
			description: pickLocale(raw.description ?? "", raw.descriptions),
			icon,
			iconUrl: session.api.icon(icon),
			audience: raw.audience,
			view: raw.view,
		};
	}

	/** 打开窗口并发送一条消息，还没准备好时等准备好再发 */
	send(text: string) {
		if (!this.#session?.config) {
			this.#queued = text;
			return;
		}
		this.#setOpen(true);
		void this.#session.chat.send(text);
	}

	#attribute(name: string, value: string | null | undefined) {
		if (value === null || value === undefined) this.removeAttribute(name);
		else this.setAttribute(name, value);
	}

	#resolveSessionWaiters(session: Session | null) {
		if (this.#sessionWaiters.length === 0) return;
		const waiters = this.#sessionWaiters;
		this.#sessionWaiters = [];
		for (const resolve of waiters) resolve(session);
	}

	#waitSession(): Promise<Session | null> {
		if (this.#session) return Promise.resolve(this.#session);
		if (!this.isConnected && !this.site) return Promise.resolve(null);
		return new Promise((resolve) => {
			const done = (session: Session | null) => {
				clearTimeout(timer);
				resolve(session);
			};
			const timer = setTimeout(() => {
				const idx = this.#sessionWaiters.indexOf(done);
				if (idx >= 0) this.#sessionWaiters.splice(idx, 1);
				resolve(this.#session ?? null);
			}, 5000);
			this.#sessionWaiters.push(done);
		});
	}

	/** 等同一批改动都完成后再看要不要重新连接，因此挪动标签、连续改几个属性都不会多连一次 */
	#sync() {
		queueMicrotask(() => {
			const { site } = this;
			const base = this.endpoint ? new URL(this.endpoint, document.baseURI).href : MofuBotElement.defaultEndpoint;
			const endpoint = base.replace(/\/$/, "");
			const target = this.isConnected && site && endpoint ? `${endpoint} ${site}` : "";
			if (target === this.#target) {
				if (!target) this.#resolveSessionWaiters(null);
				return;
			}
			this.#disconnect();
			this.#target = target;
			if (site && target) this.#connect(endpoint, site).catch((error) => console.warn("[MofuBot]", error));
			else this.#resolveSessionWaiters(null);
		});
	}

	#disconnect() {
		this.#resolveSessionWaiters(null);
		unregisterHost(this.#appHost);
		this.#sheet.dispose();
		this.#session?.stop.abort();
		this.#session?.chat.dispose();
		this.#session = undefined;
		this.#opened = false;
		render(null, this.#mount);
	}

	async #connect(endpoint: string, site: string) {
		const api = new Api(endpoint, site);
		api.setIdentity(() => this.#identity?.());
		const stop = new AbortController();
		const session: Session = { api, stop, chat: new Chat(api, this.#hooks, site, () => this.#draw()) };
		this.#session = session;
		this.#authRev++;
		this.#resolveSessionWaiters(session);
		matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => this.#applyTheme(), { signal: stop.signal });
		this.#applyTheme();
		registerHost(this.#appHost);

		// 全局拦截本站的 #mofubot-app= 链接，普通站点无需额外代码即可在顶层弹出 Mini-App
		document.addEventListener("click", (event) => this.#onDocumentClick(event), { signal: stop.signal });
		addEventListener("hashchange", () => void this.#enter(), { signal: stop.signal });
		if (this.#queuedApp) {
			const next = this.#queuedApp;
			this.#queuedApp = undefined;
			void this.openApp(next.path, next.options);
		}
		void this.#enter();

		const config = await api.json<Config>("GET", "/config");
		if (stop.signal.aborted || !config.ready) return;
		session.config = config;
		this.#look.set(config.widget.color, config.widget.theme);
		await this.#restore(session);
		if (stop.signal.aborted) return;
		this.dispatchEvent(new CustomEvent("mofubot:available"));
		if (this.#queued) {
			const text = this.#queued;
			this.#queued = "";
			this.send(text);
		}
		void session.chat.checkNotices();
	}

	#onDocumentClick(event: MouseEvent) {
		if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
		const anchor = event
			.composedPath()
			.find((node): node is HTMLAnchorElement => node instanceof HTMLAnchorElement && Boolean(node.getAttribute("href")));
		if (!anchor) return;
		if (anchor.hasAttribute("download") || (anchor.target && anchor.target !== "_self")) return;
		const path = parseAppLink(anchor.href);
		if (!path) return;
		event.preventDefault();
		const label = anchor.dataset.title?.trim() || anchor.getAttribute("title")?.trim() || "";
		void this.openApp(path, label ? { title: label } : undefined);
	}

	/** 从应用回来登录，或点了指向应用的链接：登录过就带着身份打开，没有登录就先说一声 */
	async #enter() {
		const session = this.#session;
		const rawHashPath = new URLSearchParams(location.hash.slice(1)).get("mofubot-app");
		const path = rawHashPath ? parseAppLink(rawHashPath) : null;
		if (path) {
			wanted.keep(path);
			history.replaceState(history.state, "", location.pathname + location.search);
		}
		if (!session || !wanted.path()) return;
		const signedIn = await session.api.signedIn().catch(() => false);
		const to = wanted.path();
		if (session !== this.#session || !to) return;
		if (signedIn) {
			wanted.keep("");
			void this.openApp(to);
			return;
		}
		// 登录前后会换几次页面，只在带着地址进来的那一次说
		if (!path) return;
		void this.#sheet.open(to);
	}

	/** 恢复上次的对话。回答途中跳转页面时，自动展开并继续显示 */
	async #restore(session: Session) {
		const answering = await session.chat.restore();
		if (session !== this.#session) return;
		if (answering) this.#opened = true;
		this.#draw();
	}

	#setOpen(value: boolean) {
		// 嵌在页面里的窗口一直展开
		if (this.mode === "inline") return;
		this.#opened = value;
		this.#draw();
		if (value) void this.#session?.chat.openUnread().catch(() => undefined);
		this.dispatchEvent(new CustomEvent("mofubot:toggle", { detail: value, bubbles: true }));
	}

	#resolvedTheme(): "light" | "dark" {
		const dark = matchMedia("(prefers-color-scheme: dark)").matches;
		return this.theme === "auto" ? (dark ? "dark" : "light") : this.theme;
	}

	#applyTheme() {
		this.dataset.theme = this.#resolvedTheme();
		this.#sheet.syncTheme();
		notifyHostChange(this.#appHost);
		// 确认卡片自成一块，要重新显示才跟着换
		this.#draw();
	}

	#draw() {
		if (!this.#session?.config) return;
		const inline = this.mode === "inline";
		// 要在卡片出现之前停用
		this.#look.pause(this.#session.chat.state.messages.some((m) => unanswered(m).length > 0));
		render(
			<Widget
				config={this.#session.config}
				chat={this.#session.chat}
				open={inline || this.#opened}
				inline={inline}
				launcher={!inline && this.launcher !== "none"}
				setOpen={(value) => this.#setOpen(value)}
				navigate={this.#navigate ?? undefined}
				locked={this.#locked}
			/>,
			this.#mount,
		);
	}
}
