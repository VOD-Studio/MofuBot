import type { Offer, Plugin, PluginSettings, Release } from "#admin/entities/plugin/model/types.ts";
import { amend, change } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Hint, Tag } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Check } from "#admin/shared/ui/field.tsx";
import { aboutRelease, notesOf } from "../lib/releases.ts";
import { Section } from "./Section.tsx";
import { VersionList } from "./VersionList.tsx";

/** 在用的版本、可以更新到的版本，以及换回以前的版本。offer 是目录里的同一个插件 */
export function Versions({ plugin: { manifest, settings, source }, offer }: { plugin: Plugin; offer?: Offer }) {
	const { id, name, version } = manifest;
	const now = offer?.versions.find((r) => r.version === version) ?? { version };
	const next = offer?.versions.find((r) => r.version === offer.update);
	const others = (offer?.versions ?? []).filter((r) => r !== now && r !== next && (settings.beta || !r.beta));
	const save = (edit: Partial<PluginSettings>) =>
		amend<{ plugins: Plugin[] }>(
			"plugins",
			({ plugins }) => ({ ...plugins.find((p) => p.manifest.id === id)?.settings, ...edit }),
			`plugins/${id}`,
		);
	const install = async (to: string) => {
		await change("POST", "market/install", { source: offer?.source, id, version: to });
		toast(`${name} 换成 ${to} 了`);
	};
	return (
		<>
			<ul className="flex flex-col gap-2">
				<Row release={now} latest={offer?.version} current />
				{next && <Row release={next} latest={offer?.version} onInstall={() => install(next.version)} />}
			</ul>
			{others.length > 0 && (
				<Section title="其他版本" end={`${others.length} 个`}>
					<VersionList
						key={version}
						versions={others}
						latest={offer?.version}
						className="max-h-74"
						action={(r) =>
							r.blocked ? (
								<span className="pr-2 text-mut text-sm">装不了</span>
							) : (
								<Button kind="plain" className="text-bad" onClick={() => install(r.version)}>
									{offer && offer.versions.indexOf(r) < offer.versions.findIndex((v) => v.version === version) ? "换上" : "换回"}
								</Button>
							)
						}
					/>
				</Section>
			)}
			{source === "bundled" ? (
				<Hint>自带的插件跟着 MofuBot 一起更新。</Hint>
			) : offer ? (
				<div>
					<Check label="也列出测试版" value={settings.beta} onChange={(beta) => save({ beta })} />
					<Check
						label="有新版自动更新"
						help={
							<>
								<p>换版本会保留设置和数据。</p>
								<p>换回旧版以后自动更新会关掉，免得又升上去。</p>
							</>
						}
						value={settings.auto_update}
						onChange={(auto_update) => save({ auto_update })}
					/>
				</div>
			) : (
				<Hint>{source === "upload" ? "这是自己上传的，要换版本就再上传一个安装包。" : "它的来源没有列出别的版本。"}</Hint>
			)}
		</>
	);
}

function Row({
	release,
	latest,
	current,
	onInstall,
}: {
	release: Release;
	latest?: string;
	current?: boolean;
	onInstall?: () => Promise<unknown>;
}) {
	const notes = notesOf(release, useLanguage());
	return (
		<li
			data-on={current}
			className="flex items-center gap-3 rounded-[22px] bg-paper px-4 py-2.5 data-[on=true]:bg-sun data-[on=true]:text-plum"
		>
			<div className="min-w-0 flex-1">
				<div className="flex flex-wrap items-baseline gap-x-2.5">
					<b className="font-semibold text-[17px]">{release.version}</b>
					<span className="text-[13px]/5 opacity-80">{aboutRelease(release, latest)}</span>
				</div>
				{notes && <p className="wrap-anywhere text-[13px]/5 opacity-80">{notes}</p>}
			</div>
			{current ? (
				<Tag tone="paper" className="text-ink">
					在用
				</Tag>
			) : (
				<Button kind="primary" onClick={onInstall}>
					更新
				</Button>
			)}
		</li>
	);
}
