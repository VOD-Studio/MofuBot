const TOKEN = "mofubot:admin-token";

/** 后台凭据只在当前标签页内保存 */
export const token = {
	get: () => sessionStorage.getItem(TOKEN) ?? "",
	set: (value: string) => (value ? sessionStorage.setItem(TOKEN, value) : sessionStorage.removeItem(TOKEN)),
};

export class HttpError extends Error {
	readonly status: number;
	constructor(message = "", status = 0) {
		super(message);
		this.status = status;
	}
}
export class Unauthorized extends HttpError {}
/** 插件停了，或者没有在时限内答复 */
export class Silent extends HttpError {}
/** 用户主动取消了正在进行的请求（如取消上传） */
export class Cancelled extends Error {
	constructor() {
		super("已取消");
	}
}

async function fetchFile(path: string) {
	const response = await fetch(`../v1/admin/${path}`, { headers: { authorization: `Bearer ${token.get()}` } });
	if (!response.ok) throw new Error(`下载失败（${response.status}）`);
	return response;
}

/** 读取后台的文件，返回 data: 地址。页面的安全策略不允许播放 blob: 地址 */
export async function fileURL(path: string) {
	const blob = await (await fetchFile(path)).blob();
	return new Promise<string>((resolve, reject) => {
		const reader = new FileReader();
		reader.onload = () => resolve(reader.result as string);
		reader.onerror = () => reject(reader.error);
		reader.readAsDataURL(blob);
	});
}

/** 边下载边说明收到了多少，服务端边打包边发出，事先不知道有多大 */
async function collect(response: Response, onProgress?: (bytes: number) => void) {
	if (!onProgress || !response.body) return response.blob();
	let received = 0;
	const counted = response.body.pipeThrough(
		new TransformStream<Uint8Array, Uint8Array>({
			transform(chunk, out) {
				received += chunk.byteLength;
				onProgress(received);
				out.enqueue(chunk);
			},
		}),
	);
	return new Response(counted, { headers: response.headers }).blob();
}

/** 下载后台的文件，name 省略时用服务端给出的文件名 */
export async function download(path: string, name?: string, onProgress?: (bytes: number) => void) {
	const response = await fetchFile(path);
	const link = document.createElement("a");
	link.href = URL.createObjectURL(await collect(response, onProgress));
	link.download = name ?? /filename="([^"]+)"/.exec(response.headers.get("content-disposition") ?? "")?.[1] ?? "mofubot";
	link.click();
	setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
}

export interface ApiOptions {
	signal?: AbortSignal;
}

export async function api<T>(method: string, path: string, body?: unknown, options?: ApiOptions): Promise<T> {
	const file = body instanceof Blob;
	const type = file ? "application/octet-stream" : "application/json";
	let response: Response;
	try {
		response = await fetch(`../v1/admin/${path}`, {
			method,
			headers: { authorization: `Bearer ${token.get()}`, ...(body === undefined ? {} : { "content-type": type }) },
			body: file ? body : body === undefined ? undefined : JSON.stringify(body),
			signal: options?.signal,
		});
	} catch (error) {
		if (options?.signal?.aborted) throw new Cancelled();
		throw error;
	}
	if (response.status === 204) return undefined as T;
	const data = await response.json().catch(() => null);
	if (response.ok) return data as T;
	const message = data?.error?.message ?? `请求失败（${response.status}）`;
	const Kind = response.status === 401 ? Unauthorized : data?.error?.code === "plugin_silent" ? Silent : HttpError;
	throw new Kind(message, response.status);
}

export interface UploadBlobOptions {
	signal?: AbortSignal;
	/** 连续这么久既没有发送进展也没有响应时判定连接卡死并中止重试 */
	stallTimeoutMs?: number;
	onProgress?: (loaded: number, total: number) => void;
}

/**
 * 上传二进制数据块，支持真实字节进度与无进展看门狗超时。
 * 相比 fetch，可在代理/半开 TCP 卡死时快速中止并交给上层重传，而不是死等反代 5 分钟超时。
 */
export function uploadBlob<T>(method: "POST" | "PUT", path: string, body: Blob, options?: UploadBlobOptions): Promise<T> {
	return new Promise<T>((resolve, reject) => {
		if (options?.signal?.aborted) {
			reject(new Cancelled());
			return;
		}
		const xhr = new XMLHttpRequest();
		const stallTimeoutMs = options?.stallTimeoutMs ?? 25_000;
		let stallTimer = 0;
		let settled = false;

		const cleanup = () => {
			if (stallTimer) clearTimeout(stallTimer);
			options?.signal?.removeEventListener("abort", onAbort);
		};
		const finish = (fn: () => void) => {
			if (settled) return;
			settled = true;
			cleanup();
			fn();
		};
		const bumpWatchdog = () => {
			if (stallTimer) clearTimeout(stallTimer);
			if (stallTimeoutMs > 0) {
				stallTimer = window.setTimeout(() => {
					finish(() => {
						xhr.abort();
						reject(new HttpError("分片上传超时，请重试", 408));
					});
				}, stallTimeoutMs);
			}
		};
		const onAbort = () => {
			finish(() => {
				xhr.abort();
				reject(new Cancelled());
			});
		};

		options?.signal?.addEventListener("abort", onAbort, { once: true });
		xhr.open(method, `../v1/admin/${path}`);
		xhr.setRequestHeader("authorization", `Bearer ${token.get()}`);
		xhr.setRequestHeader("content-type", "application/octet-stream");

		xhr.upload.addEventListener("progress", (event) => {
			bumpWatchdog();
			const total = event.lengthComputable && event.total > 0 ? event.total : body.size;
			options?.onProgress?.(Math.min(event.loaded, total), total);
		});
		xhr.upload.addEventListener("load", () => {
			bumpWatchdog();
			options?.onProgress?.(body.size, body.size);
		});
		xhr.addEventListener("readystatechange", () => {
			if (xhr.readyState >= XMLHttpRequest.HEADERS_RECEIVED) bumpWatchdog();
		});
		xhr.addEventListener("load", () => {
			finish(() => {
				if (xhr.status === 204) {
					resolve(undefined as T);
					return;
				}
				let data: { error?: { code?: string; message?: string } } | null = null;
				try {
					data = xhr.responseText ? JSON.parse(xhr.responseText) : null;
				} catch {
					data = null;
				}
				if (xhr.status >= 200 && xhr.status < 300) {
					resolve(data as T);
					return;
				}
				const message = data?.error?.message ?? `请求失败（${xhr.status}）`;
				const Kind = xhr.status === 401 ? Unauthorized : data?.error?.code === "plugin_silent" ? Silent : HttpError;
				reject(new Kind(message, xhr.status));
			});
		});
		xhr.addEventListener("error", () => {
			finish(() => reject(new TypeError("网络连接中断")));
		});
		xhr.addEventListener("abort", () => {
			finish(() => reject(new Cancelled()));
		});

		bumpWatchdog();
		xhr.send(body);
	});
}

const WAITING = "#login=wait";
/** 网站先打开后台，拿到登录码后再改地址里 # 之后的部分，页面不会重新加载。没有等到时返回空 */
const arrival = () =>
	new Promise<void>((done) => {
		if (location.hash !== WAITING) return done();
		addEventListener("hashchange", () => done(), { once: true });
		setTimeout(done, 30_000);
	});

/** 用网站后台给出的一次性登录码换取会话，并从地址栏清除登录码 */
export async function signIn() {
	await arrival();
	if (location.hash === WAITING) {
		history.replaceState(null, "", location.pathname);
		if (token.get()) return;
		throw new Error("没有等到登录码，请回到网站重新打开");
	}
	const code = /^#login=([0-9a-f]+)$/.exec(location.hash)?.[1];
	if (!code) return;
	history.replaceState(null, "", location.pathname);
	token.set("");
	token.set((await api<{ token: string }>("POST", "session", { code })).token);
}
