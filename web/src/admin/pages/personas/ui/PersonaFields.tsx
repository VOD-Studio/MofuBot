import { useState } from "react";
import type { Persona } from "#admin/entities/persona/model/types.ts";
import { lines } from "#admin/shared/lib/lines.ts";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Advanced, Area, Field, Text } from "#admin/shared/ui/field.tsx";
import { Percent } from "#admin/shared/ui/number.tsx";
import { PersonaStickerGroups } from "./PersonaStickerGroups.tsx";
import { VOICE_CHANCE } from "./PersonasPage.tsx";
import { Timbre } from "./Timbre.tsx";

const LISTS = {
	states: { label: "平时的心情", help: "每行一个，没什么事发生时每隔几小时换一种。聊天里发生的事会让心情跟着变。", rows: 3 },
	aliases: { label: "别名", help: "每行一个，群里这样叫它也会应。", rows: 2 },
	suggestions: { label: "推荐问题", help: "每行一个，最多 6 个，显示在聊天窗口里。", rows: 3 },
} as const;

/** 每行一项的输入框，输入时保留空行 */
function LinesArea({ value, onChange, rows }: { value?: string[]; onChange: (value: string[]) => void; rows: number }) {
	const [text, setText] = useState(() => lines.from(value));
	// 帮我改之类的操作从外面换了内容时跟着换
	const shown = lines.from(lines.to(text)) === lines.from(value) ? text : lines.from(value);
	return (
		<Area
			rows={rows}
			value={shown}
			onChange={(next) => {
				setText(next);
				onChange(lines.to(next));
			}}
		/>
	);
}

/** 分界和服务端给模型的说明一致 */
const swing = (value: number) =>
	value === 0
		? "一直很平静，不受聊天影响。"
		: value < 0.34
			? "偶尔有点情绪，不太看得出来。"
			: value < 0.67
				? "心情随聊天变化，说话时看得出来。"
				: "一点小事就有情绪，说话的样子明显不同。";

export function PersonaFields({ value, onChange }: { value: Persona; onChange: (patch: Partial<Persona>) => void }) {
	return (
		<>
			<Field label="它是谁">
				<Area rows={3} value={value.identity} onChange={(identity) => onChange({ identity })} />
			</Field>
			<Field label="怎么说话">
				<Area rows={2} value={value.style} onChange={(style) => onChange({ style })} />
			</Field>
			<Field label="见面第一句">
				<Text value={value.greeting} onChange={(greeting) => onChange({ greeting })} />
			</Field>
			<Timbre value={value} onChange={onChange} />
			<div className="grid grid-cols-1 gap-x-7 gap-y-3 sm:grid-cols-2">
				<Percent label="发表情" value={value.sticker_chance ?? 0} onChange={(sticker_chance) => onChange({ sticker_chance })} />
				<div>
					<Percent
						label="主动发语音"
						value={value.voice_chance ?? VOICE_CHANCE}
						onChange={(voice_chance) => onChange({ voice_chance })}
					/>
					<Hint>打招呼、道晚安、安慰人这类时候总会优先发语音。0% 时只在别人要求时发。</Hint>
				</div>
				<div>
					<Percent label="情绪起伏" value={value.state_chance ?? 0} onChange={(state_chance) => onChange({ state_chance })} />
					<Hint>{swing(value.state_chance ?? 0)}</Hint>
				</div>
			</div>
			<PersonaStickerGroups value={value.sticker_groups ?? []} onChange={(sticker_groups) => onChange({ sticker_groups })} />
			<Advanced title="更多细节">
				<Field label="在群里" help="只在群聊里生效的补充要求。">
					<Area rows={2} value={value.group ?? ""} onChange={(group) => onChange({ group })} />
				</Field>
				<Field label="一对一时" help="只在私聊和聊天窗口里生效的补充要求。">
					<Area rows={2} value={value.private ?? ""} onChange={(v) => onChange({ private: v })} />
				</Field>
				<Field label="不聊也不做的事">
					<Area rows={2} value={value.boundaries ?? ""} onChange={(boundaries) => onChange({ boundaries })} />
				</Field>
				{(["states", "aliases", "suggestions"] as const).map((key) => (
					<Field key={key} label={LISTS[key].label} help={LISTS[key].help}>
						<LinesArea rows={LISTS[key].rows} value={value[key]} onChange={(list) => onChange({ [key]: list })} />
					</Field>
				))}
			</Advanced>
		</>
	);
}
