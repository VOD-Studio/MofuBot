import { useState } from "react";
import type { JournalSettings, Settings } from "#admin/entities/site/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { change } from "#admin/shared/api/query.ts";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { SaveBar } from "#admin/shared/ui/dialog.tsx";
import { Check, Field, Text } from "#admin/shared/ui/field.tsx";
import { Count } from "#admin/shared/ui/number.tsx";
import { Column } from "#admin/shared/ui/scroll.tsx";
import { type Journal, Timeline } from "./JournalTab.tsx";

/** 每天最多发几条动态，与服务端一致 */
const MOST_MOMENTS = 10;

export function JournalForm({
	base,
	settings,
	functions,
}: {
	base: string;
	settings: Settings;
	functions: Journal["functions"];
}) {
	const [draft, setDraft] = useState<Partial<JournalSettings>>({});
	const value = { ...settings.journal, ...draft };
	const patch = (v: Partial<JournalSettings>) => setDraft((now) => ({ ...now, ...v }));
	const targets = [{ value: "", label: "自动选择" }, ...functions.map((f) => ({ value: f.name, label: f.title }))];
	return (
		<Column label="日记设置" className="gap-4">
			<div>
				<Check label="每天写日记" value={value.diary} onChange={(diary) => patch({ diary })} />
				<div className="flex min-h-13 items-center justify-between gap-3">
					<span>写日记的时间</span>
					<div className="w-36">
						<Text
							aria-label="写日记的时间"
							type="time"
							value={value.diary_time}
							onChange={(diary_time) => patch({ diary_time })}
						/>
					</div>
				</div>
				<Count
					label="每天的动态"
					unit="条"
					zero="不发"
					max={MOST_MOMENTS}
					value={value.moments}
					onChange={(moments) => patch({ moments })}
				/>
			</div>
			<Timeline value={value} />
			<Field label="日记发到">
				<Choice value={value.diary_function} options={targets} onChange={(diary_function) => patch({ diary_function })} />
			</Field>
			<Field label="动态发到" help="动态在白天随机的时候发出，时间按网站的时区。">
				<Choice value={value.moment_function} options={targets} onChange={(moment_function) => patch({ moment_function })} />
			</Field>
			<SaveBar
				wide
				dirty={Object.keys(draft).length > 0}
				onSave={async () => {
					// 其他标签页可能改过别的设置，保存前重新读取
					const now = await api<Settings>("GET", `${base}/settings`);
					await change("PUT", `${base}/settings`, { ...now, journal: { ...now.journal, ...draft } });
					setDraft({});
				}}
			/>
		</Column>
	);
}
