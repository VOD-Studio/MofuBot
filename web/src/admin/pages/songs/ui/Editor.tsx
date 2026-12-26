import { useState } from "react";
import { change } from "#admin/shared/api/query.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { Choice, Combo } from "#admin/shared/ui/choice.tsx";
import { Check, Field, Text } from "#admin/shared/ui/field.tsx";
import { Listen } from "#admin/shared/ui/Listen.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { versionsOf } from "../lib/versions.ts";
import type { Song } from "../model/types.ts";

const split = (text: string) =>
	text
		.split(/[，,、]/)
		.map((v) => v.trim())
		.filter(Boolean);

export function Editor({
	value,
	songs,
	personas,
	onDone,
}: {
	value: Song;
	songs: Song[];
	personas: Map<string, string>;
	onDone: () => void;
}) {
	const [draft, setDraft] = useState({ ...value, names: value.names.join("，") });
	const names = split(draft.names);
	const changed =
		draft.title !== value.title ||
		draft.version !== value.version ||
		draft.persona !== value.persona ||
		names.join() !== value.names.join();
	const save = (patch: Partial<Song>) => change("PUT", `songs/${value.id}`, { ...value, ...patch });
	return (
		<Card dotted tape>
			<Listen key={value.id} path={`songs/${value.id}/audio`} />
			<Field label="歌名">
				<Text required value={draft.title} onChange={(title) => setDraft({ ...draft, title })} />
			</Field>
			<Field label="版本" help="同一首歌有几个版本时，按对方要的那个发；没说就发最早加的。">
				<Combo
					value={draft.version}
					placeholder="比如：抖音版"
					options={versionsOf(songs).map((v) => ({ value: v, label: v }))}
					onChange={(version) => setDraft({ ...draft, version })}
				/>
			</Field>
			<Field label="别的叫法" help="用逗号分开，这样点也找得到。">
				<Text value={draft.names} onChange={(names) => setDraft({ ...draft, names })} />
			</Field>
			<Field label="用谁的声音唱的" help="选了以后，只有这个人设当值时才会唱。">
				<Choice
					value={draft.persona}
					options={[
						{ value: "", label: "谁都能唱" },
						...[...personas].map(([value, label]) => ({ value, label })),
						...(draft.persona && !personas.has(draft.persona) ? [{ value: draft.persona, label: "已经删除的人设" }] : []),
					]}
					onChange={(persona) => setDraft({ ...draft, persona })}
				/>
			</Field>
			<Check label="可以点这首" value={value.enabled} onChange={(enabled) => save({ enabled })} />
			<div className="flex gap-2.5 [&>button:not(:first-child)]:flex-1">
				<Mini
					icon="trash"
					label="删除"
					confirm={`删除“${value.title}”？`}
					className="bg-paper"
					onClick={async () => {
						await change("DELETE", `songs/${value.id}`);
						onDone();
					}}
				/>
				<Button
					kind="primary"
					disabled={!changed}
					onClick={() => save({ title: draft.title, version: draft.version, persona: draft.persona, names })}
				>
					保存
				</Button>
			</div>
		</Card>
	);
}
