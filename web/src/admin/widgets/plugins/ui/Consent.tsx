import { useState } from "react";
import { channelList } from "#admin/entities/plugin/lib/channels.ts";
import type { Offer, Package, Plugin } from "#admin/entities/plugin/model/types.ts";
import { api, Cancelled } from "#admin/shared/api/client.ts";
import { change, queryClient, read } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { Dialog as BaseDialog, DialogContent, DialogTitle } from "#admin/shared/ui/base/dialog.tsx";
import { Button, ButtonLink } from "#admin/shared/ui/button.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Toggle } from "#admin/shared/ui/field.tsx";
import { date, number, size } from "#common/format.ts";
import { trust } from "../lib/market.ts";
import { changedPowers, powersOf } from "../lib/powers.ts";
import { type UploadProgress, uploadPluginArchive } from "../lib/upload.ts";
import { Ask } from "./Ask.tsx";
import { Powers } from "./Powers.tsx";

/** 要装的：市场里的一个版本，或者选好的文件 */
export type Wanted = { offer: Offer; version: string } | File;

interface Checked {
	wanted: Wanted;
	pack: Package;
	/** 已分片暂存在服务端的上传会话编号，确认安装时直接复用，无需二次上传大包 */
	uploadId?: string;
	/** 已经给了的可选权限 */
	granted: string[];
	/** 后台自己的版本 */
	mofubot: string;
	auto: boolean;
}

interface Uploading {
	name: string;
	progress: UploadProgress;
	cancel: () => void;
}

/**
 * 先看一遍安装包，把要给的权限、会动到的数据说清楚，同意了再装。
 * install 在看完以后就返回，同意以后的事在 dialog 里做
 */
export function useInstall(onInstalled?: (plugin: Plugin) => void) {
	const [checked, setChecked] = useState<Checked>();
	const [uploading, setUploading] = useState<Uploading>();
	const install = async (wanted: Wanted) => {
		let controller: AbortController | undefined;
		if (wanted instanceof File) {
			controller = new AbortController();
			const cancel = () => controller?.abort();
			setUploading({
				name: wanted.name,
				progress: { phase: "uploading", loaded: 0, total: wanted.size, chunksDone: 0, chunksTotal: 0 },
				cancel,
			});
		}
		try {
			const [{ pack, uploadId }, { plugins }, { version }] = await Promise.all([
				wanted instanceof File
					? uploadPluginArchive(wanted, {
							signal: controller?.signal,
							onProgress: (progress) => setUploading((now) => (now ? { ...now, progress } : now)),
						})
					: api<Package>("POST", "market/check", {
							source: wanted.offer.source,
							id: wanted.offer.id,
							version: wanted.version,
						}).then((pack) => ({ pack, uploadId: undefined })),
				queryClient.ensureQueryData(read<{ plugins: Plugin[] }>("plugins")),
				queryClient.ensureQueryData(read<{ version: string }>("status")),
			]);
			setUploading(undefined);
			const now = plugins.find((p) => p.manifest.id === pack.manifest.id);
			setChecked({
				wanted,
				pack,
				uploadId,
				granted: now?.settings.granted ?? [],
				mofubot: version,
				auto: now?.settings.auto_update ?? false,
			});
		} catch (error) {
			setUploading(undefined);
			if (error instanceof Cancelled) return;
			throw error;
		}
	};
	const close = () => {
		const id = checked?.uploadId;
		setChecked(undefined);
		if (id) {
			void api("DELETE", `plugin-uploads/${id}`).catch(() => undefined);
		}
	};
	const dialog = uploading ? (
		<UploadDialog {...uploading} />
	) : (
		checked && (
			<Consent
				{...checked}
				onClose={close}
				onOther={async (version) => {
					if (!(checked.wanted instanceof File)) await install({ ...checked.wanted, version });
				}}
				onInstalled={(plugin) => {
					setChecked(undefined);
					onInstalled?.(plugin);
				}}
			/>
		)
	);
	return [install, dialog] as const;
}

function UploadDialog({ name, progress, cancel }: Uploading) {
	const checking = progress.phase === "checking";
	const percent = progress.total > 0 ? Math.min(100, Math.round((progress.loaded / progress.total) * 100)) : 0;
	return (
		<BaseDialog open onOpenChange={(open) => !open && cancel()}>
			<DialogContent aria-describedby={undefined} onInteractOutside={(e) => e.preventDefault()} className="sm:max-w-md">
				<DialogTitle className="wrap-anywhere px-6 pt-6 pr-18 pb-1">{checking ? "正在检查安装包" : "正在上传安装包"}</DialogTitle>
				<div className="flex flex-col gap-3 px-6 pt-2 pb-3">
					<p className="truncate text-mut text-sm">{name}</p>
					<div className="h-3.5 overflow-hidden rounded-full bg-off">
						{checking ? (
							<span className="striped packing block h-full rounded-full" />
						) : (
							<span
								className="block h-full rounded-full bg-hot transition-[width] duration-200"
								style={{ width: `${percent}%` }}
							/>
						)}
					</div>
					<p role="status" className="text-mut text-sm tabular-nums">
						{checking
							? "上传完成，正在核对清单和权限"
							: progress.chunksTotal > 1
								? `已上传 ${size(progress.loaded)} / ${size(progress.total)}（${percent}%，${progress.chunksDone}/${progress.chunksTotal} 片）`
								: `已上传 ${size(progress.loaded)} / ${size(progress.total)}（${percent}%）`}
					</p>
				</div>
				<footer className="flex justify-end px-6 pt-2 pb-[max(--spacing(6),env(safe-area-inset-bottom))]">
					<Button onClick={cancel}>取消</Button>
				</footer>
			</DialogContent>
		</BaseDialog>
	);
}

/** 两个版本号谁新，分不出来时当成更新 */
const older = (a: string, b: string) => a.localeCompare(b, "en", { numeric: true }) < 0;

function Consent({
	wanted,
	pack,
	uploadId,
	granted: had,
	mofubot,
	auto,
	onClose,
	onOther,
	onInstalled,
}: Checked & {
	onClose: () => void;
	onOther: (version: string) => Promise<unknown>;
	onInstalled?: (plugin: Plugin) => void;
}) {
	const language = useLanguage();
	const { manifest, installed, foreign } = pack;
	const [granted, setGranted] = useState(had);
	const offer = wanted instanceof File ? undefined : wanted.offer;
	const name = manifest.name || offer?.name || "";
	const version = manifest.version || (wanted instanceof File ? "" : wanted.version);
	const agree = async (restore = false) => {
		const plugin = await (offer
			? change<Plugin>("POST", "market/install", { source: offer.source, id: offer.id, version, restore, granted })
			: uploadId
				? change<Plugin>("POST", `plugin-uploads/${uploadId}/install`, { restore, granted })
				: change<Plugin>(
						"POST",
						`plugins?${new URLSearchParams({ restore: restore ? "1" : "", granted: granted.join() })}`,
						wanted,
					));
		toast(installed ? `${name} 换成 ${version} 了` : `已安装 ${name} ${version}`);
		onInstalled?.(plugin);
	};
	const optional = (p: { id: string; optional?: boolean; title: string }) =>
		p.optional && (
			<Toggle
				aria-label={p.title}
				value={granted.includes(p.id)}
				onChange={(on) => setGranted((now) => (on ? [...now, p.id] : now.filter((id) => id !== p.id)))}
			/>
		);

	if (pack.needs) {
		const other = offer?.versions.find((r) => !r.blocked && r.version !== version && r.version !== offer.installed);
		return (
			<Ask
				title="这一版装不了"
				no={
					<ButtonLink to="/system/{-$tab}" params={{ tab: "care" }}>
						更新 MofuBot
					</ButtonLink>
				}
				yes={other && `装 ${other.version}`}
				onYes={other && (() => onOther(other.version))}
				onClose={onClose}
			>
				<p>{`${name} ${version} 需要 MofuBot ${pack.needs} 以上，你的是 ${mofubot}。`}</p>
			</Ask>
		);
	}
	if (pack.unreadable && !pack.backup)
		return (
			<Ask title="这一版装不了" no="好" onClose={onClose}>
				<p>{`${version} 读不了现在保存的数据，也没有以前留的底。要用它只能先卸载，数据会一起删掉。`}</p>
			</Ask>
		);
	if (pack.unreadable && pack.backup)
		return (
			<Ask title={`换回 ${version}？`} no="不换" yes="用旧数据换回" onYes={() => agree(true)} onClose={onClose}>
				<p>
					{`${version} 读不了现在的数据，只能用 ${date(pack.backup)}升级前存的那份。`}
					{pack.lost ? `之后新加的 ${number(pack.lost)} 条记录会没有。` : "之后没有新加的记录。"}
				</p>
			</Ask>
		);
	if (installed && !foreign) {
		const { added, gone } = changedPowers(installed, manifest, had, language);
		const back = older(version, installed.version);
		const same = version === installed.version;
		return (
			<Ask
				title={same ? `重新装一遍 ${version}？` : back ? `换回 ${version}？` : `升级到 ${version}？`}
				hint={
					auto && !back && added.length > 0
						? `现在是 ${installed.version}，这一版没有自动更新，因为它多要了权限。`
						: `现在是 ${installed.version}，设置和数据都会留着。`
				}
				no={same ? "不装" : `留在 ${installed.version}`}
				yes={same ? "再装一遍" : back ? "换回" : "升级"}
				onYes={() => agree()}
				onClose={onClose}
			>
				{added.length > 0 && (
					<section>
						<h3 className="font-cute text-lg">多了</h3>
						<Powers list={added.map((p) => ({ ...p, tone: "lemon" }))} end={optional} />
					</section>
				)}
				{gone.length > 0 && (
					<section>
						<h3 className="font-cute text-lg">不再需要</h3>
						<Powers list={gone.map((p) => ({ ...p, icon: "minus", tone: "off", note: undefined }))} />
					</section>
				)}
				{(pack.migrate ?? 0) > 0 && (
					<p className="rounded-3xl bg-off px-4.5 py-3.5">
						{`升级会整理 ${number(pack.migrate ?? 0)} 条记录。之前先存一份，装不好会自动换回来。`}
					</p>
				)}
			</Ask>
		);
	}
	const powers = powersOf(manifest, language);
	const only = channelList(manifest.channels);
	return (
		<Ask
			title={foreign ? `换成这份 ${name}？` : `安装 ${name}？`}
			no="先不装"
			yes="安装"
			danger={foreign}
			onYes={() => agree()}
			onClose={onClose}
		>
			{foreign && <p>已经装了同名的插件，来自别处。换成这一份会先停用，原来的配置和密钥会清空，保存的数据会留给它用。</p>}
			{only && <p className="rounded-3xl bg-sky px-4.5 py-3">{`仅适用于 ${only}，其他渠道不会加载。`}</p>}
			{powers.length > 0 ? <Powers list={powers} end={optional} /> : <p>它不联网，也不用别的权限。</p>}
			{offer?.source !== "bundled" && <p className="text-mut text-sm">{trust()}</p>}
		</Ask>
	);
}
