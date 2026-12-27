import { useState } from "react";
import { said } from "#admin/entities/plugin/lib/text.ts";
import type { Plugin } from "#admin/entities/plugin/model/types.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { Hint, Tag } from "#admin/shared/ui/display.tsx";
import { Text } from "#admin/shared/ui/field.tsx";
import { Section } from "./Section.tsx";

/** 命令太多时先显示这几条 */
const FIRST = 7;

/** 插件的命令和工具怎么用 */
export function Usage({ plugin: { capabilities, settings } }: { plugin: Plugin }) {
	const language = useLanguage();
	const [query, setQuery] = useState("");
	const [all, setAll] = useState(false);
	const { tools, hooks, models } = capabilities;
	const commands = (capabilities.commands ?? []).map((c) => ({ ...c, text: said(language, c.description, c.locales) }));
	const word = query.trim().toLowerCase();
	const found = commands.filter((c) => `/${c.name} ${c.text}`.toLowerCase().includes(word));
	const shown = all || word ? found : found.slice(0, FIRST);
	const example = commands[0];
	if (commands.length + (tools?.length ?? 0) + (hooks?.length ?? 0) + (models?.length ?? 0) === 0)
		return <Hint>{settings.enabled ? "它没有命令和工具。" : "启用以后才知道它有哪些命令和工具。"}</Hint>;
	return (
		<div className="grid items-start gap-x-8 gap-y-6 rounded-4xl bg-sky p-5 [--field:var(--paper)] lg:grid-cols-2">
			{example && (
				<Section title="命令" end={`${commands.length} 条`} help={`在聊天里直接发，后面可以接着写内容，例如 /${example.name}。`}>
					{commands.length > FIRST && (
						<Text type="search" aria-label="找命令" placeholder="找命令" value={query} onChange={setQuery} />
					)}
					{shown.length === 0 && <Hint>没有这样的命令。</Hint>}
					<ul className="overflow-hidden rounded-[22px] bg-paper empty:hidden">
						{shown.map((c) => (
							<li
								key={c.name}
								className="flex min-h-11 flex-wrap items-center gap-x-3 px-4 py-1.5 [&:not(:first-child)]:border-sky [&:not(:first-child)]:border-t-2"
							>
								<code className="font-mono font-semibold text-sm">/{c.name}</code>
								{c.admin && <Tag tone="lemon">管理员</Tag>}
								<span className="wrap-anywhere min-w-32 flex-1 text-right text-mut text-sm">{c.text}</span>
							</li>
						))}
					</ul>
					{found.length > shown.length && (
						<button
							type="button"
							onClick={() => setAll(true)}
							className="h-11 self-center rounded-2xl px-4 font-cute transition-colors hover:bg-paper"
						>
							还有 {found.length - shown.length} 条
						</button>
					)}
				</Section>
			)}
			{tools && tools.length > 0 && (
				<Section
					title="工具"
					end={`${tools.length} 个`}
					help={
						<>
							<p>不用记，聊到的时候它自己会用。</p>
							<p>会改动东西的，先问过本人再做。</p>
						</>
					}
				>
					<ul className="flex flex-wrap gap-2">
						{tools.map((t) => (
							<li key={t.name} className="wrap-anywhere rounded-xl bg-paper px-3 py-1.5 text-sm">
								{said(language, t.title || t.name, t.locales)}
								{t.admin && "，仅管理员"}
								{!t.read_only && !t.own_data && <span className="text-bad">，先问本人</span>}
							</li>
						))}
					</ul>
				</Section>
			)}
			{models && models.length > 0 && (
				<Section title="模型" end={`${models.length} 种`} help="在“能力”的“模型”里添加来源时可以选它。">
					<Hint>{models.map((m) => m.label).join("，")}</Hint>
				</Section>
			)}
			{hooks && hooks.length > 0 && (
				<Section title="每次对话">
					<Hint>
						{hooks.includes("state") && "提供角色当前状态，影响参与意愿与语气。"}
						{hooks.includes("decide") && "决定是否开口之前，给出参与建议。"}
						{hooks.includes("before") && "先看一眼对方的话，能处理的由它回答。"}
						{hooks.includes("context") && "聊到相关的事时，给它补充资料。"}
						{hooks.includes("voice") && "合成语音前调整语气、重音与声音细节。"}
						{hooks.includes("after") && "回答以后再做些后续处理。"}
					</Hint>
				</Section>
			)}
		</div>
	);
}
