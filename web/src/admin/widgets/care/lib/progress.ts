import type { UpdaterStatus } from "#admin/entities/service/model/types.ts";

const SEMVER = /^v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?$/;

/** 比较两个语义化版本号，a >= b 时返回 true；无法解析时返回 false 避免误判。 */
export function versionAtLeast(current: string, target: string): boolean {
	const a = SEMVER.exec(current.trim());
	const b = SEMVER.exec(target.trim());
	if (!a || !b) return false;
	for (let i = 1; i <= 3; i++) {
		const diff = Number(a[i]) - Number(b[i]);
		if (diff !== 0) return diff > 0;
	}
	const preA = a[4] ?? "";
	const preB = b[4] ?? "";
	if (preA === preB) return true;
	if (!preA) return true;
	if (!preB) return false;
	return preA.localeCompare(preB, "en", { numeric: true }) >= 0;
}

/**
 * 与当前正在运行的 MofuBot 版本对账：
 * 若旧更新器或大库迁移导致误报 failed/卡在 updating，但实际已运行目标版本或更高版本，则视为已完成。
 */
export function reconcileStatus(currentVersion: string, status?: UpdaterStatus | null): UpdaterStatus | undefined {
	if (!status) return undefined;
	if (
		status.target_version &&
		(status.state === "failed" || status.state === "updating") &&
		versionAtLeast(currentVersion, status.target_version)
	) {
		return {
			...status,
			state: "succeeded",
			stage: "done",
			progress: 100,
		};
	}
	return status;
}

export type UpdateStepId = "pulling" | "verifying" | "recreating" | "starting";

export const UPDATE_STEP_ORDER = (): UpdateStepId[] => ["pulling", "verifying", "recreating", "starting"];

export const UPDATE_STEP_LABELS: Record<UpdateStepId, string> = {
	pulling: "拉取镜像",
	verifying: "核验版本",
	recreating: "重建容器",
	starting: "启动就绪",
};

/** 推断当前所处阶段索引（0..3，4 表示全部完成），兼容未返回 stage 字段的旧版更新器。 */
export function stageIndex(status?: UpdaterStatus, restarting = false): number {
	if (restarting) return 3;
	switch (status?.stage) {
		case "pulling":
			return 0;
		case "verifying":
			return 1;
		case "recreating":
			return 2;
		case "starting":
			return 3;
		case "cleaning":
		case "done":
			return 4;
	}
	// 兼容旧版更新器仅返回中文 message 的情况，用 Unicode 转义避免受界面语言切换影响。
	const msg = status?.message ?? "";
	if (/\u5c31\u7eea|\u542f\u52a8\u65b0\u5bb9\u5668/.test(msg)) return 3;
	if (/\u91cd\u5efa|\u505c\u6b62\u65e7\u5bb9\u5668/.test(msg)) return 2;
	if (/\u6838\u9a8c/.test(msg)) return 1;
	return 0;
}

/** 计算当前进度条百分比（0..100），无法确定时返回 null 回退为条纹进度条。 */
export function effectiveProgress(status: UpdaterStatus | undefined, restarting: boolean, restartSeconds: number): number | null {
	if (status?.state === "succeeded") return 100;
	if (restarting) {
		const base = typeof status?.progress === "number" ? Math.max(88, status.progress) : 88;
		return Math.min(97, Math.max(base, 88 + Math.floor(restartSeconds / 15)));
	}
	if (typeof status?.progress === "number" && Number.isFinite(status.progress)) {
		return Math.max(0, Math.min(100, Math.round(status.progress)));
	}
	return null;
}
