import { createHash, createPrivateKey, createPublicKey, type KeyObject, randomUUID, sign, verify } from "node:crypto";
import {
	type Call,
	type CallResult,
	type ChatAsker,
	type ChatCommand,
	type ChatCommandsRequest,
	type ChatIncoming,
	type ChatOutgoing,
	type Confirmation,
	type Document,
	type FunctionSpec,
	type GrantRequest,
	type Grants,
	type Identity,
	MAX_DOCUMENTS_PER_PUSH,
	MAX_REVOCATIONS,
	type ManifestEntry,
	type OriginalSong,
	PROTOCOL_VERSION,
	type Profile,
	type Release,
	type SiteEvent,
	type SiteInfo,
	type SongRequest,
	type VerifiedIdentity,
} from "./protocol.ts";

export * from "./protocol.ts";

const AUDIENCE = "mofubot";
const MAX_IDENTITY_TTL_SECONDS = 15 * 60;

/** 可以安全展示给用户和模型的业务错误 */
export class SiteError extends Error {
	readonly code: string;
	constructor(code: string, message: string) {
		super(message);
		this.code = code;
	}
}

/** 抛出后操作不会执行，等用户在页面上确认，再调用 `complete` 或 `reject` */
export class ConfirmationRequired extends Error {
	readonly confirmation: Confirmation;
	constructor(confirmation: Confirmation) {
		super(confirmation.title);
		this.confirmation = confirmation;
	}
}

export interface Caller {
	/** 访客调用时为 null */
	user: VerifiedIdentity | null;
	callId: string;
	/** MofuBot 画好、要随发布一起使用的图片，data URL。只在 `own` 功能中出现 */
	images?: string[];
	/** 聊天室里提出要求的那条消息，此时 user 为 null。只在站长授权过的功能中出现 */
	asker?: ChatAsker;
}

/** 网站保存的授权，网站原样存取即可 */
export interface GrantState extends Grants {
	/** 还没有答复的申请 */
	request?: GrantRequest | null;
}

/**
 * 让站长决定 MofuBot 能用哪些标记了 `grant` 的功能。
 *
 * 每次执行都会重新读取授权，收回之后立刻失效，不依赖 MofuBot 是否收到。
 */
export interface Permissions {
	/** 从未保存过时返回 null */
	load(): Promise<GrantState | null>;
	save(state: GrantState): Promise<void>;
	/**
	 * 判断提出要求的人自己有没有这项权限，没有时抛出 `SiteError`。
	 * 他是 `caller.user`，在聊天室里则是发出 `caller.asker` 那条消息的人，由网站查出。
	 */
	allow(caller: Caller, spec: FunctionSpec): Promise<void> | void;
	/** 判断请求是否来自站长，用网站自己的登录状态 */
	owner(request: Request): Promise<boolean> | boolean;
	/** 收到新的申请后调用，可以用来通知站长 */
	onRequest?(request: GrantRequest): Promise<void>;
}

export type Handler = (args: never, caller: Caller) => unknown | Promise<unknown>;

/** 网站全部公开内容的来源，用于启动和定期核对 */
export interface Source {
	manifest(): Promise<ManifestEntry[]>;
	documents(ids: string[]): Promise<Document[]>;
}

export interface MofuBotOptions {
	endpoint: string;
	siteKey: string;
	site: SiteInfo;
	/** PEM 格式的 Ed25519 私钥，用于签发用户身份 */
	identityKey?: string;
	source?: Source;
	syncIntervalMs?: number;
	onChat?: (message: ChatOutgoing) => Promise<void>;
	/** MofuBot 换了人设后调用，更换聊天账号的名字和头像 */
	onProfile?: (profile: Profile) => Promise<void>;
	/**
	 * 有人在聊天室里让 MofuBot 代办事情时调用。查出 `call.asker` 那条消息是谁发的，
	 * 在聊天室里请他本人确认，再抛出 `ConfirmationRequired`。不能直接执行。
	 * 他决定之后，用 `complete` 或 `reject` 提交结果，编号是 `call.id`。
	 */
	onAsk?: (call: Call & { asker: ChatAsker }, spec: FunctionSpec) => Promise<never>;
	/** 有人点歌时提供原曲，供 MofuBot 翻唱。只给有权使用的歌，没有时返回 null */
	onSong?: (request: SongRequest) => Promise<OriginalSong | null>;
	/** 让站长授权 MofuBot 使用标记了 `grant` 的功能，没有时不能登记这类功能 */
	permissions?: Permissions;
	onError?: (error: unknown, context: string) => void;
}

/** 维护网站与 MofuBot 的连接 */
export class MofuBot {
	siteId = "";
	readonly #options: MofuBotOptions;
	readonly #functions = new Map<string, { spec: FunctionSpec; page: boolean; handler?: Handler }>();
	/** 让收到申请和站长答复依次保存，不会互相覆盖 */
	#saving: Promise<unknown> = Promise.resolve();
	readonly #key?: { id: string; privateKey: KeyObject; publicKey: KeyObject };

	constructor(options: MofuBotOptions) {
		this.#options = { ...options, endpoint: options.endpoint.replace(/\/+$/, "") };
		if (options.identityKey) {
			const privateKey = createPrivateKey(options.identityKey);
			if (privateKey.asymmetricKeyType !== "ed25519") throw new Error("identityKey 必须是 Ed25519 私钥");
			const publicKey = createPublicKey(privateKey);
			this.#key = { id: createHash("sha256").update(rawPublicKey(publicKey)).digest("hex").slice(0, 16), privateKey, publicKey };
		}
	}

	/** 登记由服务端执行的功能 */
	handle(spec: FunctionSpec, handler: Handler): this {
		return this.#register(spec, false, handler);
	}

	/** 登记由页面执行的功能，实现写在页面脚本里 */
	registerPage(spec: FunctionSpec): this {
		return this.#register(spec, true);
	}

	#register(spec: FunctionSpec, page: boolean, handler?: Handler): this {
		if (this.#functions.has(spec.name)) throw new Error(`功能 ${spec.name} 重复登记`);
		if (spec.grant && !this.#options.permissions) throw new Error("登记需要站长授权的功能之前，先填写 permissions");
		this.#functions.set(spec.name, { spec, page, handler });
		return this;
	}

	signIdentity(identity: Identity, ttlSeconds = 300): string {
		if (!this.#key) throw new Error("未配置 identityKey");
		if (ttlSeconds <= 0 || ttlSeconds > MAX_IDENTITY_TTL_SECONDS) throw new Error("身份有效期最长 15 分钟");
		const now = Math.floor(Date.now() / 1000);
		const encode = (value: unknown) => Buffer.from(JSON.stringify(value)).toString("base64url");
		const head = encode({ alg: "EdDSA", typ: "JWT", kid: this.#key.id });
		const body = encode({ jti: randomUUID(), ...identity, aud: AUDIENCE, iat: now, exp: now + ttlSeconds });
		const signature = sign(null, Buffer.from(`${head}.${body}`), this.#key.privateKey).toString("base64url");
		return `${head}.${body}.${signature}`;
	}

	verifyIdentity(token: string): VerifiedIdentity | null {
		const [head, body, signature, extra] = token.split(".");
		if (!this.#key || !head || !body || !signature || extra !== undefined) return null;
		try {
			const header = JSON.parse(Buffer.from(head, "base64url").toString());
			if (header.alg !== "EdDSA" || header.kid !== this.#key.id) return null;
			if (!verify(null, Buffer.from(`${head}.${body}`), this.#key.publicKey, Buffer.from(signature, "base64url"))) return null;
			const claims = JSON.parse(Buffer.from(body, "base64url").toString());
			if (claims.aud !== AUDIENCE || !claims.sub || !(claims.exp > Date.now() / 1000)) return null;
			return claims as VerifiedIdentity;
		} catch {
			return null;
		}
	}

	/** 让已签发的身份立即失效。用户退出登录或修改密码时，传入签发时的 `jti` */
	async revokeIdentities(...tokenIds: string[]): Promise<void> {
		for (let i = 0; i < tokenIds.length; i += MAX_REVOCATIONS) {
			await this.#request("POST", "/v1/site/identities/revoke", { token_ids: tokenIds.slice(i, i + MAX_REVOCATIONS) });
		}
	}

	async push(...documents: Document[]): Promise<void> {
		for (let i = 0; i < documents.length; i += MAX_DOCUMENTS_PER_PUSH) {
			await this.#request("PUT", "/v1/site/documents", { documents: documents.slice(i, i + MAX_DOCUMENTS_PER_PUSH) });
		}
	}

	async delete(...ids: string[]): Promise<void> {
		if (ids.length > 0) await this.#request("POST", "/v1/site/documents/delete", { ids });
	}

	/** 提交网站已经上线的版本更新，整体替换旧的 */
	async setReleases(...releases: Release[]): Promise<void> {
		await this.#request("PUT", "/v1/site/releases", { releases });
	}

	/** 把授权告诉 MofuBot。不经过 `permissionsHandler` 修改授权后调用 */
	async syncGrants(signal?: AbortSignal): Promise<void> {
		const { permissions } = this.#options;
		if (!permissions) return;
		const { all, functions, answered } = (await permissions.load()) ?? { functions: [] };
		await this.#request("PUT", "/v1/site/grants", { all, functions, answered }, signal);
	}

	/**
	 * `<mofubot-permissions>` 标签使用的接口，挂在网站自己的地址下，例如 `/mofubot/permissions`。
	 * 只接受 `permissions.owner` 认可的同源请求。
	 */
	async permissionsHandler(request: Request): Promise<Response> {
		const { permissions } = this.#options;
		const reply = (status: number, body: unknown) => Response.json(body, { status, headers: { "cache-control": "no-store" } });
		const fail = (status: number, code: string, message: string) => reply(status, { error: { code, message } });
		if (!permissions) return fail(404, "unavailable", "网站没有启用授权");
		if (request.method !== "GET" && request.method !== "PUT") return fail(405, "method_not_allowed", "只支持 GET 和 PUT");
		if (request.method === "PUT" && !sameOrigin(request)) return fail(403, "forbidden", "只接受本站页面的请求");
		if (!(await permissions.owner(request))) return fail(403, "forbidden", "只有站长可以修改授权");
		const available = [...this.#functions.values()]
			.filter(({ spec }) => spec.grant)
			.map(({ spec: { name, title, description, group, risk } }) => ({ name, title, description, group, risk }));
		try {
			if (request.method === "PUT") {
				const input = (await request.json().catch(() => null)) as Grants | null;
				if (!input || !Array.isArray(input.functions)) return fail(400, "invalid_request", "请求无效");
				await this.#changeGrants((state) => {
					const answered = Boolean(state.request) && state.request?.id === input.answered;
					return {
						all: input.all === true,
						functions: available.map((f) => f.name).filter((name) => input.functions.includes(name)),
						answered: answered ? input.answered : state.answered,
						request: answered ? null : state.request,
					};
				});
				// 网站执行时按自己保存的核对，MofuBot 暂时连不上也不影响收回，重新连接时会再提交。
				await this.syncGrants().catch((error) => this.#report(error, "grants"));
			}
			return reply(200, { functions: [], ...(await permissions.load()), available });
		} catch (error) {
			this.#report(error, "permissions");
			return fail(500, "internal", "没有保存成功");
		}
	}

	#changeGrants(change: (state: GrantState) => GrantState): Promise<void> {
		const run = async () => {
			const { permissions } = this.#options;
			if (permissions) await permissions.save(change((await permissions.load()) ?? { functions: [] }));
		};
		const next = this.#saving.then(run, run);
		this.#saving = next;
		return next;
	}

	/** 核对全部内容，只推送缺失或变化的部分 */
	async sync(): Promise<void> {
		const { source } = this.#options;
		if (!source) return;
		const entries = await source.manifest();
		const { missing } = (await this.#request("POST", "/v1/site/documents/manifest", { entries, allow_empty: true })) as {
			missing: string[];
		};
		for (let i = 0; i < missing.length; i += MAX_DOCUMENTS_PER_PUSH) {
			await this.push(...(await source.documents(missing.slice(i, i + MAX_DOCUMENTS_PER_PUSH))));
		}
	}

	/** 回传需要确认的调用的最终结果 */
	async complete(callId: string, content: unknown): Promise<void> {
		await this.#finish(callId, { status: "ok", content });
	}

	/** 告知用户拒绝了操作 */
	async reject(callId: string): Promise<void> {
		await this.#finish(callId, { status: "rejected" });
	}

	/** 转交一条聊天室消息 */
	async chat(message: ChatIncoming): Promise<void> {
		await this.#request("POST", "/v1/site/chat", message);
	}

	/** 列出一个聊天室里现在能用的命令，用来在输入 / 时提示。结果随插件的安装和设置变化，不要长期保存 */
	async chatCommands(request: ChatCommandsRequest): Promise<ChatCommand[]> {
		const { commands } = (await this.#request("POST", "/v1/site/chat/commands", request)) as { commands: ChatCommand[] };
		return commands;
	}

	/** 保持连接直到 signal 中止，断线后自动重试 */
	async run(signal: AbortSignal): Promise<void> {
		let backoff = 1000;
		while (!signal.aborted) {
			const session = new AbortController();
			const stop = () => session.abort();
			signal.addEventListener("abort", stop, { once: true });
			try {
				await this.#connect(session.signal);
				void this.#syncLoop(session.signal);
				while (!signal.aborted) {
					const { events } = (await this.#request("POST", "/v1/site/events", { wait_seconds: 25, max: 10 }, session.signal)) as {
						events: SiteEvent[];
					};
					backoff = 1000;
					for (const event of events) void this.#dispatch(event);
				}
			} catch (error) {
				if (signal.aborted) return;
				this.#report(error, "connection");
				await sleep(backoff, signal);
				backoff = Math.min(backoff * 2, 60_000);
			} finally {
				session.abort();
				signal.removeEventListener("abort", stop);
			}
		}
	}

	async #connect(signal: AbortSignal): Promise<void> {
		const identity_keys = this.#key
			? [{ id: this.#key.id, public_key: rawPublicKey(this.#key.publicKey).toString("base64") }]
			: [];
		const hello = (await this.#request(
			"PUT",
			"/v1/site",
			{
				...this.#options.site,
				chat_actions: Boolean(this.#options.onAsk),
				songs: Boolean(this.#options.onSong),
				protocol_version: PROTOCOL_VERSION,
				identity_keys,
			},
			signal,
		)) as { site_id: string };
		this.siteId = hello.site_id;
		const functions = [...this.#functions.values()].map(({ spec, page }) => ({ ...spec, target: page ? "page" : "server" }));
		await this.#request("PUT", "/v1/site/functions", { functions }, signal);
		// 旧版本的 MofuBot 没有这个接口，不能因此连不上。
		await this.syncGrants(signal).catch((error) => this.#report(error, "grants"));
	}

	async #syncLoop(signal: AbortSignal): Promise<void> {
		const interval = this.#options.syncIntervalMs ?? 24 * 3600 * 1000;
		while (!signal.aborted) {
			let wait = interval;
			try {
				await this.sync();
			} catch (error) {
				this.#report(error, "sync");
				wait = Math.min(interval, 60_000);
			}
			await sleep(wait, signal);
		}
	}

	async #dispatch(event: SiteEvent): Promise<void> {
		try {
			if (event.type === "call" && event.call) {
				await this.#finish(event.call.id, await this.#execute(event.call));
			} else if (event.type === "chat" && event.chat) {
				await this.#options.onChat?.(event.chat);
			} else if (event.type === "profile" && event.profile) {
				await this.#options.onProfile?.(event.profile);
			} else if (event.type === "grant" && event.grant && this.#options.permissions) {
				const { grant } = event;
				await this.#changeGrants((state) => ({ ...state, request: grant }));
				await this.#options.permissions.onRequest?.(grant);
			} else if (event.type === "song" && event.song && this.#options.onSong) {
				await this.#request("POST", `/v1/site/songs/${event.song.id}/result`, await this.#song(event.song));
			}
		} catch (error) {
			this.#report(error, event.type);
		}
	}

	async #execute(call: NonNullable<SiteEvent["call"]>): Promise<CallResult> {
		const failure = (code: string, message: string): CallResult => ({ status: "error", error: { code, message } });
		const entry = this.#functions.get(call.function);
		if (!entry?.handler) return failure("unknown_function", "网站没有登记该功能");
		const user = call.identity ? this.verifyIdentity(call.identity) : null;
		if (call.identity && !user) return failure("invalid_identity", "用户身份无效或已过期");
		if (Boolean(entry.spec.own) !== Boolean(call.own)) return failure("invalid_call", "调用方式与登记的功能不一致");
		const { grant } = entry.spec;
		// 站长授权过、影响有限的功能直接执行，其余的都要本人确认。
		const asker = grant && entry.spec.risk !== "confirm" ? undefined : call.asker;
		const caller: Caller = {
			user,
			callId: call.id,
			images: call.own ? call.images : undefined,
			asker: grant ? call.asker : undefined,
		};
		if (grant && !user && !call.asker) return failure("login_required", "这项功能只在有人要求时使用");
		if (asker && !this.#options.onAsk) return failure("unavailable", "网站不支持在聊天室里代办");
		if (!asker && !user && !entry.spec.public && !entry.spec.own) return failure("login_required", "该功能需要登录");
		try {
			if (grant) await this.#authorize(caller, entry.spec);
			if (asker) await this.#options.onAsk?.({ ...call, asker }, entry.spec);
			if (asker) return failure("internal", "网站没有请本人确认");
			return { status: "ok", content: (await entry.handler(call.arguments as never, caller)) ?? null };
		} catch (error) {
			if (error instanceof ConfirmationRequired) return { status: "confirmation_required", confirmation: error.confirmation };
			if (error instanceof SiteError) return failure(error.code, error.message);
			this.#report(error, call.function);
			return failure("internal", "网站执行该功能时出错");
		}
	}

	/** 确认站长同意 MofuBot 使用这项功能，提出要求的人也有这项权限 */
	async #authorize(caller: Caller, spec: FunctionSpec): Promise<void> {
		const { permissions } = this.#options;
		const state = await permissions?.load();
		if (!permissions || !state || !(state.all || state.functions.includes(spec.name)))
			throw new SiteError("not_granted", "站长没有授权使用这项功能");
		await permissions.allow(caller, spec);
	}

	async #song(request: SongRequest): Promise<OriginalSong | { error: { code: string; message: string } }> {
		try {
			return (await this.#options.onSong?.(request)) ?? { error: { code: "not_found", message: "没有这首歌" } };
		} catch (error) {
			if (error instanceof SiteError) return { error: { code: error.code, message: error.message } };
			this.#report(error, "song");
			return { error: { code: "internal", message: "网站读取这首歌时出错" } };
		}
	}

	#finish(callId: string, result: CallResult): Promise<unknown> {
		return this.#request("POST", `/v1/site/calls/${callId}/result`, result);
	}

	async #request(method: string, path: string, body: unknown, signal?: AbortSignal): Promise<unknown> {
		const timeout = AbortSignal.timeout(60_000);
		const response = await fetch(this.#options.endpoint + path, {
			method,
			headers: { authorization: `Bearer ${this.#options.siteKey}`, "content-type": "application/json" },
			body: JSON.stringify(body),
			signal: signal ? AbortSignal.any([signal, timeout]) : timeout,
		});
		if (response.status === 204) return undefined;
		const data = await response.json().catch(() => undefined);
		if (!response.ok) {
			throw new SiteError(
				data?.error?.code ?? "http_error",
				data?.error?.message ?? `${method} ${path}: HTTP ${response.status}`,
			);
		}
		return data;
	}

	#report(error: unknown, context: string): void {
		(this.#options.onError ?? ((e, c) => console.warn(`[mofubot] ${c}:`, e)))(error, context);
	}
}

/** 浏览器会如实说明请求来自哪里，都没有时不是浏览器发出的，不会被别的网页利用 */
function sameOrigin(request: Request): boolean {
	const site = request.headers.get("sec-fetch-site");
	if (site) return site === "same-origin" || site === "none";
	const origin = request.headers.get("origin");
	return !origin || URL.parse(origin)?.host === (request.headers.get("host") ?? new URL(request.url).host);
}

/** Ed25519 的 SPKI 编码末尾 32 字节就是原始公钥 */
function rawPublicKey(key: KeyObject): Buffer {
	return key.export({ type: "spki", format: "der" }).subarray(-32);
}

function sleep(ms: number, signal: AbortSignal): Promise<void> {
	return new Promise((resolve) => {
		if (signal.aborted) return resolve();
		const done = () => {
			clearTimeout(timer);
			signal.removeEventListener("abort", done);
			resolve();
		};
		const timer = setTimeout(done, ms);
		signal.addEventListener("abort", done, { once: true });
	});
}
