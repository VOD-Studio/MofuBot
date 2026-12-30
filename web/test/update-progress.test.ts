import assert from "node:assert/strict";
import test from "node:test";
import { effectiveProgress, reconcileStatus, stageIndex, versionAtLeast } from "../src/admin/widgets/care/lib/progress.ts";

test("versionAtLeast 正确比较语义化版本与预发布版", () => {
	assert.equal(versionAtLeast("0.2.39", "0.2.39"), true);
	assert.equal(versionAtLeast("0.2.40", "0.2.39"), true);
	assert.equal(versionAtLeast("0.2.39", "0.2.40"), false);
	assert.equal(versionAtLeast("0.2.39", "0.2.39-rc.1"), true);
	assert.equal(versionAtLeast("0.2.39-rc.1", "0.2.39"), false);
	assert.equal(versionAtLeast("dev", "0.2.39"), false);
});

test("reconcileStatus 在目标版本已上线时把过期的假失败校准为成功", () => {
	const staleFailed = reconcileStatus("0.2.39", {
		state: "failed",
		target_version: "0.2.39",
		message: "等待新容器就绪超时",
	});
	assert.equal(staleFailed?.state, "succeeded");
	assert.equal(staleFailed?.stage, "done");
	assert.equal(staleFailed?.progress, 100);

	const realFailed = reconcileStatus("0.2.38", {
		state: "failed",
		target_version: "0.2.39",
		message: "拉取镜像失败",
	});
	assert.equal(realFailed?.state, "failed");
});

test("stageIndex 与 effectiveProgress 兼顾结构化进度与旧版更新器回退", () => {
	assert.equal(stageIndex({ state: "updating", stage: "pulling" }), 0);
	assert.equal(stageIndex({ state: "updating", stage: "verifying" }), 1);
	assert.equal(stageIndex({ state: "updating", stage: "recreating" }), 2);
	assert.equal(stageIndex({ state: "updating", stage: "starting" }), 3);
	assert.equal(stageIndex({ state: "updating", stage: "cleaning" }), 4);
	// 容器重启失联期间强制进入“启动就绪”阶段并平滑推进进度。
	assert.equal(stageIndex({ state: "updating", stage: "pulling" }, true), 3);
	assert.equal(effectiveProgress({ state: "updating", progress: 42 }, false, 0), 42);
	assert.equal(effectiveProgress({ state: "updating", progress: 82 }, true, 30), 90);
	assert.equal(effectiveProgress({ state: "updating" }, false, 0), null);
	// 旧版更新器无 stage 字段时按消息关键字推断阶段。
	assert.equal(stageIndex({ state: "updating", message: "正在平滑重建容器" }), 2);
	assert.equal(stageIndex({ state: "updating", message: "等待新容器就绪" }), 3);
});
