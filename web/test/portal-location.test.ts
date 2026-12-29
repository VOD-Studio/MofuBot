import assert from "node:assert/strict";
import { test } from "node:test";
import { arrival, spotOf } from "#portal/shared/location.ts";

const code = "issued-in-private";
const to = "/moderation/room~platform%3Atg1%3A-100/cases?name=%E5%B0%8F%E6%98%8E&kind=appeal";
const ticket = new URLSearchParams({ login: code, to }).toString();
const telegram = new URLSearchParams({ tgWebAppData: "user=%7B%7D&login=spoofed", tgWebAppVersion: "9.0" }).toString();

test("浏览器和 Telegram WebView 都打开原来的群与应用路由", () => {
	for (const hash of [`#${ticket}`, `#${ticket}&${telegram}`, `#${telegram}#${ticket}`]) {
		const entered = arrival(hash);
		assert.deepEqual(entered, { code, to });
		assert.deepEqual(spotOf(entered?.to ?? ""), {
			plugin: "moderation",
			ui: "room",
			room: "platform:tg1:-100",
			route: { path: "/cases", query: { name: "小明", kind: "appeal" } },
		});
	}
});

test("Telegram 启动数据、重复票据和应用内普通参数都不能触发登录", () => {
	assert.equal(arrival(`#${telegram}`), undefined);
	assert.equal(arrival(`#${ticket}&login=spoofed`), undefined);
	assert.equal(arrival("#/moderation/room/cases?name=alice&login=note"), undefined);
});
