import type { Op, Reply, Route, Upload, View } from "./types.ts";

export interface Request {
	instance?: string;
	lang: string;
	route: Route;
	context?: Record<string, string>;
	action?: string;
	args?: Record<string, unknown>;
	form?: Record<string, unknown>;
	/** 同一个 key 只执行一次 */
	key?: string;
	/** MofuBot 在浏览器里的地址，打开独立前端时要用 */
	base?: string;
}
/** 独立前端交给插件处理的一次请求 */
export interface Call {
	lang: string;
	method: string;
	params?: unknown;
	key?: string;
}
/** 打开的界面：组件树，或者独立前端的网页 */
export interface Opened {
	instance: string;
	view?: View;
	app?: { src: string };
}
export interface Push {
	ops?: Op[];
	reload?: boolean;
	/** 插件停下了，不会再有更新 */
	closed?: boolean;
	/** 给独立前端的消息 */
	event?: string;
	data?: unknown;
}

/** 服务端没有答应，code 是原因的代号 */
export class Refused extends Error {
	readonly code: string;
	readonly status: number;
	constructor(message: string, code: string, status: number) {
		super(message);
		this.code = code;
		this.status = status;
	}
}

/** 界面和服务端之间的往来 */
export interface Host {
	open(plugin: string, ui: string, input: Request, signal: AbortSignal): Promise<Opened>;
	act(instance: string, input: Request): Promise<Reply>;
	call(instance: string, input: Call): Promise<unknown>;
	close(instance: string): void;
	upload(instance: string, file: File): Promise<Upload>;
	/** 一直等着插件推送，断开时返回 */
	watch(instance: string, signal: AbortSignal, onPush: (push: Push) => void): Promise<void>;
	/** 图片在浏览器里的地址，不认识的写法返回空 */
	picture(source?: string): string | undefined;
	/** 音频在浏览器里的地址，不认识的写法返回空 */
	audio(source?: string): string | undefined;
}

/** root 是接口的地址，例如 ../v1；scope 是给谁看的那一段，例如 admin */
export function hostAt(
	root: string,
	scope: string,
	headers: () => Record<string, string>,
	onRefused?: (e: Refused) => Error,
): Host {
	const base = `${root}/${scope}/screens`;
	const refused = async (response: Response) => {
		const data = (await response.json().catch(() => null)) as { error?: { message?: string; code?: string } } | null;
		const error = new Refused(data?.error?.message ?? String(response.status), data?.error?.code ?? "", response.status);
		return onRefused?.(error) ?? error;
	};
	const post = async <T>(path: string, body: unknown, signal?: AbortSignal): Promise<T> => {
		const response = await fetch(`${base}/${path}`, {
			method: "POST",
			signal,
			headers: { ...headers(), "content-type": "application/json" },
			body: JSON.stringify(body),
		});
		if (!response.ok) throw await refused(response);
		return response.json();
	};
	return {
		open: (plugin, ui, input, signal) => post(`open/${plugin}/${ui}`, input, signal),
		act: (instance, input) => post(`${instance}/act`, input),
		call: async (instance, input) => (await post<{ result: unknown }>(`${instance}/call`, input)).result,
		close(instance) {
			void fetch(`${base}/${instance}`, { method: "DELETE", keepalive: true, headers: headers() }).catch(() => undefined);
		},
		async upload(instance, file) {
			const response = await fetch(`${base}/${instance}/files?name=${encodeURIComponent(file.name)}`, {
				method: "POST",
				headers: { ...headers(), "content-type": "application/octet-stream" },
				body: file,
			});
			if (!response.ok) throw await refused(response);
			return response.json();
		},
		async watch(instance, signal, onPush) {
			const response = await fetch(`${base}/${instance}/events`, { signal, headers: headers() });
			if (!response.ok || !response.body) throw await refused(response);
			for await (const line of lines(response.body)) if (line.startsWith("data: ")) onPush(JSON.parse(line.slice(6)));
		},
		picture(source = "") {
			if (source.startsWith("media:")) return `${root}/plugin-media/${source.slice(6)}`;
			return source.startsWith("data:image/") ? source : undefined;
		},
		audio(source = "") {
			if (source.startsWith("media:")) return `${root}/plugin-media/${source.slice(6)}`;
			return source.startsWith("data:audio/") ? source : undefined;
		},
	};
}

async function* lines(body: ReadableStream<Uint8Array>) {
	const reader = body.getReader();
	const decoder = new TextDecoder();
	let rest = "";
	try {
		for (;;) {
			const { done, value } = await reader.read();
			if (done) return;
			const parts = (rest + decoder.decode(value, { stream: true })).split("\n");
			rest = parts.pop() ?? "";
			yield* parts;
		}
	} finally {
		reader.releaseLock();
	}
}

/** 每次点击一个，网络断了重发时用同一个。没有 https 的地方不能用 randomUUID */
export const newKey = () =>
	Array.from(crypto.getRandomValues(new Uint8Array(12)), (b) => b.toString(16).padStart(2, "0")).join("");
