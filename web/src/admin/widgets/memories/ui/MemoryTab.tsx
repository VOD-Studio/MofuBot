import { type FormEvent, useState } from "react";
import type { ChatSettings, Settings } from "#admin/entities/site/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { change, useData } from "#admin/shared/api/query.ts";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { SaveBar } from "#admin/shared/ui/dialog.tsx";
import { Check, Field, Text } from "#admin/shared/ui/field.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Percent } from "#admin/shared/ui/number.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Column, Columns, Scroll } from "#admin/shared/ui/scroll.tsx";
import { Expressions } from "./Expressions.tsx";
import { Memories } from "./Memories.tsx";

/** 一个网站里记住的事和学到的说法。places 是只看哪些地方的聊天室：网站或平台账号的编号 */
export function MemoryTab({ base, places }: { base: string; places: string[] }) {
	const settings = useData<Settings>(`${base}/settings`);
	const [draft, setDraft] = useState<Partial<ChatSettings>>({});
	const value = { ...settings.chat, ...draft };
	const patch = (v: Partial<ChatSettings>) => setDraft((current) => ({ ...current, ...v }));
	return (
		// 窗口再矮也给列表留出几行，不够时整页滚动
		<Columns at="xl" className="lg:max-xl:grid-cols-2 xl:min-h-150 xl:grid-cols-[minmax(0,1.12fr)_minmax(0,1fr)_18rem]">
			<Memories base={base} places={places} />
			<Expressions base={base} places={places} />
			<Column className="gap-7 lg:max-xl:col-span-2 lg:max-xl:grid lg:max-xl:grid-cols-2">
				<div className="flex flex-col gap-7">
					<Words
						title="不说也不接的词"
						hint="带有这些词的消息不处理，回复里有就不发。"
						placeholder="加一个词，回车"
						words={value.blocked_words ?? []}
						onChange={(blocked_words) => patch({ blocked_words })}
					/>
					<Words
						title="不向这些人学"
						placeholder="用户名称或 ID，回车"
						words={value.learn_exclude ?? []}
						onChange={(learn_exclude) => patch({ learn_exclude })}
					/>
				</div>
				<Card title="说话的习惯" help="主动聊天是群里有新消息时看一眼的概率，看过之后由它自己决定说不说。单个群里可以另外调。">
					<div>
						<Check label="长话分成几条说" value={value.split} onChange={(split) => patch({ split })} />
						<Check label="像打字一样停顿" value={value.typing} onChange={(typing) => patch({ typing })} />
						<Check label="各个群共用说法" value={value.share_learned} onChange={(share_learned) => patch({ share_learned })} />
						<Check
							label="睡觉时不理会群里普通 @"
							value={Boolean(value.sleep_dnd)}
							onChange={(sleep_dnd) => patch({ sleep_dnd })}
						/>
					</div>
					<Percent label="主动聊天" value={value.frequency} onChange={(frequency) => patch({ frequency })} />
					<Percent label="打错字" step={0.01} value={value.typo_chance} onChange={(typo_chance) => patch({ typo_chance })} />
					<Field label="用学到的说法">
						<Choice
							value={value.learned}
							onChange={(learned) => patch({ learned: learned as ChatSettings["learned"] })}
							options={[
								{ value: "approved", label: "只用看过的" },
								{ value: "all", label: "没看过的也先用" },
								{ value: "off", label: "不用" },
							]}
						/>
					</Field>
				</Card>
				<SaveBar
					wide
					dirty={Object.keys(draft).length > 0}
					onSave={async () => {
						// 其他标签页可能改过别的设置，保存前重新读取
						const now = await api<Settings>("GET", `${base}/settings`);
						await change("PUT", `${base}/settings`, { ...now, chat: { ...now.chat, ...draft } });
						setDraft({});
					}}
				/>
			</Column>
		</Columns>
	);
}

/** 一组词，回车添加，点一下去掉 */
function Words({
	title,
	hint,
	placeholder,
	words,
	onChange,
}: {
	title: string;
	hint?: string;
	placeholder: string;
	words: string[];
	onChange: (words: string[]) => void;
}) {
	const [text, setText] = useState("");
	const add = (e: FormEvent) => {
		e.preventDefault();
		const word = text.trim();
		if (word && !words.includes(word)) onChange([...words, word]);
		setText("");
	};
	return (
		<Card tone="pink" tape title={title} hint={hint}>
			{words.length > 0 && (
				<Scroll className="max-h-56">
					<ul className="flex flex-wrap gap-2">
						{words.map((word) => (
							<li key={word} className="min-w-0">
								<button
									type="button"
									aria-label={`去掉 ${word}`}
									onClick={() => onChange(words.filter((v) => v !== word))}
									className="flex h-11 max-w-full items-center gap-1.5 rounded-2xl bg-paper pr-2.5 pl-4 transition-colors hover:bg-pink-deep"
								>
									<span className="truncate">{word}</span>
									<Icon name="close" size={18} />
								</button>
							</li>
						))}
					</ul>
				</Scroll>
			)}
			<form onSubmit={add}>
				<Text aria-label={placeholder} placeholder={placeholder} value={text} onChange={setText} />
			</form>
		</Card>
	);
}
