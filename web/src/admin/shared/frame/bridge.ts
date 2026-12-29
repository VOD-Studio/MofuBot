import type { Message, Request, State } from "../../../../../sdk/typescript/src/app.ts";

export { HELLO, WELCOME } from "../../../../../sdk/typescript/src/app.ts";
export type { Message, Request, State };

/** 独立前端能用的几个方法，参数已经检查过 */
export interface Services {
	call(method: string, params: unknown): Promise<unknown>;
	go(to: string, replace: boolean): void;
	open(href: string): Promise<boolean>;
	upload(file: File): Promise<unknown>;
	toast(text: string, danger: boolean): void;
	ask(question: { title: string; text: string; label: string; danger: boolean }): Promise<boolean>;
	resize(height: number): void;
	ready?(): void;
}

/** 一条请求最多多大，与服务端相同 */
const MAX_BYTES = 256 << 10;
/** 每秒最多几条，一次可以连着发两秒的量 */
const PER_SECOND = 30;

class Denied extends Error {
	readonly code: string;
	constructor(message: string, code = "invalid") {
		super(message);
		this.code = code;
	}
}
const text = (value: unknown, max: number, name: string) => {
	if (typeof value !== "string" || value.length > max) throw new Denied(`${name} 要写成文字，最多 ${max} 个字`);
	return value;
};

function perform(services: Services, { method, params }: Request): unknown {
	const p = (typeof params === "object" && params !== null ? params : {}) as Record<string, unknown>;
	switch (method) {
		case "call":
			return services.call(text(p.method, 100, "method"), p.params);
		case "go": {
			const to = text(p.to, 2048, "to");
			if (!to.startsWith("/")) throw new Denied("to 要以 / 开头");
			return services.go(to, p.replace === true);
		}
		case "open": {
			const href = text(p.href, 2048, "href");
			if (!URL.canParse(href) || new URL(href).protocol !== "https:") throw new Denied("只能打开 https 网址");
			return services.open(href);
		}
		case "upload":
			if (!(p.file instanceof File)) throw new Denied("没有选文件");
			return services.upload(p.file);
		case "toast":
			return services.toast(text(p.text, 200, "text"), p.tone === "danger");
		case "ask":
			return services.ask({
				title: text(p.title, 100, "title"),
				text: text(p.text ?? "", 500, "text"),
				label: text(p.label, 20, "label"),
				danger: p.danger === true,
			});
		case "resize":
			if (typeof p.height !== "number" || !Number.isFinite(p.height)) throw new Denied("height 要是数字");
			return services.resize(p.height);
		case "ready":
			services.ready?.();
			return null;
		default:
			throw new Denied("没有这个方法", "unknown_method");
	}
}

/**
 * 在端口上回应独立前端。对面的内容不可信：只认这几个方法，太大太快的不处理。
 * 返回发消息的函数
 */
export function serve(port: MessagePort, services: Services, now = () => performance.now()) {
	let left = PER_SECOND * 2;
	let at = now();
	const send = (message: Message) => port.postMessage(message);
	port.onmessage = async ({ data }: MessageEvent<Request>) => {
		if (typeof data !== "object" || data === null) return;
		const id = typeof data.id === "number" ? data.id : undefined;
		try {
			const time = now();
			left = Math.min(PER_SECOND * 2, left + ((time - at) / 1000) * PER_SECOND);
			at = time;
			if (left < 1) throw new Denied("请求太快了，歇一会儿再试", "too_fast");
			left--;
			if (data.method !== "upload" && (JSON.stringify(data.params)?.length ?? 0) > MAX_BYTES)
				throw new Denied("内容太大了", "too_large");
			const result = await perform(services, data);
			if (id !== undefined) send({ id, result });
		} catch (error) {
			if (id === undefined) return;
			const { message, code } = error as { message?: string; code?: unknown };
			send({ id, error: { message: message ?? String(error), code: typeof code === "string" ? code : "failed" } });
		}
	};
	return send;
}
