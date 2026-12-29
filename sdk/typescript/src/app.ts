/// <reference lib="dom" />

/**
 * 插件的独立前端和 MofuBot 之间的往来，在浏览器里用。
 *
 * 网页在隔离的框里运行：来源是空的，没有 Cookie 和 localStorage，也不能自己联网。
 * 数据由插件的进程给，用 call 去取；要长久保存的也交给插件。
 *
 * 不用打包时直接引用随页面提供的 `mofubot/app.js`，内容和这里相同。
 */
import type { Route, Upload } from "./ui.ts";

export type { Route, Upload } from "./ui.ts";

/** 网页看到的环境，变化时交给 watch */
export interface State {
	/** 界面的语言，zh、en 或 ja */
	lang: string;
	dark: boolean;
	/** 应用里的位置，和浏览器的地址同步。用户按返回时会变 */
	route: Route;
	/** 左上角留给返回按钮和名字的地方，单位是像素。不要把内容放在下面 */
	lead: { width: number; height: number };
}

/** MofuBot 没有答应，或者插件处理时出错 */
export class HostError extends Error {
	readonly code: string;
	constructor(message: string, code: string) {
		super(message);
		this.name = "HostError";
		this.code = code;
	}
}

export interface Question {
	title: string;
	text?: string;
	/** 同意的按钮，写清做什么 */
	label: string;
	danger?: boolean;
}

export interface Host {
	readonly state: State;
	/** 交给插件的 App 处理。谁在看由 MofuBot 告诉插件，不用也不能自己写 */
	call<T = unknown>(method: string, params?: unknown): Promise<T>;
	/** 插件推送来的消息。返回的函数用来停止 */
	on<T = unknown>(event: string, handler: (data: T) => void): () => void;
	/** 环境变化时执行，马上也会执行一次 */
	watch(handler: (state: State) => void): () => void;
	/** 换到应用里的另一个位置，例如 /song/42?tab=lyric */
	go(to: string, replace?: boolean): void;
	/** 打开外面的 https 网址，会先问一遍。不去时为 false */
	open(href: string): Promise<boolean>;
	upload(file: File): Promise<Upload>;
	toast(text: string, tone?: "danger"): void;
	ask(question: Question): Promise<boolean>;
	/** 内容有多高。放在别的页面里、高度跟着内容走时才有用 */
	resize(height: number): void;
	/** 告诉宿主画面或骨架已渲染好，平滑展示避免白屏闪烁 */
	ready(): void;
}

/** 从网页到 MofuBot。没有 id 的不用答复 */
export interface Request {
	id?: number;
	method: "call" | "go" | "open" | "upload" | "toast" | "ask" | "resize" | "ready";
	params: unknown;
}
/** 从 MofuBot 到网页：答复、插件的消息或新的环境 */
export type Message =
	| { id: number; result: unknown }
	| { id: number; error: { message: string; code: string } }
	| { event: string; data: unknown }
	| { state: State };
export const HELLO = "mofubot:hello";
export const WELCOME = "mofubot:welcome";

/** 接通 MofuBot。不在 MofuBot 里打开时报错 */
export async function connect(): Promise<Host> {
	if (window.parent === window) throw new HostError("这个页面要在 MofuBot 里打开", "alone");
	const { port, first } = await new Promise<{ port: MessagePort; first: State }>((done) => {
		const greet = (e: MessageEvent) => {
			const [port] = e.ports;
			if (e.source !== window.parent || e.data?.type !== WELCOME || !port) return;
			window.removeEventListener("message", greet);
			done({ port, first: e.data.state });
		};
		window.addEventListener("message", greet);
		// 这时还不知道外面的地址，里面也没有要保密的
		window.parent.postMessage({ type: HELLO }, "*");
	});
	return attach(port, first);
}

/** 用已经接通的端口往来。测试时可以自己给一个 */
export function attach(port: MessagePort, first: State): Host {
	let state = first;
	let last = 0;
	const waiting = new Map<number, { done: (value: unknown) => void; fail: (error: Error) => void }>();
	const events = new Map<string, Set<(data: unknown) => void>>();
	const watching = new Set<(state: State) => void>();
	const show = () => {
		if (typeof document === "undefined") return;
		const { documentElement: root } = document;
		root.lang = state.lang;
		root.dataset.theme = state.dark ? "dark" : "light";
		root.style.setProperty("--lead-width", `${state.lead.width}px`);
		root.style.setProperty("--lead-height", `${state.lead.height}px`);
	};
	port.onmessage = ({ data }: MessageEvent<Message>) => {
		if ("state" in data) {
			state = data.state;
			show();
			for (const handler of watching) handler(state);
		} else if ("event" in data) {
			for (const handler of events.get(data.event) ?? []) handler(data.data);
		} else {
			const one = waiting.get(data.id);
			waiting.delete(data.id);
			if ("error" in data) one?.fail(new HostError(data.error.message, data.error.code));
			else one?.done(data.result);
		}
	};
	const tell = (method: Request["method"], params: unknown) => port.postMessage({ method, params } satisfies Request);
	const request = <T>(method: Request["method"], params: unknown) =>
		new Promise<T>((done, fail) => {
			const id = ++last;
			waiting.set(id, { done: done as (value: unknown) => void, fail });
			port.postMessage({ id, method, params } satisfies Request);
		});
	show();
	return {
		get state() {
			return state;
		},
		call: (method, params) => request("call", { method, params }),
		on(event, handler) {
			const all = events.get(event) ?? new Set();
			events.set(event, all);
			all.add(handler as (data: unknown) => void);
			return () => void all.delete(handler as (data: unknown) => void);
		},
		watch(handler) {
			watching.add(handler);
			handler(state);
			return () => void watching.delete(handler);
		},
		go: (to, replace = false) => tell("go", { to, replace }),
		open: (href) => request("open", { href }),
		upload: (file) => request("upload", { file }),
		toast: (text, tone) => tell("toast", { text, tone }),
		ask: (question) => request("ask", question),
		resize: (height) => tell("resize", { height }),
		ready: () => tell("ready", {}),
	};
}
