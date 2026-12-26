import { Link } from "@tanstack/react-router";
import { useState } from "react";
import type { Model, ModelConfig } from "#admin/entities/model/model/types.ts";
import type { Persona } from "#admin/entities/persona/model/types.ts";
import { MakeVoice } from "#admin/features/voice-create/ui/MakeVoice.tsx";
import { useData } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Area, Field } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { ModelVoice } from "./ModelVoice.tsx";

/** 音色里由服务端写好的说明 */
export const WRITTEN = new Set(["note", "group"]);
export const GENDER = { female: "女声", male: "男声", neutral: "中性" };

export type Speaking = { value: Persona; onChange: (patch: Partial<Persona>) => void };

/** 人设的声线：一段描述，以及它在每个语音模型上的音色 */
export function Timbre({ value, onChange }: Speaking) {
	const { kinds, models, providers, routes } = useData<ModelConfig>("models");
	const speaking = (routes.speech ?? []).flatMap((id) => models.find((m) => m.id === id) ?? []);
	const [making, setMaking] = useState(false);
	const kindOf = (m: Model) => providers.find((p) => p.id === m.provider_id)?.kind ?? "";
	// 做好的音色只有能做音色的来源会用
	const makers = speaking.filter((m) => kinds.find((k) => k.id === kindOf(m))?.makes_voices);
	return (
		<Card
			tone="mint"
			title="声音和音色"
			actions={
				makers.length > 0 && (
					<Button icon="mic" onClick={() => setMaking(true)}>
						做一个音色
					</Button>
				)
			}
			hint="试听会说见面第一句，按语音模型的价格收费。"
		>
			<Field label="声音和语气" help="听起来的年纪、音色、语速，高兴或难过时怎么变。语音模型支持时会照着说。">
				<Area rows={2} value={value.voice ?? ""} onChange={(voice) => onChange({ voice })} />
			</Field>
			{speaking.map((m) => (
				<ModelVoice key={m.id} model={m} kind={kindOf(m)} value={value} onChange={onChange} />
			))}
			{speaking.length === 0 && (
				<Hint>
					还没有能说话的模型。先到
					<Link to="/skills/{-$tab}" params={{ tab: "models" }} className="rounded-md underline underline-offset-4">
						模型
					</Link>
					页添加一个，再回来选音色和试听。
				</Hint>
			)}
			{making && (
				<MakeVoice
					persona={value}
					onClose={() => setMaking(false)}
					onMade={({ id }) =>
						onChange({ voice_ids: { ...value.voice_ids, ...Object.fromEntries(makers.map((m) => [m.id, id])) } })
					}
				/>
			)}
		</Card>
	);
}
