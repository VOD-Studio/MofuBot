import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { type ReactNode, Suspense, useDeferredValue, useState } from "react";
import { channelTag } from "#admin/entities/plugin/lib/channels.ts";
import { about } from "#admin/entities/plugin/lib/text.ts";
import type { Market, Plugin } from "#admin/entities/plugin/model/types.ts";
import { PluginIcon } from "#admin/entities/plugin/ui/PluginIcon.tsx";
import { change, useData } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { FileButton } from "#admin/shared/ui/button.tsx";
import { Loading, Tag } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Toggle } from "#admin/shared/ui/field.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Bar } from "#admin/shared/ui/page.tsx";
import { Pinned } from "#admin/shared/ui/scroll.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { pickTone, toneAt } from "#admin/shared/ui/tone.ts";
import { gives } from "../lib/gives.ts";
import { incomplete } from "../lib/incomplete.ts";
import { useOffers } from "../lib/offers.ts";
import { useInstall } from "./Consent.tsx";
import { type From, Shelf, Sources } from "./Market.tsx";
import { MoreCapabilities } from "./MoreCapabilities.tsx";
import { Titled } from "./Titled.tsx";

export function PluginsTab() {
	const { plugins } = useData<{ plugins: Plugin[] }>("plugins", (v) => v.plugins.some((p) => p.state === "starting") && 1000);
	const { market } = useSearch({ from: "/skills/{-$tab}" });
	const navigate = useNavigate();
	const [install, consent] = useInstall((p) =>
		navigate({ to: "/plugins/$plugin/{-$tab}", params: { plugin: p.manifest.id, tab: undefined } }),
	);
	const bar = (
		<Bar>
			<Seg
				label="插件"
				value={market ? "market" : "installed"}
				onChange={(v) =>
					navigate({
						to: "/skills/{-$tab}",
						params: { tab: "plugins" },
						search: v === "market" ? { market: true } : {},
						replace: true,
						resetScroll: false,
					})
				}
				items={[
					["installed", `已安装 ${plugins.length}`],
					["market", "市场"],
				]}
			/>
			<span className="grow" />
			<FileButton accept=".zip" onFiles={async ([archive]) => archive && install(archive)}>
				上传安装包
			</FileButton>
			{consent}
		</Bar>
	);
	if (!market) return <InstalledView bar={bar} plugins={plugins} />;
	return (
		<Suspense
			fallback={
				<>
					{bar}
					<Loading rows={5} />
				</>
			}
		>
			<MarketView bar={bar} />
		</Suspense>
	);
}

function InstalledView({ bar, plugins }: { bar: ReactNode; plugins: Plugin[] }) {
	const offerOf = useOffers();
	const navigate = useNavigate();
	const toggle = async (p: Plugin, enabled: boolean) => {
		if (enabled && incomplete(p)) {
			await navigate({ to: "/plugins/$plugin/{-$tab}", params: { plugin: p.manifest.id, tab: "config" } });
			toast("先把必填的设置填好");
			return;
		}
		return change("PUT", `plugins/${p.manifest.id}`, { ...p.settings, enabled });
	};
	return (
		<>
			{bar}
			<ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,19rem),1fr))] gap-4">
				{plugins.map((p, i) => (
					<PluginCard
						key={p.manifest.id}
						plugin={p}
						update={offerOf(p)?.update}
						order={i}
						onToggle={(enabled) => toggle(p, enabled)}
					/>
				))}
				{plugins.length === 0 && (
					<li className="sheet-dots flex h-38 flex-col items-center justify-center gap-2 rounded-[28px] px-6 text-center text-mut">
						<Icon name="plugin" size={40} />
						插件可以增加工具、命令、应用和模型来源，去市场里挑一个
					</li>
				)}
			</ul>
		</>
	);
}

/** 卡片下面最多放几个标签，其余的写成数量 */
const TAGS = 3;

function PluginCard({
	plugin: { manifest, settings, state, capabilities, setback },
	update,
	order,
	onToggle,
}: {
	plugin: Plugin;
	update?: string;
	order: number;
	onToggle: (enabled: boolean) => unknown;
}) {
	const language = useLanguage();
	const all = settings.enabled ? gives(capabilities, manifest) : [];
	const limit = channelTag(manifest.channels);
	const room = TAGS - (update ? 2 : 0) - (state === "failed" || state === "starting" || setback ? 1 : 0) - (limit ? 2 : 0);
	const shown = Math.max(0, room);
	return (
		<li
			className={cn("relative flex min-h-38 flex-col rounded-[28px]", pickTone(settings.enabled ? toneAt(order) : "off", false))}
		>
			<Link
				to="/plugins/$plugin/{-$tab}"
				params={{ plugin: manifest.id, tab: undefined }}
				className="flex min-h-0 flex-1 items-start gap-3.5 rounded-[28px] px-5 pt-4.5 pb-2"
			>
				<PluginIcon plugin={manifest} size={44} />
				<span className="min-w-0 flex-1">
					<span className="block truncate font-cute text-[21px]/7">
						<Titled name={manifest.name} version={manifest.version} />
					</span>
					<span className="line-clamp-2 text-mut text-sm">{about(manifest, language)}</span>
				</span>
			</Link>
			<div className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2 px-5 pb-4">
				<div className="flex flex-wrap items-center gap-1.5 *:h-auto *:min-h-6.5 *:max-w-full *:wrap-anywhere *:whitespace-normal">
					{!settings.enabled && <Tag tone="paper">停用中</Tag>}
					{state === "failed" && <Tag tone="pink">没启动</Tag>}
					{state === "starting" && <Tag tone="lemon">启动中</Tag>}
					{setback && <Tag tone="lemon">换回来了</Tag>}
					{update && <Tag tone="lemon">有新版 {update}</Tag>}
					{limit && <Tag tone="sky">{limit}</Tag>}
					{all.slice(0, shown).map(({ id, tag }) => (
						<Tag key={id} tone="paper">
							{tag}
						</Tag>
					))}
					{all.length > shown && <MoreCapabilities groups={all.slice(shown)} />}
				</div>
				<Toggle value={settings.enabled} onChange={onToggle} aria-label={`启用 ${manifest.name}`} />
			</div>
		</li>
	);
}

/** 从插件的介绍回来时，还是刚才找的那些 */
const kept: { query: string; from: From } = { query: "", from: "all" };

function MarketView({ bar }: { bar: ReactNode }) {
	const market = useData<Market>("market");
	const [query, setQuery] = useState(kept.query);
	const [from, setFrom] = useState(kept.from);
	kept.query = query;
	kept.from = from;
	return (
		<>
			{bar}
			<div className="flex flex-col gap-4">
				<Pinned>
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
				</Pinned>
				<Shelf market={market} query={useDeferredValue(query)} from={from} />
			</div>
			<Sources market={market} />
		</>
	);
}
