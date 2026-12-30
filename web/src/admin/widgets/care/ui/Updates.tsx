import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import type {
	AvailableRelease,
	PreMigrateBackup,
	ServiceStatus,
	UpdateOverview,
	UpdaterInfo,
	UpdaterStatus,
} from "#admin/entities/service/model/types.ts";
import { api, Unauthorized } from "#admin/shared/api/client.ts";
import { queryClient, read, refresh } from "#admin/shared/api/query.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button, ButtonAway } from "#admin/shared/ui/button.tsx";
import { Copyable } from "#admin/shared/ui/copy.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint, Problem, Skeleton, Tag } from "#admin/shared/ui/display.tsx";
import { expire, toast } from "#admin/shared/ui/feedback.tsx";
import { Check } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { date, size } from "#common/format.ts";
import {
	effectiveProgress,
	reconcileStatus,
	stageIndex,
	UPDATE_STEP_LABELS,
	UPDATE_STEP_ORDER,
	versionAtLeast,
} from "../lib/progress.ts";

/** 收集从当前版本升到目标版本之间所有版本的升级提醒，避免跨版本升级漏看提示 */
function noticesUntil(releases: AvailableRelease[], target: AvailableRelease) {
	const index = releases.findIndex((r) => r.version === target.version);
	if (index < 0) return target.notices && target.notices.length > 0 ? [{ version: target.version, items: target.notices }] : [];
	const out: { version: string; items: string[] }[] = [];
	for (const r of releases.slice(index)) {
		if (r.relation !== "newer") break;
		if (r.prerelease && !target.prerelease) continue;
		if (r.notices && r.notices.length > 0) out.push({ version: r.version, items: r.notices });
	}
	return out;
}

/**
 * 手动升级只给出拉取镜像的命令。容器名、数据卷（Compose 会按项目加前缀）、环境变量和网络都因部署而异，
 * 在这里拼 `docker run` 会丢掉这些配置并可能挂上一个空数据卷，所以重建交给原来的部署方式。
 */
function upgradeCommand(release: AvailableRelease) {
	const ref = release.image || `ghcr.io/vod-studio/mofubot:${release.version}`;
	return `docker pull ${ref}`;
}

export function Updates({ currentVersion }: { currentVersion: string }) {
	const { data, isPending } = useQuery({ ...read<UpdateOverview>("updates"), staleTime: 60_000, meta: { quiet: true } });
	const [showOthers, setShowOthers] = useState(false);
	const [showBeta, setShowBeta] = useState(false);
	const [manualFor, setManualFor] = useState<AvailableRelease | null>(null);
	const [confirmFor, setConfirmFor] = useState<AvailableRelease | null>(null);
	const [live, setLive] = useState<UpdaterStatus | null>(null);
	const [waitingFrom, setWaitingFrom] = useState<string | null>(null);
	const [restartSince, setRestartSince] = useState<number | null>(null);
	const [restartSeconds, setRestartSeconds] = useState(0);

	const effectiveVersion = data?.current || currentVersion;
	const activeStatus = reconcileStatus(effectiveVersion, live ?? data?.updater.status);
	const isUpdating = waitingFrom !== null || activeStatus?.state === "updating";
	const restarting = restartSince !== null;

	// 重启期间每秒更新已等待时长，即使主服务短暂离线也能明确看到正在迁移/启动。
	useEffect(() => {
		if (restartSince === null) {
			setRestartSeconds(0);
			return;
		}
		const updateElapsed = () => setRestartSeconds(Math.max(1, Math.floor((Date.now() - restartSince) / 1000)));
		updateElapsed();
		const timer = setInterval(updateElapsed, 1000);
		return () => clearInterval(timer);
	}, [restartSince]);

	// 正在更新时轮询更新器进度与服务版本，容器重启期间静默等待，换上新版后自动刷新页面数据。
	useEffect(() => {
		if (!isUpdating) return;
		let stopped = false;
		const initial = waitingFrom ?? effectiveVersion;
		const finishWithVersion = async (ver: string) => {
			setWaitingFrom(null);
			setLive(null);
			setRestartSince(null);
			toast(`已经更新到 ${ver}`);
			await refresh();
		};
		const tick = async () => {
			if (stopped) return;
			try {
				const st = await api<ServiceStatus>("GET", "status");
				if (stopped) return;
				setRestartSince(null);
				if (st.version && initial && st.version !== initial) {
					await finishWithVersion(st.version);
					return;
				}
			} catch (error) {
				if (stopped) return;
				// 通过站点一次性登录码进入的会话存在内存里，新容器启动后会返回 401；这说明新容器已上线。
				if (error instanceof Unauthorized && waitingFrom !== null) {
					setWaitingFrom(null);
					setLive(null);
					setRestartSince(null);
					toast("服务已重启，请重新进入后台确认新版本");
					expire();
					return;
				}
				// 容器停机重建或大库迁移期间 502 / 断连属于正常切换过程。
				setRestartSince((since) => since ?? Date.now());
				return;
			}
			try {
				const info = await api<UpdaterInfo>("GET", "updates/status");
				if (stopped || !info.status) return;
				const next = reconcileStatus(effectiveVersion, info.status);
				if (!next) return;
				setLive(next);
				if (next.state === "succeeded") {
					await finishWithVersion(next.target_version || effectiveVersion);
					return;
				}
				if (next.state === "failed") {
					// 报告失败前再核对一次实际运行版本，避免就绪超时瞬间的误报覆盖已成功的升级。
					try {
						const st = await api<ServiceStatus>("GET", "status");
						if (
							!stopped &&
							st.version &&
							((initial && st.version !== initial) || (next.target_version && versionAtLeast(st.version, next.target_version)))
						) {
							await finishWithVersion(st.version);
							return;
						}
					} catch {
						// 忽略二次核对的瞬时错误，按原状态展示。
					}
					setWaitingFrom(null);
					setRestartSince(null);
					await refresh("updates");
				}
			} catch (error) {
				if (stopped) return;
				if (error instanceof Unauthorized && waitingFrom !== null) {
					setWaitingFrom(null);
					setLive(null);
					setRestartSince(null);
					toast("服务已重启，请重新进入后台确认新版本");
					expire();
					return;
				}
				setRestartSince((since) => since ?? Date.now());
			}
		};
		void tick();
		const timer = setInterval(() => void tick(), 1_500);
		return () => {
			stopped = true;
			clearInterval(timer);
		};
	}, [isUpdating, waitingFrom, effectiveVersion]);

	const releases = data?.releases ?? [];
	const latest = data?.latest ? releases.find((r) => r.version === data.latest) : undefined;
	const newerOthers = releases.filter((r) => r.relation === "newer" && r !== latest && (showBeta || !r.prerelease));
	const hasAnyBeta = releases.some((r) => r.relation === "newer" && r.prerelease);
	const backups = data?.pre_migrate_backups ?? [];

	const hint = isPending
		? "正在读取版本信息"
		: !data?.check_enabled
			? "已经关闭远端版本检查"
			: data.latest
				? `发现新版本 ${data.latest}`
				: data.checked_at
					? `已经是最新，上次检查是 ${date(data.checked_at)}`
					: "还没有检查过更新";

	const checkNow = async () => {
		const next = await api<UpdateOverview>("POST", "updates/check");
		queryClient.setQueryData(["updates"], next);
		await refresh("status");
		toast(next.latest ? `发现新版本 ${next.latest}` : "已经是最新");
	};

	const startUpdate = async (release: AvailableRelease) => {
		const started = await api<UpdaterStatus>("POST", "updates/apply", { version: release.version });
		setLive(started);
		setRestartSince(null);
		setWaitingFrom(effectiveVersion);
		toast(`已经开始更新到 ${release.version}`);
	};

	const latestNotices = latest ? noticesUntil(releases, latest) : [];

	return (
		<>
			<Card
				tone="sky"
				tape
				icon="upload"
				title="版本与更新"
				hint={hint}
				actions={
					data?.check_enabled && (
						<Button icon="refresh" onClick={checkNow}>
							检查更新
						</Button>
					)
				}
			>
				{isPending ? (
					<Skeleton className="h-24 w-full rounded-3xl" />
				) : (
					<>
						{data?.check_error && <Problem>{data.check_error}</Problem>}
						{data?.updater.configured && data.updater.error && <Problem>{data.updater.error}</Problem>}

						{activeStatus && (activeStatus.state === "updating" || activeStatus.state === "failed") && (
							<UpdateProgressCard status={activeStatus} restarting={restarting} restartSeconds={restartSeconds} />
						)}

						{latest ? (
							<div className="flex flex-col gap-3 rounded-3xl bg-paper p-4">
								<div className="flex flex-wrap items-center justify-between gap-2">
									<div className="flex flex-wrap items-center gap-2">
										<b className="font-cute text-xl">{latest.version}</b>
										<Tag tone="mint">最新稳定版</Tag>
										{latest.date && <span className="text-mut text-sm">{latest.date}</span>}
									</div>
									<div className="flex flex-wrap items-center gap-2">
										{latest.url && (
											<ButtonAway kind="plain" href={latest.url}>
												发布页
											</ButtonAway>
										)}
										{data?.updater.configured ? (
											<Button kind="primary" disabled={isUpdating} onClick={() => setConfirmFor(latest)}>
												更新到 {latest.version}
											</Button>
										) : (
											<Button kind="primary" onClick={() => setManualFor(latest)}>
												查看升级命令
											</Button>
										)}
									</div>
								</div>
								{latestNotices.length > 0 && <NoticesBox groups={latestNotices} />}
								{latest.sections && latest.sections.length > 0 && <ReleaseNotes sections={latest.sections} />}
							</div>
						) : (
							<p className="text-sm">当前运行的是 {data?.current || currentVersion}，没有发现更高的正式版本。</p>
						)}

						{(newerOthers.length > 0 || hasAnyBeta) && (
							<div className="flex flex-col gap-2.5">
								<div className="flex flex-wrap items-center justify-between gap-2">
									<Button kind="plain" onClick={() => setShowOthers((v) => !v)}>
										{showOthers ? "收起其他版本" : "选择其他版本"}
									</Button>
									{showOthers && hasAnyBeta && <Check label="也列出测试版" value={showBeta} onChange={setShowBeta} />}
								</div>
								{showOthers && newerOthers.length > 0 && (
									<ul className="flex flex-col gap-2">
										{newerOthers.map((r) => (
											<li
												key={r.version}
												className="flex flex-wrap items-center justify-between gap-2 rounded-2xl bg-paper px-4 py-2.5"
											>
												<div className="min-w-0 flex-1">
													<div className="flex flex-wrap items-center gap-2">
														<b className="font-semibold">{r.version}</b>
														{r.prerelease && <Tag tone="lemon">测试版</Tag>}
														{r.notices && r.notices.length > 0 && <Tag tone="pink">有升级提醒</Tag>}
														{r.date && <span className="text-mut text-sm">{r.date}</span>}
													</div>
												</div>
												<div className="flex items-center gap-1.5">
													{r.url && (
														<ButtonAway kind="plain" href={r.url}>
															说明
														</ButtonAway>
													)}
													{data?.updater.configured ? (
														<Button disabled={isUpdating} onClick={() => setConfirmFor(r)}>
															更新
														</Button>
													) : (
														<Button onClick={() => setManualFor(r)}>升级命令</Button>
													)}
												</div>
											</li>
										))}
									</ul>
								)}
							</div>
						)}

						<Hint>
							{data?.updater.configured
								? "升级前会自动保存数据库快照；数据库迁移不可逆，不能直接降级，如需回退请停机从快照恢复。"
								: "还没有配置外部更新器，可以按上面的命令手动更新，或在部署时启用配套的更新器容器。"}
						</Hint>
					</>
				)}
			</Card>

			{backups.length > 0 && <PreMigrateBackups backups={backups} />}

			{confirmFor && (
				<Dialog
					title={`更新到 ${confirmFor.version}`}
					saveLabel="开始更新"
					onClose={() => setConfirmFor(null)}
					onSave={() => startUpdate(confirmFor)}
				>
					<p className="text-sm">
						即将把 MofuBot 从 {data?.current || currentVersion} 更新到 {confirmFor.version}
						。更新期间服务会短暂重启几秒，完成后页面会自动刷新。
					</p>
					{noticesUntil(releases, confirmFor).length > 0 && <NoticesBox groups={noticesUntil(releases, confirmFor)} />}
					<Hint>
						如果新版本包含数据库迁移，启动时会自动先在数据目录的 backups
						文件夹里留一份快照。数据库迁移不可逆，无法在界面直接降级。
					</Hint>
				</Dialog>
			)}

			{manualFor && (
				<Dialog title={`升级到 ${manualFor.version}`} onClose={() => setManualFor(null)}>
					{noticesUntil(releases, manualFor).length > 0 && <NoticesBox groups={noticesUntil(releases, manualFor)} />}
					<p className="text-sm">
						先在服务器上拉取新镜像，再把部署配置里 MofuBot 的镜像改成这个地址，按原来的方式重新创建容器，例如 Compose 部署运行
						docker compose up -d。这样会沿用原有的数据卷、环境变量和网络：
					</p>
					<Copyable text={upgradeCommand(manualFor)} label="复制命令" />
					{manualFor.image && <Hint>固定摘要：{manualFor.image}</Hint>}
				</Dialog>
			)}
		</>
	);
}

function UpdateProgressCard({
	status,
	restarting,
	restartSeconds,
}: {
	status: UpdaterStatus;
	restarting: boolean;
	restartSeconds: number;
}) {
	const pct = effectiveProgress(status, restarting, restartSeconds);
	const currentStep = stageIndex(status, restarting);
	const hasBytes = (status.total_bytes ?? 0) > 0;
	const hasLayers = (status.layers_total ?? 0) > 0;
	const statusText = status.message ? served(status.message) : "正在拉取新镜像";
	const detail = restarting
		? `服务正在重启切换，已等待 ${restartSeconds} 秒`
		: hasBytes && hasLayers
			? `${statusText} · ${size(status.current_bytes ?? 0)} / ${size(status.total_bytes ?? 0)}（${status.layers_done ?? 0}/${status.layers_total ?? 0} 层）`
			: hasBytes
				? `${statusText} · ${size(status.current_bytes ?? 0)} / ${size(status.total_bytes ?? 0)}`
				: hasLayers
					? `${statusText}（${status.layers_done ?? 0}/${status.layers_total ?? 0} 层）`
					: status.message
						? served(status.message)
						: "服务会短暂重启几秒，完成后页面会自动刷新";

	return (
		<div className="flex flex-col gap-3 rounded-3xl bg-paper p-4">
			<div className="flex flex-wrap items-center justify-between gap-2">
				<b className="font-semibold text-[15px]">
					{status.state === "updating"
						? `正在更新到 ${status.target_version ?? ""}`
						: `更新到 ${status.target_version ?? ""} 失败`}
				</b>
				<div className="flex items-center gap-2">
					{status.state === "updating" && pct !== null && (
						<span className="font-cute text-base text-plum tabular-nums">{pct}%</span>
					)}
					{status.url && (
						<ButtonAway kind="plain" href={status.url}>
							查看进度
						</ButtonAway>
					)}
				</div>
			</div>
			{status.state === "updating" ? (
				<>
					<ol className="grid grid-cols-2 gap-1.5 sm:grid-cols-4">
						{UPDATE_STEP_ORDER().map((id, index) => {
							const done = index < currentStep;
							const active = index === currentStep;
							return (
								<li
									key={id}
									className={cn(
										"flex items-center justify-center rounded-2xl px-2.5 py-1.5 text-center text-xs transition-colors",
										done && "bg-mint text-ink",
										active && "bg-sun font-semibold text-plum",
										!done && !active && "bg-off text-mut",
									)}
								>
									{UPDATE_STEP_LABELS[id]}
								</li>
							);
						})}
					</ol>
					<div className="h-3.5 overflow-hidden rounded-full bg-sky">
						{pct !== null ? (
							<span className="block h-full rounded-full bg-hot transition-[width] duration-300" style={{ width: `${pct}%` }} />
						) : (
							<span className="striped packing block h-full rounded-full" />
						)}
					</div>
					<p role="status" className="text-mut text-sm tabular-nums">
						{detail}
					</p>
					{restarting && restartSeconds >= 15 && <Hint>数据库较大时，升级前自动快照与迁移可能需要 1–2 分钟，请耐心等待。</Hint>}
				</>
			) : (
				<Problem>{status.message || "更新器报告失败"}</Problem>
			)}
		</div>
	);
}

function NoticesBox({ groups }: { groups: { version: string; items: string[] }[] }) {
	return (
		<div className="flex flex-col gap-1.5 rounded-2xl bg-lemon px-4 py-3 text-sm">
			<b className="font-semibold">升级提醒</b>
			<ul className="flex list-disc flex-col gap-1 pl-5">
				{groups.flatMap((g) =>
					g.items.map((text, i) => <li key={`${g.version}-${i}`}>{groups.length > 1 ? `${g.version}：${text}` : text}</li>),
				)}
			</ul>
		</div>
	);
}

function ReleaseNotes({ sections }: { sections: NonNullable<AvailableRelease["sections"]> }) {
	const visible = sections.filter((s) => s.title !== "升级提醒");
	if (visible.length === 0) return null;
	return (
		<div className="flex flex-col gap-2 text-sm">
			{visible.map((s) => (
				<div key={s.title} className="flex flex-col gap-1">
					<span className="font-semibold text-mut">{s.title}</span>
					<ul className="flex list-disc flex-col gap-1 pl-5">
						{s.changes.map((line, i) => (
							<li key={i}>{line}</li>
						))}
					</ul>
				</div>
			))}
		</div>
	);
}

function PreMigrateBackups({ backups }: { backups: PreMigrateBackup[] }) {
	return (
		<Card tone="off" title="迁移前自动快照" hint="升级数据库前自动保存在数据目录的 backups 文件夹里，最多保留最近 5 份。">
			<ul className="flex flex-col gap-2">
				{backups.map((b) => (
					<li key={b.name} className="flex flex-wrap items-center justify-between gap-2 rounded-2xl bg-paper px-4 py-2.5 text-sm">
						<div className="min-w-0">
							<code className="wrap-anywhere font-mono text-[13px]">{b.name}</code>
							<div className="text-mut text-xs">
								结构版本 {b.schema_version} · {date(b.created_at)}
							</div>
						</div>
						<span className="shrink-0 tabular-nums text-mut">{size(b.bytes)}</span>
					</li>
				))}
			</ul>
		</Card>
	);
}
