import assert from "node:assert/strict";
import { test } from "node:test";
import type { Api } from "#widget/features/chat/api/client.ts";
import { Chat, type Message, unanswered } from "#widget/features/chat/model/chat.ts";

const hooks = () => ({ functions: new Map() });

test("移除后迟到的对话不再生效，也不会重新开始收听", async () => {
	let answer: (value: unknown) => void = () => undefined;
	let streams = 0;
	let changes = 0;
	const api = {
		json: () => new Promise((resolve) => (answer = resolve)),
		stream: async () => {
			streams++;
			return true;
		},
	} as unknown as Api;
	const chat = new Chat(api, hooks(), "site", () => changes++);
	const opening = chat.open("c1");
	chat.dispose();
	answer({ messages: [], active: true });
	assert.equal(await opening, false);
	assert.equal(streams, 0);
	assert.equal(changes, 0);
	assert.equal(chat.state.conversationId, "");
});

test("移除后不再安排下一次提醒查询", async (t) => {
	t.mock.timers.enable({ apis: ["setTimeout"] });
	let asked = 0;
	const api = {
		signedIn: async () => true,
		json: async (_: string, path: string) => {
			// 插件的入口和提醒一起查，不影响下一次什么时候查
			if (path !== "/notices") return { screens: [] };
			asked++;
			return { conversation_id: "", next_in: 1 };
		},
	} as unknown as Api;
	const waiting = new Chat(api, hooks(), "site", () => undefined);
	await waiting.checkNotices();
	assert.equal(asked, 1);
	waiting.dispose();
	const late = new Chat(api, hooks(), "site", () => undefined);
	const checking = late.checkNotices();
	late.dispose();
	await checking;
	const before = asked;
	t.mock.timers.tick(86_400_000);
	assert.equal(asked, before);
});

test("还显示着确认卡片的操作：提交途中和没成功时都算，有了结果才不算", async () => {
	let works = false;
	const confirm = async () => {
		if (!works) throw new Error("没有成功");
	};
	const chat = new Chat({} as Api, { ...hooks(), confirm }, "site", () => undefined);
	const card = { id: "k", callId: "k", local: false, title: "删除文章", expires_at: "", state: "waiting" } as const;
	const message: Message = { key: "1", role: "assistant", text: "", steps: [], confirmations: [card], extra: {} };
	chat.state = { ...chat.state, messages: [message] };
	const left = () => chat.state.messages.flatMap(unanswered).length;
	assert.equal(left(), 1);
	const deciding = chat.decide("k", true);
	assert.equal(left(), 1);
	await deciding;
	assert.equal(left(), 1);
	works = true;
	await chat.decide("k", true);
	assert.equal(left(), 0);
	chat.dispose();
});

test("默认内嵌在窗口里打开应用，也可交由宿主弹层打开或关闭", async () => {
	const calls: Array<{ path: string; embed?: boolean }> = [];
	const api = {
		app: async (path: string, options?: { embed?: boolean }) => {
			calls.push({ path, embed: options?.embed });
			return `https://mofubot.test/app/#to=${path}`;
		},
	} as unknown as Api;
	const chat = new Chat(api, hooks(), "site", () => undefined);

	// 无宿主弹层钩子时默认在窗口内嵌打开
	await chat.openApp("/game/guess", { title: "你画我猜" });
	assert.deepEqual(chat.state.app, {
		path: "/game/guess",
		url: "https://mofubot.test/app/#to=/game/guess",
		title: "你画我猜",
	});
	assert.equal(calls[0]?.embed, true);

	// 关闭应用
	chat.closeApp();
	assert.equal(chat.state.app, null);

	// 打开后随重置对话关闭
	await chat.openApp("/game/blocks", { title: "Mofu消消乐" });
	assert.deepEqual(chat.state.app, {
		path: "/game/blocks",
		url: "https://mofubot.test/app/#to=/game/blocks",
		title: "Mofu消消乐",
	});
	chat.reset();
	assert.equal(chat.state.app, null);
	chat.dispose();

	// 宿主提供 openApp 钩子时优先交给顶层弹层宿主
	const delegated: Array<{ path: string; title?: string }> = [];
	const hosted = new Chat(
		api,
		{
			...hooks(),
			openApp: (path, options) => {
				delegated.push({ path, title: options?.title });
			},
		},
		"site",
		() => undefined,
	);
	await hosted.openApp("/pad/board~room-1", { title: "群聊画板" });
	assert.deepEqual(delegated, [{ path: "/pad/board~room-1", title: "群聊画板" }]);
	assert.equal(hosted.state.app, null);
	hosted.dispose();
});
