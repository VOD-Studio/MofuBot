import { useState } from "react";
import type { ModelConfig, Provider } from "#admin/entities/model/model/types.ts";
import { change } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Advanced, Check, Field, Text } from "#admin/shared/ui/field.tsx";
import { JsonArea } from "#admin/shared/ui/json.tsx";
import { Keys } from "./Keys.tsx";

export function ProviderDialog({ value, data, onClose }: { value: Provider; data: ModelConfig; onClose: () => void }) {
	const [draft, setDraft] = useState(value);
	const patch = (v: Partial<Provider>) => setDraft((now) => ({ ...now, ...v }));
	const kind = data.kinds.find((k) => k.id === draft.kind);
	return (
		<Dialog
			title={value.name}
			onClose={onClose}
			onSave={() => change("PUT", "providers", draft)}
			actions={
				<Button
					kind="danger"
					icon="trash"
					label="删除来源"
					confirm={`删除“${value.name}”和它的全部模型？`}
					onClick={async () => {
						await change("DELETE", `providers/${value.id}`);
						onClose();
					}}
				/>
			}
		>
			<Check label="启用" value={draft.enabled} onChange={(enabled) => patch({ enabled })} />
			<Keys value={draft} onChange={patch} />
			<Field label="名称">
				<Text value={draft.name} onChange={(name) => patch({ name })} />
			</Field>
			<Advanced>
				<Field label="接口地址" help={kind?.default_base_url ? `留空使用 ${kind.default_base_url}` : kind?.help}>
					<Text value={draft.base_url} onChange={(base_url) => patch({ base_url })} />
				</Field>
				<Field label="种类" help={kind?.help}>
					<Choice
						value={draft.kind}
						onChange={(kind) => patch({ kind })}
						options={data.kinds.map((k) => ({ value: k.id, label: k.label }))}
					/>
				</Field>
				<Field label="附加请求头（JSON）">
					<JsonArea value={draft.headers} onChange={(headers) => patch({ headers: headers as Record<string, string> })} />
				</Field>
				<Field
					label="来源选项（JSON）"
					note="例如 OpenAI 兼容接口可用 max_tokens_field 指定输出上限的字段名，中转服务支持 Responses 接口时可写 api 为 responses 来显示思考。"
				>
					<JsonArea value={draft.options} onChange={(options) => patch({ options })} />
				</Field>
			</Advanced>
		</Dialog>
	);
}
