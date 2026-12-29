import { useState } from "react";
import { channelList } from "#admin/entities/plugin/lib/channels.ts";
import type { Offer, Package, Plugin } from "#admin/entities/plugin/model/types.ts";
import { api, HttpError } from "#admin/shared/api/client.ts";
import { change, queryClient, read } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { ButtonLink } from "#admin/shared/ui/button.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Toggle } from "#admin/shared/ui/field.tsx";
import { date, number } from "#common/format.ts";
import { trust } from "../lib/market.ts";
import { changedPowers, powersOf } from "../lib/powers.ts";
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

const UPLOAD_CHUNK_FALLBACK = 2 * 1024 * 1024;

async function uploadAndCheck(file: File): Promise<{ pack: Package; uploadId?: string }> {
	let session: { id: string; chunk_size: number };
	try {
		session = await api<{ id: string; chunk_size: number }>("POST", "plugins/uploads", { size: file.size });
	} catch (error) {
		if (error instanceof HttpError && error.status === 404) {
			return { pack: await api<Package>("POST", "plugins?check=1", file) };
		}
		throw error;
	}
	const chunkSize = session.chunk_size > 0 ? session.chunk_size : UPLOAD_CHUNK_FALLBACK;
	try {
		for (let offset = 0; offset < file.size; offset += chunkSize) {
			const slice = file.slice(offset, Math.min(offset + chunkSize, file.size));
			let lastError: unknown;
			for (let attempt = 0; attempt < 3; attempt++) {
				try {
					await api("PUT", `plugins/uploads/${session.id}?offset=${offset}`, slice);
					lastError = undefined;
					break;
				} catch (error) {
					lastError = error;
					if (error instanceof HttpError && error.status >= 400 && error.status < 500) throw error;
				}
			}
			if (lastError) throw lastError;
		}
		const pack = await api<Package>("POST", `plugins/uploads/${session.id}/check`);
		return { pack, uploadId: session.id };
	} catch (error) {
		void api("DELETE", `plugins/uploads/${session.id}`).catch(() => undefined);
		throw error;
	}
}

/**
 * 先看一遍安装包，把要给的权限、会动到的数据说清楚，同意了再装。
 * install 在看完以后就返回，同意以后的事在 dialog 里做
 */
export function useInstall(onInstalled?: (plugin: Plugin) => void) {
	const [checked, setChecked] = useState<Checked>();
	const install = async (wanted: Wanted) => {
		const [{ pack, uploadId }, { plugins }, { version }] = await Promise.all([
			wanted instanceof File
				? uploadAndCheck(wanted)
				: api<Package>("POST", "market/check", {
						source: wanted.offer.source,
						id: wanted.offer.id,
						version: wanted.version,
					}).then((pack) => ({ pack, uploadId: undefined })),
			queryClient.ensureQueryData(read<{ plugins: Plugin[] }>("plugins")),
			queryClient.ensureQueryData(read<{ version: string }>("status")),
		]);
		const now = plugins.find((p) => p.manifest.id === pack.manifest.id);
		setChecked({
			wanted,
			pack,
			uploadId,
			granted: now?.settings.granted ?? [],
			mofubot: version,
			auto: now?.settings.auto_update ?? false,
		});
	};
	const close = () => {
		const id = checked?.uploadId;
		setChecked(undefined);
		if (id) {
			void api("DELETE", `plugins/uploads/${id}`).catch(() => undefined);
		}
	};
	const dialog = checked && (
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
	);
	return [install, dialog] as const;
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
				? change<Plugin>("POST", `plugins/uploads/${uploadId}/install`, { restore, granted })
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
