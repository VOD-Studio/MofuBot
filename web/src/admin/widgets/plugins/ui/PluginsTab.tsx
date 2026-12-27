import { useQuery } from "@tanstack/react-query";
import { useSearch } from "@tanstack/react-router";
import { type ReactNode, Suspense, useDeferredValue, useState } from "react";
import { about } from "#admin/entities/plugin/lib/text.ts";
import type { Market, Offer, Plugin } from "#admin/entities/plugin/model/types.ts";
import { PluginIcon } from "#admin/entities/plugin/ui/PluginIcon.tsx";
import type { Site } from "#admin/entities/site/model/types.ts";
import { change, read, useData } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { FileButton } from "#admin/shared/ui/button.tsx";
import { Loading, Tag } from "#admin/shared/ui/display.tsx";
import { ask, toast } from "#admin/shared/ui/feedback.tsx";
import { Toggle } from "#admin/shared/ui/field.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Bar, Detail } from "#admin/shared/ui/page.tsx";
import { Column, Columns, useWide } from "#admin/shared/ui/scroll.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { pickTone, toneAt } from "#admin/shared/ui/tone.ts";
import { gives } from "../lib/gives.ts";
import { incomplete } from "../lib/incomplete.ts";
import { trust } from "../lib/market.ts";
import { Installed, Titled } from "./Installed.tsx";
import { type From, keyOf, OfferCard, Shelf, Sources } from "./Market.tsx";

const GRID = "lg:grid-cols-[minmax(0,1fr)_22rem] 2xl:grid-cols-[minmax(0,1fr)_28rem]";

export function PluginsTab() {
	const { plugins } = useData<{ plugins: Plugin[] }>("plugins", (v) => v.plugins.some((p) => p.state === "starting") && 1000);
	const [market, setMarket] = useState(false);
	const [chosen, setChosen] = useState(useSearch({ from: "/skills/{-$tab}" }).plugin ?? "");
	const open = (id: string) => {
		setChosen(id);
		setMarket(false);
	};
	const install = async ([archive]: File[]) => {
		if (!archive || !(await ask(trust()))) return;
		const p = await change<Plugin>("POST", "plugins", archive);
		toast(`已安装 ${p.manifest.name} ${p.manifest.version}`);
		open(p.manifest.id);
	};
	const bar = (
		<Bar>
			<Seg
				label="插件"
				value={market ? "market" : "installed"}
				onChange={(v) => setMarket(v === "market")}
				items={[
					["installed", `已安装 ${plugins.length}`],
					["market", "市场"],
				]}
			/>
			<span className="grow" />
			<FileButton accept=".zip" onFiles={install}>
				上传安装包
			</FileButton>
		</Bar>
	);
	if (market)
		return (
			<Suspense
				fallback={
					<div className="flex flex-col gap-4">
						{bar}
						<Loading rows={5} />
					</div>
				}
			>
				<MarketView bar={bar} onInstalled={open} />
			</Suspense>
		);
	return <InstalledView bar={bar} plugins={plugins} chosen={chosen} onChoose={setChosen} />;
}

function InstalledView({
	bar,
	plugins,
	chosen,
	onChoose,
}: {
	bar: ReactNode;
	plugins: Plugin[];
	chosen: string;
	onChoose: (id: string) => void;
}) {
	const { sites } = useData<{ sites: Site[] }>("sites");
	// 目录在别的服务器上，读不到时照样能看装好的插件
	const { data } = useQuery({ ...read<Market>("market"), meta: { quiet: true } });
	const offerOf = (p: Plugin) =>
		data?.plugins.find((o) => o.id === p.manifest.id && (o.source === p.source || (!p.source && o.installed !== "")));
	const plugin = plugins.find((p) => p.manifest.id === chosen) ?? plugins[0];
	const toggle = (p: Plugin, enabled: boolean) => {
		if (enabled && incomplete(p)) {
			onChoose(p.manifest.id);
			toast("先把必填的设置填好");
			return;
		}
		return change("PUT", `plugins/${p.manifest.id}`, { ...p.settings, enabled });
	};
	return (
		<Columns className={GRID}>
			<Column className="gap-4" tools={bar}>
				<ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,18rem),1fr))] gap-4 pt-2">
					{plugins.map((p, i) => (
						<PluginCard
							key={p.manifest.id}
							plugin={p}
							update={offerOf(p)?.update}
							order={i}
							on={p === plugin}
							onChoose={() => onChoose(p.manifest.id)}
							onToggle={(enabled) => toggle(p, enabled)}
						/>
					))}
					{plugins.length === 0 && (
						<li className="sheet-dots flex h-38 flex-col items-center justify-center gap-2 rounded-[28px] px-6 text-center text-mut">
							<Icon name="plugin" size={40} />
							插件可以增加工具、命令、页面和模型来源，去市场里挑一个
						</li>
					)}
				</ul>
			</Column>
			{plugin && (
				<Detail
					title={plugin.manifest.name}
					view={plugin.manifest.id}
					open={plugin.manifest.id === chosen}
					onClose={() => onChoose("")}
				>
					<Installed key={plugin.manifest.id} plugin={plugin} sites={sites} offer={offerOf(plugin)} />
				</Detail>
			)}
		</Columns>
	);
}

/** 卡片下面最多放几个标签，其余的写成数量 */
const TAGS = 3;

function PluginCard({
	plugin: { manifest, settings, state, capabilities },
	update,
	order,
	on,
	onChoose,
	onToggle,
}: {
	plugin: Plugin;
	update?: string;
	order: number;
	on: boolean;
	onChoose: () => void;
	onToggle: (enabled: boolean) => unknown;
}) {
	const language = useLanguage();
	const all = settings.enabled ? gives(capabilities, manifest.pages) : [];
	const room = TAGS - (update ? 2 : 0) - (state === "failed" || state === "starting" ? 1 : 0);
	const shown = all.slice(0, room);
	return (
		<li
			data-on={on}
			className={cn("relative flex min-h-38 flex-col rounded-[28px]", pickTone(settings.enabled ? toneAt(order) : "off", on))}
		>
			<button
				type="button"
				aria-pressed={on}
				onClick={onChoose}
				className="flex min-h-0 flex-1 items-start gap-3.5 rounded-[28px] px-5 pt-4.5 pb-2 text-left"
			>
				<PluginIcon plugin={manifest} size={44} />
				<span className="min-w-0 flex-1">
					<span className="block truncate font-cute text-[21px]/7">
						<Titled name={manifest.name} version={manifest.version} />
					</span>
					<span className="line-clamp-2 text-mut text-sm">{about(manifest, language)}</span>
				</span>
			</button>
			<div className="flex items-center gap-1.5 px-5 pb-4">
				{!settings.enabled && <Tag tone="paper">停用中</Tag>}
				{state === "failed" && <Tag tone="pink">没启动</Tag>}
				{state === "starting" && <Tag tone="lemon">启动中</Tag>}
				{update && <Tag tone="lemon">有新版 {update}</Tag>}
				{shown.map((name) => (
					<Tag key={name} tone="paper">
						{name}
					</Tag>
				))}
				{all.length > shown.length && <Tag tone="paper">+{all.length - shown.length}</Tag>}
				<span className="ml-auto" />
				<Toggle value={settings.enabled} onChange={onToggle} aria-label={`启用 ${manifest.name}`} />
			</div>
		</li>
	);
}

function MarketView({ bar, onInstalled }: { bar: ReactNode; onInstalled: (id: string) => void }) {
	const market = useData<Market>("market");
	const wide = useWide();
	const [query, setQuery] = useState("");
	const [from, setFrom] = useState<From>("all");
	const [chosen, setChosen] = useState("");
	const offer: Offer | undefined =
		market.plugins.find((o) => keyOf(o) === chosen) ?? market.plugins.find((o) => !o.installed) ?? market.plugins[0];
	return (
		<Columns className={GRID}>
			<Column
				className="gap-4"
				tools={bar}
				pin={
					<div className="flex flex-wrap gap-3">
						<label className="field flex h-13 min-w-0 flex-[1_1_16rem] items-center gap-2 px-4">
							<Icon name="search" size={26} />
							<span className="sr-only">找插件</span>
							<input
								type="search"
								autoComplete="off"
								placeholder="找插件，中英文都行"
								className="h-11 min-w-0 flex-1 bg-transparent text-base outline-none md:text-[15px]"
								value={query}
								onChange={(e) => setQuery(e.currentTarget.value)}
							/>
						</label>
						<Seg
							label="谁写的"
							value={from}
							onChange={setFrom}
							items={[
								["all", "全部"],
								["official", "官方"],
								["others", "别人的"],
							]}
						/>
					</div>
				}
			>
				<Shelf market={market} query={useDeferredValue(query)} from={from} chosen={offer} onChoose={setChosen} />
				{!wide && <Sources market={market} />}
			</Column>
			{offer && (
				<Detail title={offer.name} view={keyOf(offer)} open={keyOf(offer) === chosen} onClose={() => setChosen("")}>
					<div className="flex flex-col gap-4">
						<OfferCard key={keyOf(offer)} offer={offer} onInstalled={onInstalled} />
						{wide && <Sources market={market} />}
					</div>
				</Detail>
			)}
		</Columns>
	);
}
