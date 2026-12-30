import assert from "node:assert/strict";
import { test } from "node:test";
import type { CustomCommand } from "#admin/entities/connection/model/types.ts";
import { draftOf, editCommands, MAX_BUTTONS, MAX_COMMANDS } from "#admin/widgets/commands/model/commands.ts";

const command = (name: string): CustomCommand => ({
	...draftOf(),
	name,
	description: "查看下载链接",
	reply: "**下载渠道**\n> 请选择版本",
	buttons: [{ text: "正式版", url: "https://example.com/stable" }],
});

test("新增指令会规范名称、清理空按钮并校验上限与重名", () => {
	const draft = {
		...command("/Download"),
		buttons: [
			{ text: "正式版", url: "https://example.com/stable" },
			{ text: "", url: "" },
		],
	};
	const saved = editCommands([], { kind: "add", draft });
	assert.equal(saved.length, 1);
	assert.equal(saved[0]?.name, "download");
	assert.deepEqual(saved[0]?.buttons, [{ text: "正式版", url: "https://example.com/stable" }]);

	assert.throws(() => editCommands(saved, { kind: "add", draft: command("download") }), /已存在/);
	assert.throws(() => editCommands([], { kind: "add", draft: command("help") }), /内置保留/);
	assert.throws(() => editCommands([], { kind: "add", draft: command("1bad") }), /小写英文字母开头/);
	assert.throws(
		() =>
			editCommands([], {
				kind: "add",
				draft: { ...command("dl"), buttons: [{ text: "坏链接", url: "javascript:alert(1)" }] },
			}),
		/HTTP\(S\)/,
	);
	const manyButtons = Array.from({ length: MAX_BUTTONS + 1 }, (_, i) => ({
		text: `按钮${i}`,
		url: `https://example.com/${i}`,
	}));
	assert.throws(() => editCommands([], { kind: "add", draft: { ...command("dl"), buttons: manyButtons } }), /最多添加/);

	const full = Array.from({ length: MAX_COMMANDS }, (_, i) => command(`cmd_${i}`));
	assert.throws(() => editCommands(full, { kind: "add", draft: command("extra") }), /最多保存/);
});

test("编辑与删除按当前名称定位，防止列表变更后误改其他条目", () => {
	const first = command("download");
	const other = command("rules");
	const updated = editCommands([other, first], {
		kind: "edit",
		name: "download",
		draft: { ...first, name: "dl", description: "新版下载" },
	});
	assert.equal(updated[1]?.name, "dl");
	assert.equal(updated[1]?.description, "新版下载");
	assert.deepEqual(editCommands(updated, { kind: "remove", name: "dl" }), [other]);
	assert.throws(() => editCommands([other], { kind: "remove", name: "dl" }), /已不存在/);
});
