import assert from "node:assert/strict";
import { test } from "node:test";
import { describe, logsOf, sourceOf } from "#admin/widgets/logs/lib/logs.ts";

const entry = { at: "2026-12-27T08:00:00Z", level: "warn", source: "platform", text: "连接断开，2 秒后重试" } as const;

test("日志分成哪里和经过", () => {
	const names = new Map([["site_1", "半亩植物店"]]);
	assert.deepEqual(describe({ ...entry, about: { platform: "QQ", name: "园艺群", account: "pf_1", error: "密钥无效" } }, names), {
		where: "园艺群",
		what: "连接断开，2 秒后重试：密钥无效",
	});
	assert.deepEqual(describe({ ...entry, text: "生成图片失败", about: { site: "site_1", bytes: "12" } }, names), {
		where: "半亩植物店",
		what: "生成图片失败 bytes=12",
	});
	assert.deepEqual(describe({ ...entry, text: "已启动" }, names), { where: "", what: "已启动" });
});

test("来自哪个部分", () => {
	assert.equal(sourceOf(entry), "渠道");
	assert.equal(sourceOf({ ...entry, source: "" }), "系统");
});

test("读取日志的地址", () => {
	assert.equal(logsOf("all", ""), "logs");
	assert.equal(logsOf("warn", "园艺 群"), "logs?level=warn&q=%E5%9B%AD%E8%89%BA+%E7%BE%A4");
});
