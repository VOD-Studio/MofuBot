import { useState } from "react";
import { AudienceFields } from "#admin/entities/audience/ui/AudienceFields.tsx";
import type { Site } from "#admin/entities/site/model/types.ts";
import { change, refresh, useData } from "#admin/shared/api/query.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Code } from "#admin/shared/ui/copy.tsx";
import { Hint, Problem } from "#admin/shared/ui/display.tsx";
import { Check, Field, Text } from "#admin/shared/ui/field.tsx";
import { Decimal } from "#admin/shared/ui/number.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { origin } from "../lib/market.ts";
import type { Plugin, PluginField, PluginSettings } from "../model/types.ts";

const HOOKS: Record<string, string> = {
	before: "先处理对方的话",
	context: "给它补充资料",
	after: "回答后再处理",
};

function capabilities({ capabilities: c }: Plugin) {
	const parts = [
		[
			"工具",
			c.tools?.map(
				(t) => `${t.title || t.name}${t.read_only || t.own_data ? "" : "（先问本人）"}${t.admin ? "（仅管理员）" : ""}`,
			),
		],
		["命令", c.commands?.map((v) => `/${v.name}${v.admin ? "（仅管理员）" : ""}`)],
		["每次对话", c.hooks?.map((v) => HOOKS[v] ?? v)],
		["模型", c.models?.map((m) => m.label)],
	] as const;
	return parts.flatMap(([label, list]) => (list?.length ? [`${label}：${list.join("，")}`] : [])).join("。");
}

export function Config({ plugin, sites }: { plugin: Plugin; sites: Site[] }) {
	const { manifest, settings, secrets, error } = plugin;
	const [draft, setDraft] = useState<Partial<PluginSettings>>({});
	const value = { ...settings, ...draft };
	const patch = (v: Partial<PluginSettings>) => setDraft((now) => ({ ...now, ...v }));
	const can = capabilities(plugin);
	return (
		<Card
			dotted
			tape
			title={manifest.name}
			hint={
				<>
					{manifest.version}
					{manifest.author && `，${manifest.author}`}
					{origin(plugin.source) && `，${origin(plugin.source)}`}
					{manifest.homepage && (
						<>
							，
							<a href={manifest.homepage} target="_blank" rel="noreferrer" className="rounded-md underline underline-offset-4">
								主页
							</a>
						</>
					)}
				</>
			}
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
			{error && <Problem>{error}</Problem>}
			{(manifest.config ?? []).map((f) => (
				<ConfigInput
					key={f.key}
					field={f}
					saved={secrets.includes(f.key)}
					value={value.config[f.key]}
					onChange={(v) => patch({ config: { ...value.config, [f.key]: v } })}
				/>
			))}
			<AudienceFields value={value} sites={sites} onChange={patch} />
			{can && <Hint>{can}</Hint>}
			<Button
				kind="primary"
				onClick={async () => {
					await change("PUT", `plugins/${manifest.id}`, value);
					setDraft({});
				}}
			>
				保存
			</Button>
		</Card>
	);
}

function ConfigInput({
	field,
	value,
	saved,
	onChange,
}: {
	field: PluginField;
	value: string | number | boolean | undefined;
	saved: boolean;
	onChange: (value: string | number | boolean) => void;
}) {
	const current = value ?? field.default;
	if (field.type === "boolean")
		return <Check label={field.label} help={field.help} value={Boolean(current)} onChange={onChange} />;
	return (
		<Field label={field.required ? `${field.label}（必填）` : field.label} help={field.help}>
			{field.type === "number" ? (
				<Decimal label={field.label} value={Number(current ?? 0)} onChange={onChange} />
			) : field.type === "select" ? (
				<Choice
					value={String(current ?? "")}
					onChange={onChange}
					options={[
						...(field.required ? [] : [{ value: "", label: "未选择" }]),
						...(field.options ?? []).map((o) => ({ value: o, label: o })),
					]}
				/>
			) : (
				<Text
					type={field.type === "secret" ? "password" : "text"}
					value={String(current ?? "")}
					placeholder={saved ? "已保存，留空不改，填 - 清除" : ""}
					onChange={onChange}
				/>
			)}
		</Field>
	);
}

export function Logs({ id }: { id: string }) {
	const { lines } = useData<{ lines: string[] }>(`plugins/${id}/logs`);
	return (
		<Card
			tone="off"
			title="日志"
			actions={<Mini icon="refresh" label="刷新日志" onClick={() => refresh(`plugins/${id}/logs`)} />}
		>
			<Code>{lines.toReversed().join("\n") || "还没有日志。"}</Code>
		</Card>
	);
}
