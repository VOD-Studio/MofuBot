import { useState } from "react";
import type { Persona } from "#admin/entities/persona/model/types.ts";
import { lines } from "#admin/shared/lib/lines.ts";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Advanced, Area, Field, Text } from "#admin/shared/ui/field.tsx";
import { Percent } from "#admin/shared/ui/number.tsx";
import { PERSONA_DETAIL_LIMIT, personaDetailLength } from "../lib/card.ts";

const DETAILS = {
	humor: { label: "幽默与创意", help: "它怎么取名字、开玩笑或做点有创意的事？什么时候该收住？选填。" },
	familiarity: {
		label: "熟悉过程",
		help: "初见和聊熟后怎么拿捏分寸？只提确实聊过的事；对方叫停或有误会时就退一步。熟悉不等于许可。选填。",
	},
};

const LISTS = {
	states: { label: "平时的心情", help: "每行一个，没什么事发生时每隔几小时换一种。聊天里发生的事会让心情跟着变。", rows: 3 },
	aliases: { label: "别名", help: "每行一个，群里这样叫它也会应。", rows: 2 },
	suggestions: { label: "推荐问题", help: "每行一个，最多 6 个，显示在聊天窗口里。", rows: 3 },
} as const;

const PARTICIPATION = {
	eager: { label: "主动接话", help: "没人叫它时，也很想接上这个话题。" },
	selective: { label: "有内容才接", help: "有具体线索、经验或有用信息可以补充时才接话。" },
	listen: { label: "通常只听", help: "听大家聊，通常不主动开口。" },
	avoid: { label: "不参与", help: "遇到这些话题或情形，不主动加入。" },
};

function Participation({
	value,
	onChange,
}: {
	value?: Persona["participation"];
	onChange: (next: Persona["participation"]) => void;
}) {
	return (
		<Advanced title="群聊参与">
			<Hint>写话题或情形，不是关键词。只影响群里没被叫到时要不要接话；私聊和点名办事不受影响。每项最多 500 字。</Hint>
			<div className="@container">
				<div className="grid grid-cols-1 gap-x-5 gap-y-3 @lg:grid-cols-2 [&_textarea]:field-sizing-fixed [&_textarea]:overflow-y-auto">
					{(["eager", "selective", "listen", "avoid"] as const).map((key) => {
						const text = value?.[key] ?? "";
						const length = personaDetailLength(text);
						const invalid = length > PERSONA_DETAIL_LIMIT;
						return (
							<Field
								key={key}
								label={PARTICIPATION[key].label}
								help={PARTICIPATION[key].help}
								note={<span className={invalid ? "text-bad" : undefined}>{`${length} / ${PERSONA_DETAIL_LIMIT} 字`}</span>}
							>
								<Area rows={4} value={text} aria-invalid={invalid} onChange={(next) => onChange({ ...value, [key]: next })} />
							</Field>
						);
					})}
				</div>
			</div>
		</Advanced>
	);
}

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
			<Field label="是谁">
				<Area rows={3} value={value.identity} onChange={(identity) => onChange({ identity })} />
			</Field>
			<Field label="怎么说话">
				<Area rows={2} value={value.style} onChange={(style) => onChange({ style })} />
			</Field>
			<Field label="观察习惯" help="遇到同一件事，它会先留意什么、自然怎么回应？不把内心独白说出来。选填，最多 1000 字。">
				<Area rows={2} value={value.perspective ?? ""} onChange={(perspective) => onChange({ perspective })} />
			</Field>
			<Field label="兴趣" help="喜欢聊什么、哪些闲聊话题不接。选填，最多 1000 字。">
				<Area rows={2} value={value.interests ?? ""} onChange={(interests) => onChange({ interests })} />
			</Field>
			<Participation value={value.participation} onChange={(participation) => onChange({ participation })} />
			<Field label="情境反应" help="被夸、被纠正、有人倾诉或求助时会怎么回应。选填，最多 2000 字。">
				<Area rows={3} value={value.reactions ?? ""} onChange={(reactions) => onChange({ reactions })} />
			</Field>
			{(["humor", "familiarity"] as const).map((key) => {
				const text = value[key] ?? "";
				const length = personaDetailLength(text);
				const invalid = length > PERSONA_DETAIL_LIMIT;
				return (
					<Field
						key={key}
						label={DETAILS[key].label}
						help={DETAILS[key].help}
						note={<span className={invalid ? "text-bad" : undefined}>{`${length} / ${PERSONA_DETAIL_LIMIT} 字`}</span>}
					>
						<Area rows={2} value={text} aria-invalid={invalid} onChange={(next) => onChange({ [key]: next })} />
					</Field>
				);
			})}
			<Field label="对话示例" help="写几句来回，可以注明哪些是反例。选填，最多 4000 字。">
				<Area rows={4} value={value.examples ?? ""} onChange={(examples) => onChange({ examples })} />
			</Field>
			<Field label="见面第一句">
				<Text value={value.greeting} onChange={(greeting) => onChange({ greeting })} />
			</Field>
			<div className="grid grid-cols-1 gap-x-7 gap-y-3 sm:grid-cols-2">
				<Percent label="发表情" value={value.sticker_chance ?? 0} onChange={(sticker_chance) => onChange({ sticker_chance })} />
				<div>
					<Percent label="情绪起伏" value={value.state_chance ?? 0} onChange={(state_chance) => onChange({ state_chance })} />
					<Hint>{swing(value.state_chance ?? 0)}</Hint>
				</div>
			</div>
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
					<Field key={key} label={LISTS[key].label} note={LISTS[key].help}>
						<LinesArea rows={LISTS[key].rows} value={value[key]} onChange={(list) => onChange({ [key]: list })} />
					</Field>
				))}
			</Advanced>
		</>
	);
}
