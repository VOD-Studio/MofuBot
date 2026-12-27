import assert from "node:assert/strict";
import { test } from "node:test";
import { attach, HostError } from "../../sdk/typescript/src/app.ts";
import { type Message, type Services, type State, serve } from "../src/admin/shared/frame/bridge.ts";
import { partOf } from "../src/admin/shared/tree/route.ts";
import { arrival, hashOf, returning, spotOf } from "../src/portal/shared/location.ts";

const first: State = { lang: "zh-CN", dark: false, route: { path: "/", query: {} }, lead: { width: 0, height: 0 } };

/** 两头接在一起：一头是 MofuBot 的，一头是独立前端用的 SDK */
function joined(services: Partial<Services>, now?: () => number) {
	const { port1, port2 } = new MessageChannel();
	const send = serve(port1, services as Services, now);
	return { host: attach(port2, first), port: port2, send, done: () => port1.close() };
}
const failing = (code: string) => (error: unknown) => error instanceof HostError && error.code === code;

test("独立前端的请求交给对应的方法，错误带着原因回去", async () => {
	const seen: unknown[] = [];
	const { host, done } = joined({
		call: async (method, params) => {
			if (method === "bad") throw new Error("插件说不行");
			return { method, params };
		},
		go: (to, replace) => void seen.push([to, replace]),
		ask: async (question) => question.danger,
		open: async () => true,
	});
	assert.deepEqual(await host.call("add", { n: 1 }), { method: "add", params: { n: 1 } });
	await assert.rejects(host.call("bad"), (error: Error) => failing("failed")(error) && error.message === "插件说不行");
	host.go("/song/1", true);
	assert.equal(await host.ask({ title: "删掉？", label: "删", danger: true }), true);
	assert.deepEqual(seen, [["/song/1", true]]);
	assert.equal(await host.open("https://example.com"), true);
	for (const href of ["http://example.com", "javascript:alert(1)", "//example.com"])
		await assert.rejects(host.open(href), failing("invalid"));
	done();
});

test("不认识的方法、太大和太快的请求不执行", async () => {
	let time = 0;
	let calls = 0;
	const { host, port, done } = joined({ call: async () => ++calls }, () => time);
	const answer = new Promise<Message>((resolve) => port.addEventListener("message", ({ data }) => resolve(data), { once: true }));
	port.postMessage({ id: 99, method: "eval", params: "1" });
	assert.equal(((await answer) as { error: { code: string } }).error.code, "unknown_method");
	await assert.rejects(host.call("add", "x".repeat(257 << 10)), failing("too_large"));
	await Promise.all(Array.from({ length: 58 }, () => host.call("add")));
	await assert.rejects(host.call("add"), failing("too_fast"));
	time += 1000;
	assert.equal(await host.call("add"), 59);
	done();
});

test("推送和环境变化送到独立前端", async () => {
	const { host, send, done } = joined({});
	const heard: unknown[] = [];
	const langs: string[] = [];
	const stop = host.on("song", (data) => heard.push(data));
	host.watch((state) => langs.push(state.lang));
	send({ event: "song", data: 1 });
	send({ state: { ...first, lang: "ja" } });
	await new Promise((resolve) => setTimeout(resolve, 20));
	stop();
	send({ event: "song", data: 2 });
	await new Promise((resolve) => setTimeout(resolve, 20));
	assert.deepEqual([heard, langs, host.state.lang], [[1], ["zh-CN", "ja"], "ja"]);
	done();
});

test("应用的网址和服务端写的一样", () => {
	const spot = { plugin: "music", ui: "queue", room: "群 1/甲~乙", route: { path: "/week/第 1 周", query: { day: "周六" } } };
	// 与 internal/portal 的 Path 相同
	assert.deepEqual(
		spotOf("#/music/queue~%E7%BE%A4%201%2F%E7%94%B2~%E4%B9%99/week/%E7%AC%AC%201%20%E5%91%A8?day=%E5%91%A8%E5%85%AD"),
		spot,
	);
	assert.deepEqual(spotOf(hashOf(spot)), spot);
	assert.deepEqual(spotOf("#/anime/shows"), { plugin: "anime", ui: "shows", room: undefined, route: { path: "/", query: {} } });
	for (const hash of ["", "#/", "#/anime", "#/a/b~%E0"]) assert.equal(spotOf(hash), undefined, hash);
	assert.deepEqual(arrival("#login=abc&to=%2Fanime%2Fshows%3Fday%3D6"), { code: "abc", to: "/anime/shows?day=6" });
	assert.equal(arrival("#/anime/shows"), undefined);
	assert.equal(
		returning("https://a.example/#top", "#/anime/shows?day=6"),
		"https://a.example/#mofubot-app=%2Fanime%2Fshows%3Fday%3D6",
	);
});

test("现在在应用的哪一部分", () => {
	const nav = [
		{ label: "放送", to: "/" },
		{ label: "我的", to: "/mine?tab=all" },
		{ label: "动态", to: "/mine/posts" },
	];
	const at = (path: string) => partOf(nav, path)?.label;
	assert.deepEqual(
		[at("/"), at("/show/1"), at("/mine"), at("/mine/3"), at("/mine/posts/1"), at("/minefield")],
		["放送", "放送", "我的", "我的", "动态", "放送"],
	);
	assert.equal(partOf(undefined, "/"), undefined);
});
