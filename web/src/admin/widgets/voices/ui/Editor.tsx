import { useState } from "react";
import { spread } from "#admin/entities/voice/api/spread.ts";
import type { OwnVoice } from "#admin/entities/voice/model/types.ts";
import { GENDERS } from "#admin/features/voice-create/ui/Gender.tsx";
import { change } from "#admin/shared/api/query.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Hint, Tag } from "#admin/shared/ui/display.tsx";
import { Field, Text } from "#admin/shared/ui/field.tsx";
import { Listen } from "#admin/shared/ui/Listen.tsx";
import { Strip } from "#admin/shared/ui/list.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { account } from "./Strays.tsx";

export function Editor({ value, onDone }: { value: OwnVoice; onDone: () => void }) {
	const [draft, setDraft] = useState({ name: value.name, note: value.note, gender: value.gender as string });
	const changed = draft.name !== value.name || draft.note !== value.note || draft.gender !== value.gender;
	const missing = value.copies.some((c) => !c.ready);
	return (
		<Card dotted tape>
			<Listen path={`voices/${value.id}/audio`} />
			<Field label="名字" help="和机器人同名时，没有选音色的那个会优先用它。">
				<Text required value={draft.name} onChange={(name) => setDraft({ ...draft, name })} />
			</Field>
			<Field label="说明">
				<Text value={draft.note} placeholder="比如：温柔，语速偏慢" onChange={(note) => setDraft({ ...draft, note })} />
			</Field>
			<Field label="性别">
				<Choice value={draft.gender} options={GENDERS} onChange={(gender) => setDraft({ ...draft, gender })} />
			</Field>
			<div className="flex flex-col gap-2">
				<h3 className="font-cute text-lg/6.5">账号</h3>
				<ul className="flex flex-col gap-2">
					{value.copies.map((c) => (
						<Strip
							key={c.account}
							tone="paper"
							title={account(c.source, c.key)}
							hint={!c.ready && c.error && served(c.error)}
							actions={c.ready ? <Tag tone="mint">可以用</Tag> : <Tag tone="lemon">{c.error ? "没有做成" : "还没有"}</Tag>}
						/>
					))}
				</ul>
				{value.copies.length === 0 && <Hint>现在没有能用它的账号。</Hint>}
				{missing && (
					<Button
						onClick={async () => {
							const failed = await spread(value);
							if (failed) throw new Error(`还有 ${failed} 个账号没有同步成功`);
						}}
					>
						同步到全部账号
					</Button>
				)}
				{missing && <Hint>不同步也行，第一次在那个账号里说话时会自动做一份。</Hint>}
			</div>
			<div className="flex gap-2.5 [&>button:not(:first-child)]:flex-1">
				<Mini
					icon="trash"
					label="删除"
					confirm={`删除“${value.name}”？在各个账号里做出来的也会一起删掉。`}
					className="bg-paper"
					onClick={async () => {
						await change("DELETE", `voices/${value.id}`);
						onDone();
					}}
				/>
				<Button kind="primary" disabled={!changed} onClick={() => change("PUT", `voices/${value.id}`, draft)}>
					保存
				</Button>
			</div>
		</Card>
	);
}
