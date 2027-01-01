import assert from "node:assert/strict";
import { execFile, spawn } from "node:child_process";
import { generateKeyPairSync } from "node:crypto";
import { mkdtempSync, rmSync } from "node:fs";
import { createServer as createHttpServer } from "node:http";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, before, test } from "node:test";
import { promisify } from "node:util";
import { ConfirmationRequired, type GrantSite, type GrantsRequest, MofuBot, SiteError } from "../src/index.ts";

/** 用真实的服务端二进制验证，避免两种语言的 SDK 各自理解协议 */
const binary = process.env.MOFUBOT_BIN ?? join(import.meta.dirname, "../../../bin/mofubot");
const siteKey = "test-site-key-0123456789-0123456789";
const adminToken = "test-admin-token-0123456789";
const dir = mkdtempSync(join(tmpdir(), "mofubot-"));
const stop = new AbortController();
let env: NodeJS.ProcessEnv;
let endpoint = "";
let server: ReturnType<typeof spawn>;
let running: Promise<void>;
let bot: MofuBot;

async function until(check: () => Promise<boolean>): Promise<void> {
	for (let i = 0; i < 200; i++) {
		if (await check().catch(() => false)) return;
		await new Promise((resolve) => setTimeout(resolve, 25));
	}
	throw new Error("等待超时");
}

async function admin(path: string, body?: unknown) {
	const response = await fetch(endpoint + path, {
		method: body ? "POST" : "GET",
		headers: { authorization: `Bearer ${adminToken}` },
		body: body ? JSON.stringify(body) : undefined,
	});
	return response.json();
}

before(async () => {
	const probe = createServer();
	await new Promise<void>((resolve) => probe.listen(0, "127.0.0.1", resolve));
	const { port } = probe.address() as { port: number };
	await new Promise((resolve) => probe.close(resolve));
	endpoint = `http://127.0.0.1:${port}`;
	env = {
		...process.env,
		MOFUBOT_ADDR: `127.0.0.1:${port}`,
		MOFUBOT_DATA_DIR: dir,
		MOFUBOT_ADMIN_TOKEN: adminToken,
		MOFUBOT_SITES: `library=${siteKey}`,
	};
	server = spawn(binary, ["serve"], { env, stdio: "inherit" });
	await until(async () => (await fetch(`${endpoint}/healthz`)).ok);

	const { privateKey } = generateKeyPairSync("ed25519");
	const book = {
		id: "book:1",
		type: "book",
		title: "海边的风",
		body: "一本关于灯塔的小说。",
		url: "https://library.example/1",
		updated_at: "2026-01-01T00:00:00Z",
		revision: "1",
	};
	bot = new MofuBot({
		endpoint,
		siteKey,
		identityKey: privateKey.export({ type: "pkcs8", format: "pem" }) as string,
		site: { name: "小镇图书馆", url: "https://library.example", origins: ["https://library.example"] },
		source: { manifest: async () => [{ id: book.id, revision: book.revision }], documents: async () => [book] },
	});
	bot
		.handle(
			{ name: "opening_hours", title: "开放时间", description: "查询开放时间", risk: "read", public: true },
			() => "9:00-18:00",
		)
		.handle({ name: "my_loans", title: "我的借阅", description: "查询本人借阅", risk: "read" }, (_: unknown, { user }) => {
			if (user?.sub === "nobody") throw new SiteError("no_card", "没有借书证");
			return [`${user?.name} 借了《海边的风》`];
		})
		.handle({ name: "renew", title: "续借", description: "续借一本书", risk: "confirm" }, (_: unknown, { callId }) => {
			throw new ConfirmationRequired({ id: callId, title: "确认续借", expires_at: new Date(Date.now() + 60_000).toISOString() });
		});
	running = bot.run(stop.signal);
	await until(async () => (await admin("/v1/admin/sites")).sites[0].documents === 1);
});

after(async () => {
	stop.abort();
	await running;
	const closed = new Promise((resolve) => server.once("exit", resolve));
	server.kill();
	await closed;
	rmSync(dir, { recursive: true });
});

test("通过一致性检查", async () => {
	const { stdout } = await promisify(execFile)(binary, ["check", "library"], { env: { ...env, MOFUBOT_ENDPOINT: endpoint } });
	assert.match(stdout, /符合接入协议/);
});

test("撤销后的身份不能再读取对话", async () => {
	const token = bot.signIdentity({ sub: "1", name: "阿禾", jti: "phone" });
	const read = () =>
		fetch(`${endpoint}/v1/widget/${bot.siteId}/conversations`, { headers: { authorization: `Bearer ${token}` } });
	assert.equal((await read()).status, 200);
	await bot.revokeIdentities("phone");
	assert.equal((await read()).status, 401);
});

test("按调用者身份返回结果，并拒绝伪造身份", async () => {
	const call = (name: string, identity = "") =>
		admin(`/v1/admin/sites/${bot.siteId}/calls`, { function: name, arguments: {}, identity });
	const token = bot.signIdentity({ sub: "1", name: "阿禾" });
	assert.deepEqual((await call("my_loans", token)).content, ["阿禾 借了《海边的风》"]);
	assert.equal((await call("my_loans")).error.code, "login_required");
	assert.equal((await call("my_loans", bot.signIdentity({ sub: "nobody", name: "x" }))).error.code, "no_card");
	const [head, , signature] = token.split(".");
	const forged = Buffer.from(JSON.stringify({ sub: "2", aud: "mofubot", exp: 9e9, jti: "x" })).toString("base64url");
	assert.equal((await call("my_loans", `${head}.${forged}.${signature}`)).error.code, "invalid_identity");
	assert.equal((await call("renew", token)).status, "confirmation_required");
});

test("网站续办时只读到本站的聊天开关和指挥限制", async () => {
	const { chat } = await admin(`/v1/admin/sites/${bot.siteId}/settings`);
	assert.deepEqual(await bot.chatPolicy(), {
		enabled: chat.enabled,
		admins_only: chat.admins_only,
		peer_admins_only: chat.peer_admins_only ?? {},
	});
});

test("列出聊天室里能用的命令", async () => {
	const quiet = async (direct: boolean) =>
		(await bot.chatCommands({ room: { id: "r1", direct } })).find((command) => command.name === "quiet");
	assert.deepEqual((await quiet(false))?.aliases, ["安静"]);
	assert.equal((await quiet(false))?.requires_mention, true);
	assert.equal((await quiet(true))?.requires_mention, undefined);
	await assert.rejects(bot.chatCommands({ room: { id: "" } }), SiteError);
});

// 服务端只在真的有人点歌时才发出请求，因此这里直接扮演它。
test("有人点歌时提供原曲，没有时说明原因", async () => {
	const requests = [
		{ id: "song_1", title: "雨天" },
		{ id: "song_2", title: "雪天" },
	];
	const received: Record<string, unknown> = {};
	const stopSongs = new AbortController();
	const fake = createHttpServer(async (request, response) => {
		let body = "";
		for await (const chunk of request) body += chunk;
		received[request.url ?? ""] = JSON.parse(body);
		response.setHeader("content-type", "application/json");
		if (request.url === "/v1/site") response.end(JSON.stringify({ site_id: "s1" }));
		else if (request.url === "/v1/site/events")
			response.end(JSON.stringify({ events: requests.splice(0).map((song) => ({ type: "song", song })) }));
		else response.writeHead(204).end();
	});
	await new Promise<void>((resolve) => fake.listen(0, "127.0.0.1", resolve));
	const address = fake.address();
	assert.ok(address && typeof address !== "string");
	const site = new MofuBot({
		endpoint: `http://127.0.0.1:${address.port}///`,
		siteKey,
		site: { name: "唱片店", url: "https://records.example", origins: [] },
		onSong: async ({ title }) => (title === "雨天" ? { title, audio: "data:audio/mpeg;base64,AAAA" } : null),
	});
	const done = site.run(stopSongs.signal);
	await until(async () => "/v1/site/songs/song_1/result" in received && "/v1/site/songs/song_2/result" in received);
	stopSongs.abort();
	await done;
	fake.closeAllConnections();
	await new Promise((resolve) => fake.close(resolve));
	assert.equal((received["/v1/site"] as { songs: boolean }).songs, true);
	assert.deepEqual(received["/v1/site/songs/song_1/result"], { title: "雨天", audio: "data:audio/mpeg;base64,AAAA" });
	assert.deepEqual(received["/v1/site/songs/song_2/result"], { error: { code: "not_found", message: "没有这首歌" } });
});

test("同一个聊天室的发言按顺序交给网站", async () => {
	const chats = [
		{ id: "a", room_id: "r1", text: "第一句" },
		{ id: "b", room_id: "r1", text: "第二句" },
		{ id: "c", room_id: "r2", text: "别的聊天室" },
	];
	const stopChats = new AbortController();
	const fake = createHttpServer(async (request, response) => {
		for await (const _ of request);
		response.setHeader("content-type", "application/json");
		if (request.url === "/v1/site") response.end(JSON.stringify({ site_id: "s1" }));
		else if (request.url === "/v1/site/events")
			response.end(JSON.stringify({ events: chats.splice(0).map((chat) => ({ type: "chat", chat })) }));
		else response.writeHead(204).end();
	});
	await new Promise<void>((resolve) => fake.listen(0, "127.0.0.1", resolve));
	const address = fake.address();
	assert.ok(address && typeof address !== "string");
	const seen: string[] = [];
	const site = new MofuBot({
		endpoint: `http://127.0.0.1:${address.port}`,
		siteKey,
		site: { name: "花店", url: "https://plants.example", origins: [] },
		onChat: async ({ id }) => {
			if (id === "a") await new Promise((resolve) => setTimeout(resolve, 50));
			seen.push(id);
		},
	});
	const done = site.run(stopChats.signal);
	await until(async () => seen.length === 3);
	stopChats.abort();
	await done;
	fake.closeAllConnections();
	await new Promise((resolve) => fake.close(resolve));
	assert.deepEqual(seen, ["c", "a", "b"]);
});

// 只有模型决定使用时服务端才会调用，因此同样直接扮演它。
test("执行随聊天消息提供的功能", async () => {
	const asker = { room_id: "r1", message_id: "m1" };
	const calls = ["room_redact", "room_ask", "room_deny"].map((name) => ({
		id: `call_${name}`,
		function: name,
		arguments: { target: "m0" },
		asker,
		expires_at: new Date(Date.now() + 60_000).toISOString(),
	}));
	const received: Record<string, unknown> = {};
	const stopCalls = new AbortController();
	const fake = createHttpServer(async (request, response) => {
		let body = "";
		for await (const chunk of request) body += chunk;
		received[request.url ?? ""] = JSON.parse(body);
		response.setHeader("content-type", "application/json");
		if (request.url === "/v1/site") response.end(JSON.stringify({ site_id: "s1" }));
		else if (request.url === "/v1/site/events")
			response.end(JSON.stringify({ events: calls.splice(0).map((call) => ({ type: "call", call })) }));
		else response.writeHead(204).end();
	});
	await new Promise<void>((resolve) => fake.listen(0, "127.0.0.1", resolve));
	const address = fake.address();
	assert.ok(address && typeof address !== "string");
	const confirmation = { id: "c1", title: "申请权限", approver: "对方站长", expires_at: "2099-01-01T00:00:00Z" };
	const site = new MofuBot({
		endpoint: `http://127.0.0.1:${address.port}`,
		siteKey,
		site: { name: "花店", url: "https://plants.example", origins: [] },
		onChatFunction: async (call) => {
			assert.deepEqual(call.asker, asker);
			if (call.function === "room_ask") throw new ConfirmationRequired(confirmation);
			if (call.function === "room_deny") throw new SiteError("forbidden", "你不能用这项功能");
			return { done: true };
		},
	});
	const done = site.run(stopCalls.signal);
	const result = (name: string) => received[`/v1/site/calls/call_${name}/result`];
	await until(async () => Boolean(result("room_redact") && result("room_ask") && result("room_deny")));
	assert.deepEqual(result("room_ask"), { status: "confirmation_required", confirmation });
	const personal = { id: "c2", title: "本人确认", expires_at: confirmation.expires_at };
	await site.awaitAsker("call_room_ask", personal);
	assert.deepEqual(result("room_ask"), { status: "confirmation_required", confirmation: personal });
	await site.fail("call_room_ask", new SiteError("expired", "原消息已过期"));
	stopCalls.abort();
	await done;
	fake.closeAllConnections();
	await new Promise((resolve) => fake.close(resolve));
	assert.deepEqual(result("room_redact"), { status: "ok", content: { done: true } });
	assert.deepEqual(result("room_ask"), { status: "error", error: { code: "expired", message: "原消息已过期" } });
	assert.deepEqual(result("room_deny"), { status: "error", error: { code: "forbidden", message: "你不能用这项功能" } });
});

test("后台查询、申请和管理其他网站的权限", async () => {
	const requests: Omit<GrantsRequest, "expires_at">[] = [
		{ id: "grants_1", action: "list" },
		{ id: "grants_2", action: "request", site: "b.example", all: true },
		{ id: "grants_3", action: "room", site: "b.example", room_id: "r1" },
		{ id: "grants_4", action: "withdraw_room", site: "b.example", room_id: "r1" },
		{ id: "grants_5", action: "release", site: "b.example", room_id: "r1", functions: ["member.kick"] },
		{ id: "grants_6", action: "pause", site: "b.example", functions: ["member.kick"] },
		{ id: "grants_7", action: "resume", site: "b.example", functions: ["member.kick"] },
	];
	const received: Record<string, unknown> = {};
	const stopGrants = new AbortController();
	const fake = createHttpServer(async (request, response) => {
		let body = "";
		for await (const chunk of request) body += chunk;
		received[request.url ?? ""] = JSON.parse(body);
		response.setHeader("content-type", "application/json");
		if (request.url === "/v1/site") response.end(JSON.stringify({ site_id: "s1" }));
		else if (request.url === "/v1/site/events") {
			const expires_at = new Date(Date.now() + 60_000).toISOString();
			response.end(
				JSON.stringify({ events: requests.splice(0).map((grants) => ({ type: "grants", grants: { ...grants, expires_at } })) }),
			);
		} else response.writeHead(204).end();
	});
	await new Promise<void>((resolve) => fake.listen(0, "127.0.0.1", resolve));
	const address = fake.address();
	assert.ok(address && typeof address !== "string");
	const peer: GrantSite = {
		id: "b.example",
		name: "小镇广播",
		can_release: true,
		can_pause: true,
		functions: [
			{
				name: "member.kick",
				title: "移出成员",
				category: "群管理",
				ask: "room_admin",
				revision: "v2",
				approval: true,
				delegation: true,
				delegated: true,
				granted: true,
				grant_scope: "site",
				paused: true,
			},
		],
	};
	const room: GrantSite = {
		...peer,
		room_id: "r1",
		functions: peer.functions.map((f) => ({ ...f, grant_scope: "room", room_granted: true, paused: false, site_paused: true })),
	};
	const site = new MofuBot({
		endpoint: `http://127.0.0.1:${address.port}`,
		siteKey,
		site: { name: "书店", url: "https://books.example", origins: [] },
		onGrants: async ({ action, site, room_id, functions }) => {
			if (action === "list") return [peer];
			if (site === "b.example" && room_id === "r1") {
				if (action === "room") return [room];
				if (action === "withdraw_room" || (action === "release" && functions?.join() === "member.kick")) return [];
			}
			if (site === "b.example" && !room_id && (action === "pause" || action === "resume") && functions?.join() === "member.kick")
				return [];
			throw new SiteError("peer_not_allowed", "对方没有开放权限");
		},
	});
	const done = site.run(stopGrants.signal);
	await until(async () => [1, 2, 3, 4, 5, 6, 7].every((id) => `/v1/site/grants/grants_${id}/result` in received));
	stopGrants.abort();
	await done;
	fake.closeAllConnections();
	await new Promise((resolve) => fake.close(resolve));
	assert.equal((received["/v1/site"] as { grants: boolean }).grants, true);
	assert.deepEqual(received["/v1/site/grants/grants_1/result"], { sites: [peer] });
	assert.deepEqual(received["/v1/site/grants/grants_3/result"], { sites: [room] });
	for (const id of [4, 5, 6, 7]) assert.deepEqual(received[`/v1/site/grants/grants_${id}/result`], { sites: [] });
	assert.deepEqual(received["/v1/site/grants/grants_2/result"], {
		error: { code: "peer_not_allowed", message: "对方没有开放权限" },
	});
});

test("站内聊天支持登记文件能力并双向收发文件，也能停下和答复", async () => {
	const received: Record<string, unknown> = {};
	const outgoing: unknown[] = [];
	const stopFiles = new AbortController();
	const replyFile = { name: "summary.txt", data: "data:text/plain;base64,ZG9uZQ==" };
	let sent = false;
	const fake = createHttpServer(async (request, response) => {
		let body = "";
		for await (const chunk of request) body += chunk;
		received[request.url ?? ""] = JSON.parse(body);
		response.setHeader("content-type", "application/json");
		if (request.url === "/v1/site") response.end(JSON.stringify({ site_id: "s1" }));
		else if (request.url === "/v1/site/events") {
			const events = sent ? [] : [{ type: "chat", chat: { id: "c1", room_id: "r1", text: "", file: replyFile } }];
			sent = true;
			response.end(JSON.stringify({ events }));
		} else response.writeHead(204).end();
	});
	await new Promise<void>((resolve) => fake.listen(0, "127.0.0.1", resolve));
	const address = fake.address();
	assert.ok(address && typeof address !== "string");
	const site = new MofuBot({
		endpoint: `http://127.0.0.1:${address.port}`,
		siteKey,
		site: { name: "书店", url: "https://books.example", origins: [], files: true },
		onChat: async (message) => {
			outgoing.push(message);
		},
	});
	const done = site.run(stopFiles.signal);
	await until(async () => outgoing.length === 1);
	await site.chat({
		room: { id: "r1", name: "闲聊" },
		peer: "b.example",
		function_notes: "对方暂未开放群管理功能",
		message: {
			id: "m1",
			sender: { id: "u1", name: "小明" },
			text: "请看附件",
			files: [{ name: "note.txt", data: "data:text/plain;base64,aGk=" }],
			sent_at: "2026-01-01T00:00:00Z",
		},
	});
	await site.stopChat({ room_id: "r1", id: "c1" });
	await site.nextChat({ room_id: "r1", message_id: "m2" });
	await site.decideChat("ap/1", { room_id: "r1", user_id: "u1", decision: "once" });
	stopFiles.abort();
	await done;
	fake.closeAllConnections();
	await new Promise((resolve) => fake.close(resolve));
	assert.equal((received["/v1/site"] as { files: boolean }).files, true);
	assert.partialDeepStrictEqual(received["/v1/site/chat"], {
		peer: "b.example",
		function_notes: "对方暂未开放群管理功能",
		message: { files: [{ name: "note.txt", data: "data:text/plain;base64,aGk=" }] },
	});
	assert.deepEqual((outgoing[0] as { file: unknown }).file, replyFile);
	assert.deepEqual(received["/v1/site/chat/stop"], { room_id: "r1", id: "c1" });
	assert.deepEqual(received["/v1/site/chat/next"], { room_id: "r1", message_id: "m2" });
	assert.deepEqual(received["/v1/site/chat/approvals/ap%2F1"], { room_id: "r1", user_id: "u1", decision: "once" });
});

test("说明谁在聊天室里，没有答应时带着原因", async () => {
	const stopRooms = new AbortController();
	const requests = [
		{ id: "room_1", room_id: "r1", user_id: "alice" },
		{ id: "room_2", room_id: "r1", user_id: "eve" },
		{ id: "room_3", room_id: "gone", user_id: "alice" },
	];
	const received: Record<string, unknown> = {};
	const fake = createHttpServer(async (request, response) => {
		let body = "";
		for await (const chunk of request) body += chunk;
		received[request.url ?? ""] = JSON.parse(body);
		response.setHeader("content-type", "application/json");
		if (request.url === "/v1/site") response.end(JSON.stringify({ site_id: "s1" }));
		else if (request.url === "/v1/site/events")
			response.end(JSON.stringify({ events: requests.splice(0).map((room) => ({ type: "room", room })) }));
		else response.writeHead(204).end();
	});
	await new Promise<void>((resolve) => fake.listen(0, "127.0.0.1", resolve));
	const address = fake.address();
	assert.ok(address && typeof address !== "string");
	const site = new MofuBot({
		endpoint: `http://127.0.0.1:${address.port}`,
		siteKey,
		site: { name: "书店", url: "https://books.example", origins: [] },
		onRoom: async ({ room_id, user_id }) => {
			if (room_id === "gone") throw new SiteError("not_found", "没有这个聊天室");
			return user_id === "alice" ? { access: true, manage: true, name: "读书会" } : { access: false };
		},
	});
	const done = site.run(stopRooms.signal);
	await until(async () => [1, 2, 3].every((id) => `/v1/site/rooms/room_${id}/result` in received));
	stopRooms.abort();
	await done;
	fake.closeAllConnections();
	await new Promise((resolve) => fake.close(resolve));
	assert.equal((received["/v1/site"] as { rooms: boolean }).rooms, true);
	assert.deepEqual(received["/v1/site/rooms/room_1/result"], { access: true, manage: true, name: "读书会" });
	assert.deepEqual(received["/v1/site/rooms/room_2/result"], { access: false });
	assert.deepEqual(received["/v1/site/rooms/room_3/result"], {
		access: false,
		error: { code: "not_found", message: "没有这个聊天室" },
	});
});
