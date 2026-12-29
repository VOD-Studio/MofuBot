import {
	type Api,
	ApiError,
	type Attachment,
	type Command,
	type Confirmation,
	type Conversation,
	type Entry,
	type Extra,
	type Memories,
	type Ran,
	type StoredMessage,
	type TurnEvent,
	type UploadFile,
} from "../api/client.ts";
import type { Step } from "./steps.ts";

export interface PendingConfirmation extends Confirmation {
	callId: string;
	local: boolean;
	state: "waiting" | "sending" | "approved" | "rejected" | "expired";
	error?: string;
}

export interface Message {
	key: string;
	/** 保存之后才有，没说完的没有 */
	id?: number;
	role: "user" | "assistant";
	text: string;
	steps: Step[];
	confirmations: PendingConfirmation[];
	extra: Extra;
	error?: string;
}

export interface ActiveApp {
	path: string;
	url: string;
	title?: string;
}

export interface ChatState {
	conversationId: string;
	messages: Message[];
	busy: boolean;
	/** 访客不能发图片 */
	signedIn: boolean;
	history: Conversation[] | null;
	/** 正在查看记忆时有值 */
	memories: Memories | null;
	/** 正在查看应用时有值 */
	app: ActiveApp | null;
	/** 有未读提醒的对话 */
	unread: string;
	/** 插件放在这里的，访客没有 */
	plugins: Entry[];
}

export interface HostHooks {
	confirm?: (id: string, approve: boolean) => Promise<void> | void;
	openApp?: (path: string, options?: { newTab?: boolean; title?: string }) => Promise<void> | void;
	functions: Map<string, (args: never) => unknown>;
}

/** 还显示着确认卡片的操作 */
export const unanswered = (message: Message) =>
	message.confirmations.filter((c) => c.state === "waiting" || c.state === "sending");

const CURRENT = "mofubot:conversation";
let counter = 0;
const nextKey = () => `m${++counter}`;
const empty = (role: Message["role"], text = ""): Message => ({
	key: nextKey(),
	role,
	text,
	steps: [],
	confirmations: [],
	extra: {},
});
const messageOf = (error: unknown) => (error instanceof Error ? error.message : String(error));

/** 管理一段对话的状态，界面只负责显示 */
export class Chat {
	state: ChatState = {
		conversationId: "",
		messages: [],
		busy: false,
		signedIn: false,
		history: null,
		memories: null,
		app: null,
		unread: "",
		plugins: [],
	};
	readonly #api: Api;
	readonly #hooks: HostHooks;
	readonly #site: string;
	readonly #changed: () => void;
	#abort = new AbortController();
	#received = -1;
	/** 页面功能只执行一次，重连后重放的事件不再触发 */
	readonly #handled = new Set<string>();
	#noticeTimer?: ReturnType<typeof setTimeout>;
	#disposed = false;

	constructor(api: Api, hooks: HostHooks, site: string, changed: () => void) {
		this.#api = api;
		this.#hooks = hooks;
		this.#site = site;
		this.#changed = changed;
	}

	/** 窗口移除后调用：停止收听并取消定时查询。服务端会继续把话说完，再打开时能看到 */
	dispose() {
		this.#disposed = true;
		this.#abort.abort();
		clearTimeout(this.#noticeTimer);
	}

	#set(patch: Partial<ChatState>) {
		if (this.#disposed) return;
		this.state = { ...this.state, ...patch };
		this.#changed();
	}

	#update(patch: (message: Message) => Partial<Message>) {
		const messages = [...this.state.messages];
		const last = messages.at(-1);
		if (last?.role !== "assistant") return;
		messages[messages.length - 1] = { ...last, ...patch(last) };
		this.#set({ messages });
	}

	#remember(id: string) {
		try {
			if (id) sessionStorage.setItem(`${CURRENT}:${this.#site}`, id);
			else sessionStorage.removeItem(`${CURRENT}:${this.#site}`);
		} catch {
			// 浏览器禁用存储时只是不能在跳转后继续对话。
		}
	}

	/** 页面跳转后恢复上次的对话，返回是否仍在回答 */
	async restore(): Promise<boolean> {
		let id: string | null = null;
		try {
			id = sessionStorage.getItem(`${CURRENT}:${this.#site}`);
		} catch {
			return false;
		}
		if (!id) return false;
		try {
			return await this.open(id);
		} catch {
			// 身份可能还没有接上，按访客读不到不代表对话没了，留着编号等登录后再试。
			const signedIn = await this.#api.signedIn().catch(() => false);
			if (this.#disposed) return false;
			this.reset();
			if (!signedIn) this.#remember(id);
			return false;
		}
	}

	reset() {
		this.#abort.abort();
		this.#abort = new AbortController();
		this.#remember("");
		this.#set({ conversationId: "", messages: [], busy: false, history: null, memories: null, app: null });
	}

	async open(id: string): Promise<boolean> {
		const { messages, active } = await this.#api.json<{ messages: StoredMessage[]; active: boolean }>(
			"GET",
			`/conversations/${id}`,
		);
		if (this.#disposed) return false;
		this.#abort.abort();
		this.#abort = new AbortController();
		this.#remember(id);
		const restored = messages.map((m) => ({
			...empty(m.role, m.text),
			id: m.id,
			extra: m.data,
			steps: m.data.steps ?? (m.data.actions ?? []).map((a, i): Step => ({ ...a, kind: "tool", id: String(i) })),
		}));
		this.#set({
			conversationId: id,
			messages: active ? [...restored, empty("assistant")] : restored,
			busy: active,
			history: null,
		});
		if (active) {
			this.#received = -1;
			void this.#follow();
		}
		return active;
	}

	/** 查询未读提醒，并安排在下一条提醒到时间后再查 */
	async checkNotices() {
		clearTimeout(this.#noticeTimer);
		try {
			const signedIn = await this.#api.signedIn();
			if (signedIn !== this.state.signedIn) this.#set({ signedIn });
			if (!signedIn) {
				if (this.state.unread || this.state.plugins.length > 0) this.#set({ unread: "", plugins: [] });
				return;
			}
			void this.loadPlugins();
			const { conversation_id, next_in } = await this.#api.json<{ conversation_id: string; next_in?: number }>("GET", "/notices");
			if (conversation_id !== this.state.unread) this.#set({ unread: conversation_id });
			if (next_in === undefined || this.#disposed) return;
			// 送达有十几秒的间隔；浏览器的定时器不能超过约 24 天。
			clearTimeout(this.#noticeTimer);
			this.#noticeTimer = setTimeout(() => void this.checkNotices(), Math.min(next_in + 25, 86_400) * 1000);
		} catch {
			// 查询失败只影响红点，下次打开页面会再查。
		}
	}

	async openUnread() {
		const id = this.state.unread;
		if (!id || this.state.busy) return;
		await this.open(id);
		this.#set({ unread: "" });
		await this.#api.json("POST", `/conversations/${id}/read`);
		await this.checkNotices();
	}

	async loadHistory() {
		const { conversations } = await this.#api.json<{ conversations: Conversation[] }>("GET", "/conversations");
		this.#set({ history: conversations });
	}

	async loadCommands() {
		const { commands } = await this.#api.json<{ commands: Command[] }>("GET", "/commands");
		return commands;
	}

	/** 插件随时会开关，读不到时留着原来的 */
	async loadPlugins() {
		const { screens } = await this.#api.json<{ screens: Entry[] }>("GET", "/screens").catch(() => ({ screens: null }));
		if (screens && JSON.stringify(screens) !== JSON.stringify(this.state.plugins)) this.#set({ plugins: screens });
	}

	/** 打开应用。优先交由宿主统一的大号 Mini-App 弹层打开，也支持新标签或窗口内嵌回退 */
	async openApp(path: string, options?: { newTab?: boolean; title?: string }) {
		if (this.#hooks.openApp) {
			await this.#hooks.openApp(path, options);
			return;
		}
		if (options?.newTab) {
			const tab = window.open("", "_blank");
			try {
				const url = await this.#api.app(path);
				if (tab) tab.location.href = url;
				else location.href = url;
			} catch (error) {
				tab?.close();
				throw error;
			}
			return;
		}
		const url = await this.#api.app(path, { embed: true });
		this.#set({ app: { path, url, title: options?.title } });
	}

	closeApp() {
		this.#set({ app: null });
	}

	/** 执行插件放在窗口里的按钮，message 是点的那条消息。返回要告诉他的话 */
	async run(entry: Entry, message = 0) {
		const { toast, app, to } = await this.#api.json<Ran>("POST", `/screens/run/${entry.plugin}/${entry.id}`, {
			lang: "zh",
			key: crypto.randomUUID?.() ?? String(Math.random()),
			message,
		});
		return { text: toast?.text ?? "", open: app && to ? `/${entry.plugin}/${app}${to === "/" ? "" : to}` : "" };
	}

	icon(name?: string) {
		return this.#api.icon(name);
	}

	closeHistory() {
		this.#set({ history: null, memories: null, app: null });
	}

	image(path: string) {
		return this.#api.image(path);
	}

	picture(path: string) {
		return this.#api.picture(path);
	}

	file(path: string) {
		return this.#api.file(path);
	}

	async loadMemories() {
		this.#set({ memories: await this.#api.json<Memories>("GET", "/memories") });
	}

	/** id 为空时删除全部 */
	async forget(id = "") {
		await this.#api.json("DELETE", id ? `/memories/${id}` : "/memories");
		await this.loadMemories();
	}

	async setMemories(change: { enabled: boolean } | { shared: boolean }) {
		await this.#api.json("PUT", "/memories", change);
		await this.loadMemories();
	}

	async remove(id: string) {
		await this.#api.json("DELETE", `/conversations/${id}`);
		if (id === this.state.conversationId) this.#set({ conversationId: "", messages: [] });
		this.#set({ history: (this.state.history ?? []).filter((c) => c.id !== id) });
	}

	/** images 和 files.data 使用 data URL */
	async send(text: string, images: string[] = [], files: UploadFile[] = []) {
		const value = text.trim();
		if ((!value && images.length === 0 && files.length === 0) || this.state.busy) return;
		const previewFiles: Attachment[] = files.map((f) => ({
			name: f.name,
			mime: f.data.slice(5, f.data.indexOf(";")) || "application/octet-stream",
			size: f.size ?? 0,
			path: "",
		}));
		const asked = {
			...empty("user", value),
			extra: {
				...(images.length > 0 ? { pictures: images } : {}),
				...(previewFiles.length > 0 ? { files: previewFiles } : {}),
			},
		};
		this.#set({ messages: [...this.state.messages, asked, empty("assistant")], busy: true, history: null });
		this.#received = -1;
		const body = {
			conversation_id: this.state.conversationId,
			text: value,
			images,
			files: files.map(({ name, data }) => ({ name, data })),
			page_url: location.href,
			page_title: document.title,
		};
		const { signal } = this.#abort;
		try {
			await this.#api.stream("POST", "/messages", body, signal, this.#on);
		} catch (error) {
			if (signal.aborted) return;
			// 服务端已接收消息但连接中断时继续收听；尚未接收的直接报告错误。
			if (error instanceof ApiError || this.#received < 0) {
				this.#update(() => ({ error: messageOf(error) }));
				this.#set({ busy: false });
				return;
			}
		}
		if (this.state.busy && !signal.aborted) await this.#follow();
	}

	async #follow() {
		const { signal } = this.#abort;
		const id = this.state.conversationId;
		for (let attempt = 0; attempt < 6 && this.state.busy && !signal.aborted; attempt++) {
			if (attempt > 0) await new Promise((resolve) => setTimeout(resolve, 500 * 2 ** attempt));
			try {
				const live = await this.#api.stream(
					"GET",
					`/conversations/${id}/stream?from=${this.#received + 1}`,
					undefined,
					signal,
					(event, n) => {
						attempt = 0;
						this.#on(event, n);
					},
				);
				if (!live) {
					// 断线期间已经回答完，直接读取保存的结果。
					await this.open(id);
					return;
				}
			} catch (error) {
				if (signal.aborted) return;
				if (error instanceof ApiError) break;
			}
		}
		if (this.state.busy && !signal.aborted) {
			this.#update(() => ({ error: "连接中断了，刷新页面可以看到完整回答。" }));
			this.#set({ busy: false });
		}
	}

	async stop() {
		if (this.state.busy && this.state.conversationId)
			await this.#api.json("POST", `/conversations/${this.state.conversationId}/stop`);
	}

	readonly #on = (event: TurnEvent, id: number) => {
		if (id <= this.#received) return;
		this.#received = id;
		switch (event.type) {
			case "start":
				this.#remember(event.conversation_id ?? "");
				this.#set({ conversationId: event.conversation_id ?? "" });
				break;
			case "delta":
				this.#update((m) => ({ text: m.text + (event.text ?? "") }));
				break;
			case "thinking":
				this.#update((m) => {
					const last = m.steps.findLastIndex((s) => s.kind === "think");
					return { steps: m.steps.map((s, i) => (i === last ? { ...s, text: (s.text ?? "") + (event.text ?? "") } : s)) };
				});
				break;
			case "step": {
				const step = event.step;
				if (!step) break;
				this.#update((m) => ({
					steps: m.steps.some((s) => s.id === step.id) ? m.steps.map((s) => (s.id === step.id ? step : s)) : [...m.steps, step],
					confirmations: m.confirmations.map((c) =>
						c.callId === step.id && step.status !== "running" && c.state === "waiting" ? { ...c, state: "expired" } : c,
					),
				}));
				break;
			}
			case "confirm": {
				const confirmation = event.confirmation;
				if (!confirmation) break;
				this.#update((m) => ({
					confirmations: [
						...m.confirmations,
						{ ...confirmation, callId: event.call_id ?? "", local: event.local ?? false, state: "waiting" },
					],
				}));
				break;
			}
			case "page_call":
				if (event.call) void this.#runPage(event.call);
				break;
			case "done":
				this.#update((m) => ({ id: event.message_id, text: event.text ?? m.text, extra: event.data ?? {} }));
				this.#set({ busy: false });
				// 刚才可能设置了提醒。
				if (event.data?.actions?.length) void this.checkNotices();
				break;
			case "error":
				this.#update(() => ({ error: event.text }));
				this.#set({ busy: false });
				break;
		}
	};

	async #runPage(call: { id: string; function: string; arguments: unknown }) {
		const seen = `mofubot:call:${call.id}`;
		try {
			if (sessionStorage.getItem(seen)) return;
			sessionStorage.setItem(seen, "1");
		} catch {
			if (this.#handled.has(call.id)) return;
		}
		this.#handled.add(call.id);
		const handler = this.#hooks.functions.get(call.function);
		const post = (result: unknown) => this.#api.json("POST", `/calls/${call.id}/result`, result).catch(() => undefined);
		if (!handler) {
			await post({ status: "error", error: { code: "unsupported", message: "当前页面不支持这个操作" } });
			return;
		}
		try {
			const content = await handler(call.arguments as never);
			await post({ status: "ok", content: content ?? null });
		} catch (error) {
			await post({ status: "error", error: { code: "page_error", message: messageOf(error) || "页面操作失败" } });
		}
	}

	async decide(id: string, approve: boolean) {
		const patch = (value: Partial<PendingConfirmation>) =>
			this.#update((m) => ({ confirmations: m.confirmations.map((c) => (c.id === id ? { ...c, ...value } : c)) }));
		patch({ state: "sending", error: undefined });
		try {
			const target = this.state.messages.at(-1)?.confirmations.find((c) => c.id === id);
			if (target?.local) {
				await this.#api.json("POST", `/confirmations/${id}`, { approve });
			} else {
				if (!this.#hooks.confirm) throw new Error("网站没有接入确认操作");
				// 直接交给网站处理，MofuBot 服务端不参与，因此不能代替用户同意。
				await this.#hooks.confirm(id, approve);
			}
			patch({ state: approve ? "approved" : "rejected" });
		} catch (error) {
			patch({ state: "waiting", error: messageOf(error) });
		}
	}
}
