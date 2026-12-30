import type { Plugin, PluginSettings } from "#admin/entities/plugin/model/types.ts";
import { amend, refresh } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Toggle } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { number } from "#common/format.ts";
import { trust } from "../lib/market.ts";
import { powersOf } from "../lib/powers.ts";
import { Powers } from "./Powers.tsx";
import { useStored } from "./Uninstall.tsx";

/** 改插件的设置，其余的不动 */
export const saveSettings = async (id: string, edit: Partial<PluginSettings>) => {
	const result = await amend<{ plugins: Plugin[] }>(
		"plugins",
		({ plugins }) => ({ ...plugins.find((p) => p.manifest.id === id)?.settings, ...edit }),
		`plugins/${id}`,
	);
	if ("beta" in edit) void refresh("market");
	return result;
};

/** 插件能做什么，可选的在这里给或者收回 */
export function Access({ plugin: { manifest, settings } }: { plugin: Plugin }) {
	const language = useLanguage();
	const granted = settings.granted ?? [];
	const list = powersOf(manifest, language);
	const stores = manifest.permissions?.some((p) => p.id === "storage") ?? false;
	const { data } = useStored(manifest.id, stores);
	return (
		<div className="grid items-start gap-8 lg:grid-cols-[minmax(0,1fr)_22rem]">
			<Card title="它要做这些">
				{list.length === 0 && <Hint>它不联网，也不用别的权限。</Hint>}
				<Powers
					list={list}
					end={(p) =>
						p.optional && (
							<Toggle
								aria-label={p.title}
								value={granted.includes(p.id)}
								onChange={(on) =>
									saveSettings(manifest.id, { granted: on ? [...granted, p.id] : granted.filter((id) => id !== p.id) })
								}
							/>
						)
					}
				/>
			</Card>
			<Card tone="off" title={stores ? "它存了什么" : "提醒"}>
				{stores && (
					<p className="min-h-6">
						{data &&
							(data.records === 0
								? "还没有存过东西。"
								: [
										`${number(data.records)} 条记录`,
										data.people > 0 && `${number(data.people)} 个人的`,
										data.rooms > 0 && `${number(data.rooms)} 个聊天室的`,
									]
										.filter(Boolean)
										.join("，"))}
					</p>
				)}
				{stores && <Hint>个人的内容后台看不到，卸载时会一起删掉。</Hint>}
				<Hint>{trust()}</Hint>
			</Card>
		</div>
	);
}
