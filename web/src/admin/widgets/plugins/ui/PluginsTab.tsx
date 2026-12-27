import { Suspense, useState } from "react";
import type { Site } from "#admin/entities/site/model/types.ts";
import { change, useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button, FileButton } from "#admin/shared/ui/button.tsx";
import { Skeleton, Tag } from "#admin/shared/ui/display.tsx";
import { ask, toast } from "#admin/shared/ui/feedback.tsx";
import { Toggle } from "#admin/shared/ui/field.tsx";
import { Die, Icon } from "#admin/shared/ui/icon.tsx";
import { Bar, Detail } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { pickTone, toneAt } from "#admin/shared/ui/tone.ts";
import { incomplete } from "../lib/incomplete.ts";
import { trust } from "../lib/market.ts";
import type { Plugin } from "../model/types.ts";
import { Config, Logs } from "./Config.tsx";
import { MarketDialog } from "./Market.tsx";

const STATE = {
	stopped: { label: "停用中", tone: "paper" },
	starting: { label: "启动中", tone: "lemon" },
	running: { label: "运行中", tone: "mint" },
	failed: { label: "没启动", tone: "pink" },
} as const;

export function PluginsTab() {
	const { plugins } = useData<{ plugins: Plugin[] }>("plugins", (v) => v.plugins.some((p) => p.state === "starting") && 1000);
	const { sites } = useData<{ sites: Site[] }>("sites");
	const [chosen, setChosen] = useState("");
	const [market, setMarket] = useState(false);
	const plugin = plugins.find((p) => p.manifest.id === chosen) ?? plugins[0];
	const install = async ([archive]: File[]) => {
		if (!archive || !(await ask(trust()))) return;
		const p = await change<Plugin>("POST", "plugins", archive);
		toast(`已安装 ${p.manifest.name} ${p.manifest.version}`);
		setChosen(p.manifest.id);
	};
	const toggle = (p: Plugin, enabled: boolean) => {
		if (enabled && incomplete(p)) {
			setChosen(p.manifest.id);
			toast("先把必填的设置填好");
			return;
		}
		return change("PUT", `plugins/${p.manifest.id}`, { ...p.settings, enabled });
	};
	return (
		<>
			{market && (
				<MarketDialog
					onClose={() => setMarket(false)}
					onInstalled={(id) => {
						setChosen(id);
						setMarket(false);
					}}
				/>
			)}
			<Columns className="lg:grid-cols-[minmax(0,1fr)_22rem] 2xl:grid-cols-[minmax(0,1fr)_28rem]">
				<Column
					className="gap-4"
					tools={
						<Bar>
							<Button kind="primary" icon="plugin" onClick={() => setMarket(true)}>
								插件市场
							</Button>
							<FileButton icon="upload" accept=".zip" onFiles={install}>
								上传
							</FileButton>
						</Bar>
					}
				>
					<ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,20rem),1fr))] gap-3.5 pt-2">
						{plugins.map((p, i) => {
							const on = p === plugin;
							const { label, tone } = STATE[p.state];
							return (
								<li
									key={p.manifest.id}
									data-on={on}
									className={cn(
										"relative flex h-47 flex-col rounded-[28px]",
										pickTone(p.settings.enabled ? toneAt(i) : "off", on),
									)}
								>
									<button
										type="button"
										aria-pressed={on}
										onClick={() => setChosen(p.manifest.id)}
										className="flex min-h-0 flex-1 items-start gap-4 rounded-[28px] p-5 text-left"
									>
										<Die name={p.manifest.name} size={56} className="wiggle" />
										<span className="min-w-0 flex-1">
											<span className="block truncate font-cute text-[21px]/7">{p.manifest.name}</span>
											<span className="line-clamp-2 text-mut text-sm">{p.manifest.description}</span>
										</span>
									</button>
									<div className="flex items-center justify-between px-5 pb-4.5">
										<Tag tone={tone}>{label}</Tag>
										<Toggle
											value={p.settings.enabled}
											onChange={(enabled) => toggle(p, enabled)}
											aria-label={`启用 ${p.manifest.name}`}
										/>
									</div>
								</li>
							);
						})}
						<li className="sheet-dots flex h-47 flex-col items-center justify-center gap-2 rounded-[28px] px-6 text-center text-mut">
							<Icon name="add" size={40} />
							{plugins.length === 0 ? "插件可以增加工具、命令和模型来源" : "下一个放这里"}
						</li>
					</ul>
				</Column>
				{plugin && (
					<Detail
						title={plugin.manifest.name}
						view={plugin.manifest.id}
						open={plugin.manifest.id === chosen}
						onClose={() => setChosen("")}
					>
						<div className="flex flex-col gap-4">
							<Config key={plugin.manifest.id} plugin={plugin} sites={sites} />
							<Suspense fallback={<Skeleton className="h-60 w-full rounded-4xl" />}>
								<Logs id={plugin.manifest.id} />
							</Suspense>
						</div>
					</Detail>
				)}
			</Columns>
		</>
	);
}
