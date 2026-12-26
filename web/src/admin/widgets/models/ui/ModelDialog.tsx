import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import type { Model, ModelConfig, Tested } from "#admin/entities/model/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { change, refresh } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Combo } from "#admin/shared/ui/choice.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Advanced, Check, Field, Text } from "#admin/shared/ui/field.tsx";
import { JsonArea } from "#admin/shared/ui/json.tsx";
import { Count } from "#admin/shared/ui/number.tsx";
import { NO_PRICE } from "../lib/price.ts";
import { passed, USES } from "../model/tasks.ts";
import type { CatalogModel } from "../model/types.ts";
import { Cost, gone } from "./Cost.tsx";
import { Prices, UNITS, unitOf } from "./Prices.tsx";
import { supported, Thinking } from "./Thinking.tsx";

/** 来源是不是只提供语音合成 */
export const speechOnly = ({ providers, kinds }: ModelConfig, provider?: string) =>
	Boolean(kinds.find((k) => k.id === providers.find((p) => p.id === provider)?.kind)?.speech_only);

export function ModelDialog({ value, data: config, onClose }: { value: Partial<Model>; data: ModelConfig; onClose: () => void }) {
	const [draft, setDraft] = useState(value);
	// 不能列出模型的来源仍可手动填写
	const path = `providers/${value.provider_id}/catalog`;
	const { data } = useQuery({
		queryKey: [path],
		queryFn: () => api<{ models: CatalogModel[] | null; pricing: boolean }>("GET", path),
		// 价目表第一次下载要一会儿，下好之后价格才出来
		refetchInterval: ({ state }) => (state.data?.pricing ? 5_000 : false),
		meta: { quiet: true },
	});
	const catalog = data?.models ?? [];
	const patch = (v: Partial<Model>) => setDraft((now) => ({ ...now, ...v }));
	const listed = catalog.find((m) => m.id === draft.model);
	const use = listed?.use ?? (draft.model === value.model ? value.use : undefined);
	const speaking = config.routes.speech ?? [];
	const speaks = speechOnly(config, value.provider_id);
	const leading = Boolean(value.id) && speaking[0] === value.id;
	const [lead, setLead] = useState(speaks && !value.id);
	const talks =
		!use || use === "chat" || ["chat", "light", "vision"].some((t) => value.id && config.routes[t]?.includes(value.id));
	return (
		<Dialog
			title={value.id ? (value.name ?? "") : "添加模型"}
			onClose={onClose}
			onSave={async () => {
				const saved = await change<Model>("PUT", "models", draft).catch((error) => {
					// 试用没有通过的会在列表里标出来
					void refresh();
					throw error;
				});
				if (speaks) {
					// 后面试说没有通过时弹窗还开着，再保存要改这一个，不能又添加一次
					setDraft(saved);
					if (leading || (!lead && value.id)) return;
					const others = speaking.filter((id) => id !== saved.id);
					await change("PUT", "routes/speech", { models: lead ? [saved.id, ...others] : [...others, saved.id] });
					if (lead) toast("以后就用它说话。音色在机器人的“声音”里挑，可以试听");
					return;
				}
				const use = catalog.find((m) => m.id === saved.model)?.use ?? "chat";
				if (!draft.id && use === "chat" && !config.routes.chat?.length) {
					await change("PUT", "routes/chat", { models: [saved.id] });
				}
			}}
			actions={
				value.id && (
					<>
						<Button
							kind="danger"
							icon="trash"
							label="删除模型"
							confirm={`删除模型“${value.name}”？`}
							onClick={async () => {
								await change("DELETE", `models/${value.id}`);
								onClose();
							}}
						/>
						<Button
							onClick={async () => {
								const found = await api<Tested>("POST", `models/${value.id}/test`);
								toast(`能用：${passed(found)}`);
								await refresh();
							}}
						>
							测一下
						</Button>
					</>
				)
			}
		>
			<Field
				label="模型标识"
				help={
					speaks
						? "这里选的是合成声音的模型，不是音色。音色在机器人的“声音”里挑。"
						: catalog.length > 0
							? `可以从来源提供的 ${catalog.length} 个模型里选。价格按每百万 token 算。`
							: "填写服务商文档里的模型名称。"
				}
			>
				<Combo
					required
					value={draft.model ?? ""}
					onChange={(model) =>
						// 价格留空，由价目表填写
						patch({
							model,
							vision: catalog.find((m) => m.id === model)?.vision ?? draft.vision,
							thinking: supported(draft.thinking, catalog.find((m) => m.id === model)?.levels),
							...NO_PRICE,
						})
					}
					options={Object.entries(USES).flatMap(([id, group]) =>
						catalog
							.filter((m) => m.use === id)
							.sort((a, b) => Number(Boolean(a.refused) || gone(a)) - Number(Boolean(b.refused) || gone(b)))
							.map((m) => ({
								value: m.id,
								label: m.id,
								group,
								note: <Cost of={m} unit={unitOf(m.use, speaks)} pending={data?.pricing} />,
							})),
					)}
				/>
			</Field>
			{speaks ? (
				<div className="flex flex-col gap-1.5">
					{!leading && <Check label="说话时先用它" value={lead} onChange={setLead} />}
					<Hint>
						{leading
							? "现在说话先用它。"
							: !lead && value.id
								? "只改设置，说话的先后不变。"
								: speaking.length === 0
									? "保存时会说一句“你好”试一下。"
									: lead
										? "原来的模型留着，它失败时接着用。保存时会说一句“你好”试一下。"
										: "排在最后，前面的都失败时才用它。保存时会说一句“你好”试一下。"}
					</Hint>
					<div className="mt-3">
						<Prices
							key={draft.model}
							unit={UNITS.speech}
							value={draft}
							listed={listed ?? catalog.find((m) => m.use === "speech")}
							onChange={patch}
						/>
					</div>
				</div>
			) : (
				<>
					{/* 用不到时只变灰，换模型时弹窗大小不变 */}
					<div inert={!talks} className={cn("flex flex-col gap-4.5 transition-opacity", !talks && "opacity-35")}>
						<Check label="看得懂图片" value={draft.vision ?? false} onChange={(vision) => patch({ vision })} />
						<Thinking
							value={draft.thinking ?? ""}
							levels={listed?.levels ?? (draft.model === value.model ? value.levels : undefined)}
							onChange={(thinking) => patch({ thinking })}
						/>
					</div>
					<Prices
						key={draft.model}
						unit={unitOf(use)}
						value={draft}
						reference={listed?.price_reference}
						pending={data?.pricing}
						listed={listed ?? (draft.model === value.model && value.price_listed ? (value as Model) : undefined)}
						onChange={patch}
					/>
				</>
			)}
			<Advanced>
				<Field label="显示名称">
					<Text value={draft.name ?? ""} placeholder={draft.model} onChange={(name) => patch({ name })} />
				</Field>
				<Count
					label="单次最多输出"
					help="token 数"
					step={1000}
					zero="默认"
					value={draft.max_tokens ?? 0}
					onChange={(max_tokens) => patch({ max_tokens })}
				/>
				<Field label="附加参数（JSON）" help='合并进请求体，例如 {"temperature": 0.8}。'>
					<JsonArea value={draft.extra} onChange={(extra) => patch({ extra })} />
				</Field>
			</Advanced>
		</Dialog>
	);
}
