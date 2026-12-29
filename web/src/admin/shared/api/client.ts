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

export async function api<T>(method: string, path: string, body?: unknown): Promise<T> {
	const file = body instanceof Blob;
	const type = file ? "application/octet-stream" : "application/json";
	const response = await fetch(`../v1/admin/${path}`, {
		method,
		headers: { authorization: `Bearer ${token.get()}`, ...(body === undefined ? {} : { "content-type": type }) },
		body: file ? body : body === undefined ? undefined : JSON.stringify(body),
	});
	if (response.status === 204) return undefined as T;
	const data = await response.json().catch(() => null);
	if (response.ok) return data as T;
	const message = data?.error?.message ?? `请求失败（${response.status}）`;
	const Kind = response.status === 401 ? Unauthorized : data?.error?.code === "plugin_silent" ? Silent : HttpError;
	throw new Kind(message, response.status);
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
