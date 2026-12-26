import { useState } from "react";
import type { ModelConfig } from "#admin/entities/model/model/types.ts";
import type { OwnVoice } from "#admin/entities/voice/model/types.ts";
import { Gender } from "#admin/features/voice-create/ui/Gender.tsx";
import { LANGUAGES, MakeVoice } from "#admin/features/voice-create/ui/MakeVoice.tsx";
import { useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Empty, Hint, Tag } from "#admin/shared/ui/display.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Item, List } from "#admin/shared/ui/list.tsx";
import { Detail, Page } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { Editor } from "./Editor.tsx";
import { Strays } from "./Strays.tsx";

/** 自己做的音色，每个账号里都有一份 */
export function VoicesPage() {
	const { voices } = useData<{ voices: OwnVoice[] }>("voices");
	const { kinds, providers } = useData<ModelConfig>("models");
	const able = providers.some((p) => p.enabled && kinds.find((k) => k.id === p.kind)?.makes_voices);
	const [chosen, setChosen] = useState("");
	const [making, setMaking] = useState(false);
	const voice = voices.find((v) => v.id === chosen) ?? voices[0];
	return (
		<Page
			title="音色"
			actions={
				able && (
					<Button kind="primary" icon="add" onClick={() => setMaking(true)}>
						做一个音色
					</Button>
				)
			}
		>
			<Columns className={cn(voice && "lg:grid-cols-[minmax(0,1fr)_21rem] 2xl:grid-cols-[minmax(0,1fr)_26rem]")}>
				<Column className="gap-5">
					<Hint>
						用一段录音复刻，或者用文字描述出来。录音保存在这里，有几个账号就在每个账号里各做一份，换账号时声音不变。做好以后到人设的“声线”里选。
					</Hint>
					{voices.length === 0 ? (
						<Empty title="还没有自己的音色">
							{able ? "点“做一个音色”开始。" : "先到“模型”页添加 Breeze Blue，它能复刻和创建音色。"}
						</Empty>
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
				</Column>
				{voice && (
					<Detail title={voice.name} open={voice.id === chosen} onClose={() => setChosen("")}>
						<Editor key={voice.id} value={voice} onDone={() => setChosen("")} />
					</Detail>
				)}
			</Columns>
			{making && <MakeVoice onClose={() => setMaking(false)} onMade={(v) => setChosen(v.id)} />}
		</Page>
	);
}
