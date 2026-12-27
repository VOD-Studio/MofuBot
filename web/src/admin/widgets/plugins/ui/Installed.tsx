import { Suspense, useState } from "react";
import { AudienceFields } from "#admin/entities/audience/ui/AudienceFields.tsx";
import { about, spoken } from "#admin/entities/plugin/lib/text.ts";
import type { Offer, Plugin, PluginSettings } from "#admin/entities/plugin/model/types.ts";
import { FieldInput } from "#admin/entities/plugin/ui/FieldInput.tsx";
import type { Site } from "#admin/entities/site/model/types.ts";
import { change, refresh, useData } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { Code } from "#admin/shared/ui/copy.tsx";
import { Problem, Skeleton } from "#admin/shared/ui/display.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { origin } from "../lib/market.ts";
import { Section } from "./Section.tsx";
import { Usage } from "./Usage.tsx";
import { Versions } from "./Versions.tsx";

type Part = "config" | "usage" | "versions" | "logs";

/** 装好的插件：设置、用法、版本和日志 */
export function Installed({ plugin, sites, offer }: { plugin: Plugin; sites: Site[]; offer?: Offer }) {
	const { manifest, settings, secrets, error } = plugin;
	const language = useLanguage();
	const [part, setPart] = useState<Part>("config");
	// 换栏目时还没保存的内容留着
	const [draft, setDraft] = useState<Partial<PluginSettings>>({});
	const value = { ...settings, ...draft };
	const patch = (v: Partial<PluginSettings>) => setDraft((now) => ({ ...now, ...v }));
	const languages = spoken(manifest);
	return (
		<Card
			dotted
			tape
			title={<Titled name={manifest.name} version={manifest.version} />}
			actions={
				<>
					<Mini
						icon="refresh"
						label={`重新启动 ${manifest.name}`}
						disabled={!settings.enabled}
						onClick={() => change("POST", `plugins/${manifest.id}/restart`)}
					/>
					<Mini
						icon="trash"
						label={`卸载 ${manifest.name}`}
						confirm={`卸载“${manifest.name}”？它的设置和保存的数据会一起删除。`}
						onClick={() => change("DELETE", `plugins/${manifest.id}`)}
					/>
				</>
			}
		>
			<div className="-mt-3 text-mut text-sm">
				<p>{about(manifest, language)}</p>
				<p className="text-[13px]/5">
					{[origin(plugin.source), manifest.author !== "MofuBot" && manifest.author, languages && `说明有 ${languages}`]
						.filter(Boolean)
						.join("，")}
					{manifest.homepage && (
						<>
							{" "}
							<a href={manifest.homepage} target="_blank" rel="noreferrer" className="rounded-md underline underline-offset-4">
								主页
							</a>
						</>
					)}
				</p>
			</div>
			{error && <Problem>{error}</Problem>}
			<Seg
				label={manifest.name}
				value={part}
				onChange={setPart}
				className="[&>button]:px-2"
				items={[
					["config", "设置"],
					["usage", "用法"],
					["versions", "版本"],
					["logs", "日志"],
				]}
			/>
			{part === "config" && (
				<>
					{(manifest.config ?? []).map((f) => (
						<FieldInput
							key={f.key}
							field={f}
							saved={secrets.includes(f.key)}
							value={value.config[f.key]}
							onChange={(v) => patch({ config: { ...value.config, [f.key]: v } })}
						/>
					))}
					<AudienceFields value={value} sites={sites} onChange={patch} />
					<Button
						kind="primary"
						onClick={async () => {
							await change("PUT", `plugins/${manifest.id}`, value);
							setDraft({});
						}}
					>
						保存
					</Button>
				</>
			)}
			{part === "usage" && <Usage plugin={plugin} />}
			{part === "versions" && <Versions plugin={plugin} offer={offer} />}
			{part === "logs" && (
				<Suspense fallback={<Skeleton className="h-60 w-full rounded-3xl" />}>
					<Logs id={manifest.id} />
				</Suspense>
			)}
		</Card>
	);
}

/** 名称后面跟着小一号的版本 */
export const Titled = ({ name, version }: { name: string; version?: string }) => (
	<>
		{name} <span className="font-normal font-sans text-base text-mut">{version}</span>
	</>
);

function Logs({ id }: { id: string }) {
	const { lines } = useData<{ lines: string[] }>(`plugins/${id}/logs`);
	return (
		<Section
			title="最近的日志"
			help="只留最近的，重启后清空。"
			end={<Mini icon="refresh" label="刷新日志" onClick={() => refresh(`plugins/${id}/logs`)} />}
		>
			<Code>{lines.toReversed().join("\n") || "还没有日志。"}</Code>
		</Section>
	);
}
