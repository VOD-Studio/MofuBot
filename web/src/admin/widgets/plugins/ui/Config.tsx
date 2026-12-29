import { useState } from "react";
import { AudienceFields } from "#admin/entities/audience/ui/AudienceFields.tsx";
import type { Platforms } from "#admin/entities/platform/model/types.ts";
import { channelList, hasMatchingChannel } from "#admin/entities/plugin/lib/channels.ts";
import type { Plugin, PluginSettings } from "#admin/entities/plugin/model/types.ts";
import { FieldInput } from "#admin/entities/plugin/ui/FieldInput.tsx";
import type { Site } from "#admin/entities/site/model/types.ts";
import { change, useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { SaveBar } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Card } from "#admin/shared/ui/page.tsx";

/** 插件的配置项和谁可以用 */
export function Config({ plugin: { manifest, settings, secrets } }: { plugin: Plugin }) {
	const { sites } = useData<{ sites: Site[] }>("sites");
	const { platforms } = useData<Platforms>("platforms");
	const [draft, setDraft] = useState<Partial<PluginSettings>>({});
	const value = { ...settings, ...draft };
	const patch = (v: Partial<PluginSettings>) => setDraft((now) => ({ ...now, ...v }));
	const fields = manifest.config ?? [];
	const only = channelList(manifest.channels);
	const matched = hasMatchingChannel(manifest.channels, sites.length, platforms);
	return (
		<>
			<div className={cn("grid items-start gap-8", fields.length > 0 ? "lg:grid-cols-[minmax(0,1fr)_24rem]" : "max-w-xl")}>
				{fields.length > 0 && (
					<Card title="配置">
						{fields.map((f) => (
							<FieldInput
								key={f.key}
								field={f}
								saved={secrets.includes(f.key)}
								value={value.config[f.key]}
								onChange={(v) => patch({ config: { ...value.config, [f.key]: v } })}
							/>
						))}
					</Card>
				)}
				<Card dotted tape title="谁可以用" className="mt-2">
					{only && !matched && <Hint>{`还没有接入 ${only}，先在“渠道”里接入后才会生效。`}</Hint>}
					<AudienceFields value={value} sites={sites} channels={manifest.channels} platforms={platforms} onChange={patch} />
				</Card>
			</div>
			<SaveBar
				dirty={Object.keys(draft).length > 0}
				onSave={async () => {
					await change("PUT", `plugins/${manifest.id}`, value);
					setDraft({});
				}}
			/>
		</>
	);
}
