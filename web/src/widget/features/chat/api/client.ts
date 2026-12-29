import type { Theme } from "#common/theme.ts";
import type { Step } from "../model/steps.ts";

export interface Persona {
	name: string;
	avatar: string;
	greeting: string;
	suggestions: string[] | null;
}

export interface Config {
	ready: boolean;
	guests_allowed: boolean;
	widget: { enabled: boolean; color: string; position: "left" | "right"; theme?: Theme };
	persona: Persona;
	/** 网站名称 */
	site: string;
	max_length: number;
	/** 一条消息最多附带的图片数，为 0 时模型看不了图 */
	pictures: number;
	/** 一条消息最多附带的文件数 */
	files?: number;
	/** 单个文件的字节上限 */
	max_file_size?: number;
}

export interface Attachment {
	name: string;
	mime: string;
	size: number;
	/** 用 Api.file 下载；本地刚发出时为空 */
	path: string;
}

export interface UploadFile {
	name: string;
	data: string;
	size?: number;
}

export interface Action {
	title: string;
	status: string;
}

export interface CardData {
	type: string;
	id: string;
	title?: string;
	summary?: string;
	action?: string;
	path?: string;
	icon?: string;
}

export interface AppInfo {
	plugin: string;
	id: string;
	name: string;
	title: string;
	locales?: Record<string, string>;
	description?: string;
	descriptions?: Record<string, string>;
	icon?: string;
	audience: "user" | "site" | "room";
	view?: string;
}

export interface Extra {
	sources?: { title: string; url: string }[];
	actions?: Action[];
	/** 回答的过程，以前的回答没有 */
	steps?: Step[];
	/** 用户发来的图片，或回答里生成的图片，用 Api.picture 读取 */
	pictures?: string[];
	/** 用户发来的文件，或回答里附带的文件，用 Api.file 下载 */
	files?: Attachment[];
	sticker?: string;
	/** 表情的作者与主页 */
	sticker_credit?: { title: string; url: string };
	/** 卡片内容（互动应用或游戏） */
	card?: CardData;
}

export interface StoredMessage {
	id: number;
	role: "user" | "assistant";
	text: string;
	data: Extra;
	created_at: string;
}

export interface Conversation {
	id: string;
	title: string;
	updated_at: string;
}

export interface Memories {
	available: boolean;
	enabled: boolean;
	/** 本人同意与聊天室共用 */
	shared: boolean;
	/** 网站有聊天室 */
	rooms: boolean;
	profile: string;
	memories: { id: string; content: string; updated_at: string }[];
}

export interface Confirmation {
	id: string;
	title: string;
	summary?: string;
	details?: { label: string; value: string }[];
	danger?: boolean;
	expires_at: string;
}

export interface Command {
	name: string;
	aliases?: string[];
	description: string;
	/** 提供它的插件，自己的命令没有 */
	source?: string;
}

/** 插件放在聊天窗口里的一项，或能打开的应用 */
export interface Entry {
	plugin: string;
	id: string;
	at: "app" | "chat.toolbar" | "message.menu";
	title: string;
	locales?: Record<string, string>;
	icon?: string;
}

/** 点了插件的按钮之后，to 是接着要打开的应用里的路径 */
export interface Ran {
	toast?: { text: string; tone?: string };
	app?: string;
	to?: string;
}

export interface TurnEvent {
	type: "start" | "thinking" | "delta" | "step" | "confirm" | "page_call" | "done" | "error";
	text?: string;
	conversation_id?: string;
	message_id?: number;
	step?: Step;
	call?: { id: string; function: string; arguments: unknown };
	call_id?: string;
	confirmation?: Confirmation;
	/** 为真时由 MofuBot 自己执行，确认结果不交给网站 */
	local?: boolean;
	data?: Extra;
}

export class ApiError extends Error {
	readonly code: string;
	constructor(code: string, message: string) {
		super(message);
		this.code = code;
	}
}

export type IdentitySource = () => Promise<string | null | undefined> | string | null | undefined;

const GUEST = "mofubot:guest";

/** 访客编号只用来找回自己的对话，不含任何个人信息 */
function guestId(): string {
	const create = () => Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, "0")).join("");
	try {
		const saved = localStorage.getItem(GUEST);
		if (saved && /^[0-9a-f]{32}$/.test(saved)) return saved;
		const id = create();
		localStorage.setItem(GUEST, id);
		return id;
	} catch {
		return create();
	}
}

function expiresAt(token: string): number {
	try {
		const payload = (token.split(".")[1] ?? "").replace(/-/g, "+").replace(/_/g, "/");
		return Number(JSON.parse(atob(payload)).exp) * 1000 || 0;
	} catch {
		return 0;
	}
}

export class Api {
	readonly #base: string;
	readonly #endpoint: string;
	readonly #site: string;
	readonly #guest = guestId();
	#source?: IdentitySource;
	#token = "";
	#pending?: Promise<string>;

	constructor(endpoint: string, site: string) {
		this.#endpoint = endpoint;
		this.#site = site;
		this.#base = `${endpoint}/v1/widget/${encodeURIComponent(site)}`;
	}

	/** 表情只保存在 MofuBot 上的路径，插件也可以直接给出 data URL */
	image(path: string) {
		return path.startsWith("/") ? this.#endpoint + path : path;
	}

	icon(name = "plugin") {
		return `${this.#endpoint}/icons/${encodeURIComponent(name)}.svg`;
	}

	/** 用本人的身份换一个只能用一次的应用网址，path 是应用网页里 # 之后的地址 */
	async app(path: string, options?: { embed?: boolean; theme?: "light" | "dark" }) {
		const { code } = await this.json<{ code: string }>("POST", "/apps/code", { back: location.href.replace(/#.*$/, "") });
		if (!options?.embed) return `${this.#endpoint}/app/#login=${code}&to=${encodeURIComponent(path)}`;
		const query = new URLSearchParams({ site: this.#site, embed: "1" });
		if (options.theme) query.set("theme", options.theme);
		return `${this.#endpoint}/app/?${query}#login=${code}&to=${encodeURIComponent(path)}`;
	}

	/** 查询应用的公开展示信息（标题、说明、图标、可见范围），不含用户或聊天室数据 */
	async appInfo(path: string): Promise<AppInfo | null> {
		try {
			return await this.json<AppInfo>("GET", `/apps/info?path=${encodeURIComponent(path)}`);
		} catch {
			return null;
		}
	}

	setIdentity(source: IdentitySource) {
		this.#source = source;
		this.forget();
	}

	forget() {
		this.#token = "";
		this.#pending = undefined;
	}

	async signedIn() {
		return Boolean(await this.#identity());
	}

	async #identity(): Promise<string> {
		// 提前一分钟更新，避免一轮对话执行到一半时身份过期。
		if (this.#token && expiresAt(this.#token) > Date.now() + 60_000) return this.#token;
		if (!this.#source) return "";
		this.#pending ??= Promise.resolve(this.#source())
			.then((token) => {
				this.#token = token || "";
				return this.#token;
			})
			.finally(() => {
				this.#pending = undefined;
			});
		return this.#pending;
	}

	async #fetch(method: string, path: string, body?: unknown, signal?: AbortSignal, retry = true): Promise<Response> {
		const token = path === "/config" || path.startsWith("/apps/info?") ? "" : await this.#identity();
		const response = await fetch(this.#base + path, {
			method,
			credentials: "omit",
			// 页面功能可能触发跳转，结果仍要送达，否则服务端会一直等到超时。
			keepalive: path.startsWith("/calls/"),
			headers: {
				...(body === undefined ? {} : { "content-type": "application/json" }),
				...(token ? { authorization: `Bearer ${token}` } : { "x-mofubot-guest": this.#guest }),
			},
			body: body === undefined ? undefined : JSON.stringify(body),
			signal,
		});
		if (response.ok) return response;
		const error = (await response.json().catch(() => null))?.error;
		if (error?.code === "invalid_identity" && retry) {
			this.forget();
			return this.#fetch(method, path, body, signal, false);
		}
		throw new ApiError(error?.code ?? "http_error", error?.message ?? `请求失败（${response.status}）`);
	}

	async json<T>(method: string, path: string, body?: unknown): Promise<T> {
		const response = await this.#fetch(method, path, body);
		return (response.status === 204 ? undefined : await response.json()) as T;
	}

	/** 读取对话里的图片，只有本人能读到。类型只认位图，避免打开时被当成网页运行 */
	async picture(path: string): Promise<Blob> {
		const response = await this.#fetch("GET", `/pictures/${path.slice(path.lastIndexOf("/") + 1)}`);
		const blob = await response.blob();
		if (!/^image\/(png|jpeg|webp|gif|avif)$/.test(blob.type)) throw new Error("图片无法显示");
		return blob;
	}

	/** 读取对话里的文件，只有本人能读到 */
	async file(path: string): Promise<Blob> {
		const response = await this.#fetch("GET", `/files/${path.slice(path.lastIndexOf("/") + 1)}`);
		return await response.blob();
	}

	/** 读取一轮对话的事件，返回收到的最后一个事件编号 */
	async stream(method: string, path: string, body: unknown, signal: AbortSignal, on: (event: TurnEvent, id: number) => void) {
		const response = await this.#fetch(method, path, body, signal);
		if (response.status === 204 || !response.body) return false;
		const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
		let buffer = "";
		for (;;) {
			const { done, value } = await reader.read();
			if (done) return true;
			buffer += value;
			let end = buffer.indexOf("\n\n");
			while (end >= 0) {
				const frame = buffer.slice(0, end);
				buffer = buffer.slice(end + 2);
				const id = /^id: (\d+)/m.exec(frame)?.[1];
				const data = /^data: (.*)$/m.exec(frame)?.[1];
				if (id && data) on(JSON.parse(data), Number(id));
				end = buffer.indexOf("\n\n");
			}
		}
	}
}
