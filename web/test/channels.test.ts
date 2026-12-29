import assert from "node:assert/strict";
import { test } from "node:test";
import {
	channelList,
	channelName,
	channelTag,
	hasMatchingChannel,
	restrictedChannels,
	roomChannel,
	supportsChannelKind,
} from "#admin/entities/plugin/lib/channels.ts";
import type { Plugin } from "#admin/entities/plugin/model/types.ts";
import { excludedByChannel, supportsChannel, usable } from "#admin/features/place-plugins/lib/usable.ts";

const makePlugin = (channels?: string[], rooms: string[] = ["*"], enabled = true): Plugin => ({
	source: "bundled",
	manifest: { id: "demo", name: "Demo", version: "1.0.0", channels },
	settings: { enabled, auto_update: false, beta: false, config: {}, access: "all", sites: [], people: [], rooms },
	state: "running",
	secrets: [],
	capabilities: {},
});

test("渠道声明规范化、显示名称和短标签", () => {
	assert.deepEqual(restrictedChannels(undefined), []);
	assert.deepEqual(restrictedChannels([]), []);
	assert.deepEqual(restrictedChannels(["*"]), []);
	assert.deepEqual(restrictedChannels(["telegram", "*"]), []);
	assert.deepEqual(restrictedChannels([" Telegram ", "web", "site", "qq"]), ["telegram", "site", "qq"]);
	assert.equal(channelName("site"), "网站");
	assert.equal(channelName("web"), "网站");
	assert.equal(channelName("telegram"), "Telegram");
	assert.equal(channelName("weixin"), "微信");
	assert.equal(channelName("api"), "对外接口");
	assert.equal(channelName("custom"), "custom");
	assert.equal(channelList(["telegram", "site"]), "Telegram、网站");
	assert.equal(channelTag(["telegram"]), "仅限 Telegram");
	assert.equal(channelTag(undefined), "");
});

test("按渠道类型、聊天室归属与已接入渠道判断匹配", () => {
	assert.equal(supportsChannelKind(undefined, "site"), true);
	assert.equal(supportsChannelKind(["telegram"], "telegram"), true);
	assert.equal(supportsChannelKind(["telegram"], "site"), false);
	assert.equal(supportsChannelKind(["web"], "site"), true);
	assert.equal(supportsChannelKind(["telegram"], "platform"), true);
	assert.equal(supportsChannelKind(["site"], "platform"), false);

	const platforms = [
		{ id: "tg1", kind: "telegram" },
		{ id: "qq1", kind: "qq" },
	];
	assert.equal(roomChannel("general", platforms), "site");
	assert.equal(roomChannel("platform:tg1:-1001", platforms), "telegram");
	assert.equal(roomChannel("platform:qq1:g1", platforms), "qq");
	assert.equal(roomChannel("platform:unknown:r1", platforms), "platform");

	assert.equal(hasMatchingChannel(undefined, 0, []), true);
	assert.equal(hasMatchingChannel(["telegram"], 1, []), false);
	assert.equal(hasMatchingChannel(["telegram"], 1, [{ kind: "qq" }]), false);
	assert.equal(hasMatchingChannel(["telegram"], 1, [{ kind: "telegram" }]), true);
	assert.equal(hasMatchingChannel(["site"], 1, []), true);
	assert.equal(hasMatchingChannel(["site"], 0, [{ kind: "telegram" }]), false);
});

test("渠道页识别可用插件与因渠道声明被跳过的插件", () => {
	const tgOnly = makePlugin(["telegram"]);
	const universal = makePlugin(undefined);
	const disabled = makePlugin(["telegram"], ["*"], false);

	const siteWhere = { site: "s1" };
	const tgWhere = { site: "s1", platform: "tg1", kind: "telegram" };
	const qqWhere = { site: "s1", platform: "qq1", kind: "qq" };

	assert.equal(supportsChannel(tgOnly.manifest.channels, siteWhere), false);
	assert.equal(usable(tgOnly, siteWhere), false);
	assert.equal(excludedByChannel(tgOnly, siteWhere), true);

	assert.equal(usable(tgOnly, tgWhere), true);
	assert.equal(excludedByChannel(tgOnly, tgWhere), false);

	assert.equal(usable(tgOnly, qqWhere), false);
	assert.equal(excludedByChannel(tgOnly, qqWhere), true);

	assert.equal(usable(universal, siteWhere), true);
	assert.equal(excludedByChannel(universal, siteWhere), false);

	// 停用的插件不出现在“已跳过”提示里
	assert.equal(excludedByChannel(disabled, siteWhere), false);
});
