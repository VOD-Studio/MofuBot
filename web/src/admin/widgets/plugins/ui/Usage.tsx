import { useState } from "react";
import type { Plugin } from "#admin/entities/plugin/model/types.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Text } from "#admin/shared/ui/field.tsx";
import { type CapabilityItem, gives } from "../lib/gives.ts";
import { CapabilityBody } from "./CapabilityDescriptions.tsx";
import { Section } from "./Section.tsx";

/** 命令太多时先显示这几条 */
const FIRST = 7;

export function Usage({ plugin: { manifest, capabilities, settings } }: { plugin: Plugin }) {
	const language = useLanguage();
	const groups = gives(capabilities, manifest);
	if (groups.length === 0) return <Hint>{settings.enabled ? "它没有声明能力。" : "启用以后才能发现它的能力。"}</Hint>;
	return (
		<div className="grid grid-cols-[minmax(0,1fr)] items-start gap-x-8 gap-y-6 rounded-4xl bg-sky p-5 [--field:var(--paper)] lg:grid-cols-2">
			{groups.map(({ id, tag, text, items }) => (
				<Section key={id} title={tag}>
					{id === "commands" && items ? (
						<Commands text={text} commands={items(language)} />
					) : (
						<CapabilityBody text={text} items={items?.(language)} />
					)}
				</Section>
			))}
		</div>
	);
}

function Commands({ text, commands }: { text: string; commands: CapabilityItem[] }) {
	const [query, setQuery] = useState("");
	const [all, setAll] = useState(false);
	const word = query.trim().toLowerCase();
	const found = word ? commands.filter((c) => `${c.name} ${c.text ?? ""}`.toLowerCase().includes(word)) : commands;
	const shown = all || word ? found : found.slice(0, FIRST);
	return (
		<>
			{commands.length > FIRST && (
				<Text type="search" aria-label="找命令" placeholder="找命令" value={query} onChange={setQuery} />
			)}
			<CapabilityBody text={text} items={shown} />
			{shown.length === 0 && <Hint>没有这样的命令。</Hint>}
			{found.length > shown.length && (
				<button
					type="button"
					onClick={() => setAll(true)}
					className="h-11 self-center rounded-2xl px-4 font-cute transition-colors hover:bg-paper"
				>
					还有 {found.length - shown.length} 条
				</button>
			)}
		</>
	);
}
