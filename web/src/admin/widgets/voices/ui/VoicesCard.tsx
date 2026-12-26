import { useState } from "react";
import type { ModelConfig } from "#admin/entities/model/model/types.ts";
import type { OwnVoice } from "#admin/entities/voice/model/types.ts";
import { Gender } from "#admin/features/voice-create/ui/Gender.tsx";
import { LANGUAGES, MakeVoice } from "#admin/features/voice-create/ui/MakeVoice.tsx";
import { useData } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint, Tag } from "#admin/shared/ui/display.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Item, List } from "#admin/shared/ui/list.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Editor } from "./Editor.tsx";
import { Strays } from "./Strays.tsx";

/** 自己做的音色，每个账号里都有一份 */
export function VoicesCard() {
	const { voices } = useData<{ voices: OwnVoice[] }>("voices");
	const { kinds, providers } = useData<ModelConfig>("models");
	const able = providers.some((p) => p.enabled && kinds.find((k) => k.id === p.kind)?.makes_voices);
	const [chosen, setChosen] = useState("");
	const [making, setMaking] = useState(false);
	const voice = voices.find((v) => v.id === chosen);
	return (
		<Card
			title="自己做的音色"
			hint="用一段录音复刻，或者用文字描述出来。每个账号里各做一份，换账号时声音不变。"
			actions={
				able && (
					<Button icon="add" onClick={() => setMaking(true)}>
						做一个音色
					</Button>
				)
			}
		>
			{voices.length === 0 ? (
				<Hint>{able ? "还没有自己的音色。" : "先在能力的“模型”里添加 Breeze Blue，它能复刻和创建音色。"}</Hint>
			) : (
				<List label="音色">
					{voices.map((v) => {
						const missing = v.copies.filter((c) => !c.ready).length;
						return (
							<Item
								key={v.id}
								media={<Icon name="mic" size={38} />}
								title={v.name}
								hint={v.note || LANGUAGES.find((l) => l.value === v.language)?.label}
								end={
									<span className="flex shrink-0 gap-1.5">
										{missing > 0 && <Tag tone="lemon">{missing} 个账号没有</Tag>}
										<Gender value={v.gender} />
									</span>
								}
								selected={v === voice}
								onClick={() => setChosen(v.id)}
							/>
						);
					})}
				</List>
			)}
			{able && <Strays onDone={setChosen} />}
			{voice && (
				<Dialog title={voice.name} onClose={() => setChosen("")}>
					<Editor key={voice.id} value={voice} onDone={() => setChosen("")} />
				</Dialog>
			)}
			{making && <MakeVoice onClose={() => setMaking(false)} onMade={(v) => setChosen(v.id)} />}
		</Card>
	);
}
