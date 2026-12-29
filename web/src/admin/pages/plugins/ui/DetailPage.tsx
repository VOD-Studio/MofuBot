import { useNavigate, useParams, useSearch } from "@tanstack/react-router";
import { type ReactNode, Suspense, useState } from "react";
import { channelTag } from "#admin/entities/plugin/lib/channels.ts";
import { about, said, spoken, titled } from "#admin/entities/plugin/lib/text.ts";
import type { Plugin } from "#admin/entities/plugin/model/types.ts";
import { PluginIcon } from "#admin/entities/plugin/ui/PluginIcon.tsx";
import { Screen } from "#admin/entities/plugin/ui/Screen.tsx";
import { change, useData } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { routeOf, searchOf } from "#admin/shared/tree/route.ts";
import { BackLink } from "#admin/shared/ui/BackLink.tsx";
import { ButtonLink, Mini } from "#admin/shared/ui/button.tsx";
import { Empty, Loading, Problem, Tag } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Toggle } from "#admin/shared/ui/field.tsx";
import { Page } from "#admin/shared/ui/page.tsx";
import { Tabs } from "#admin/shared/ui/tabs.tsx";
import { incomplete } from "#admin/widgets/plugins/lib/incomplete.ts";
import { origin } from "#admin/widgets/plugins/lib/market.ts";
import { useOffers } from "#admin/widgets/plugins/lib/offers.ts";
import { Access } from "#admin/widgets/plugins/ui/Access.tsx";
import { Config } from "#admin/widgets/plugins/ui/Config.tsx";
import { useInstall } from "#admin/widgets/plugins/ui/Consent.tsx";
import { Diagnostics } from "#admin/widgets/plugins/ui/Diagnostics.tsx";
import { Logs } from "#admin/widgets/plugins/ui/Logs.tsx";
import { Setback } from "#admin/widgets/plugins/ui/Setback.tsx";
import { Uninstall } from "#admin/widgets/plugins/ui/Uninstall.tsx";
import { Usage } from "#admin/widgets/plugins/ui/Usage.tsx";
import { Versions } from "#admin/widgets/plugins/ui/Versions.tsx";

const FROM = "/plugins/$plugin/{-$tab}";
const Back = () => <BackLink to="/skills/{-$tab}" params={{ tab: "plugins" }} aria-label="全部插件" />;

/** 一个装好的插件：它自己的设置界面排在最前面，后面是每个插件都有的几栏 */
export function DetailPage() {
	const { plugin: id } = useParams({ from: FROM });
	const { plugins } = useData<{ plugins: Plugin[] }>("plugins", (v) => v.plugins.some((p) => p.state === "starting") && 1000);
	const plugin = plugins.find((p) => p.manifest.id === id);
	if (!plugin)
		return (
			<Page title="没有这个插件" back={<Back />}>
				<Empty>
					<p className="mb-4">它可能已经卸载了。</p>
					<ButtonLink to="/skills/{-$tab}" params={{ tab: "plugins" }}>
						全部插件
					</ButtonLink>
				</Empty>
			</Page>
		);
	return <Detail key={id} plugin={plugin} />;
}

function Detail({ plugin }: { plugin: Plugin }) {
	const { manifest, settings, state, error } = plugin;
	const { id, name, version } = manifest;
	const { tab: chosen } = useParams({ from: FROM });
	const search = useSearch({ from: FROM });
	const navigate = useNavigate();
	const language = useLanguage();
	const offer = useOffers()(plugin);
	const [install, consent] = useInstall();
	const [leaving, setLeaving] = useState(false);
	// 停用时插件没有运行，它自己的界面打不开
	const own = settings.enabled ? (manifest.ui ?? []).filter((u) => u.at === "settings") : [];
	const bodies: Record<string, { label: string; body: () => ReactNode }> = {
		// 编号里没有点，不会和后面几栏重名
		...Object.fromEntries(
			own.map((u) => [
				`ui.${u.id}`,
				{
					label: said(language, u.title, u.locales),
					body: () => (
						<Screen
							plugin={id}
							ui={u.id}
							title={titled(u, language)}
							view={u.view}
							fill
							route={routeOf(search)}
							go={({ path, query }, replace) =>
								navigate({
									to: FROM,
									params: { plugin: id, tab: `ui.${u.id}` },
									search: searchOf({ at: path, q: query }),
									replace,
									resetScroll: false,
								})
							}
						/>
					),
				},
			]),
		),
		config: { label: "设置", body: () => <Config plugin={plugin} /> },
		access: { label: "权限", body: () => <Access plugin={plugin} /> },
		usage: { label: "用法", body: () => <Usage plugin={plugin} /> },
		versions: { label: "版本", body: () => <Versions plugin={plugin} offer={offer} onInstall={install} /> },
		diagnostics: { label: "诊断", body: () => <Diagnostics id={id} /> },
		logs: { label: "日志", body: () => <Logs id={id} /> },
	};
	const tab = chosen && Object.hasOwn(bodies, chosen) ? chosen : (Object.keys(bodies)[0] ?? "config");
	const languages = spoken(manifest);
	const limit = channelTag(manifest.channels);
	const facts = [origin(plugin.source), manifest.author !== "MofuBot" && manifest.author, languages && `说明有 ${languages}`];
	return (
		<Page
			title={name}
			view={`${id}/${tab}`}
			back={
				<>
					<Back />
					<PluginIcon plugin={manifest} size={44} />
				</>
			}
			badge={
				<>
					{limit && <Tag tone="sky">{limit}</Tag>}
					{state === "starting" && <Tag tone="lemon">启动中</Tag>}
					{offer?.update && <Tag tone="lemon">有新版 {offer.update}</Tag>}
				</>
			}
			actions={
				<>
					<Mini
						icon="refresh"
						label={`重新启动 ${name}`}
						disabled={!settings.enabled}
						className="hover:bg-sky"
						onClick={() => change("POST", `plugins/${id}/restart`)}
					/>
					<Mini icon="trash" label={`卸载 ${name}`} className="hover:bg-pink" onClick={() => setLeaving(true)} />
					<span className="text-mut">{version}</span>
					<Toggle
						aria-label={`启用 ${name}`}
						value={settings.enabled}
						onChange={async (enabled) => {
							if (enabled && incomplete(plugin)) {
								await navigate({ to: FROM, params: { plugin: id, tab: "config" }, replace: true });
								toast("先把必填的设置填好");
								return;
							}
							await change("PUT", `plugins/${id}`, { ...settings, enabled });
						}}
					/>
				</>
			}
		>
			<div className="flex shrink-0 flex-col gap-3">
				<div className="text-mut text-sm">
					<span className="wrap-anywhere">{about(manifest, language)}</span>{" "}
					<span className="whitespace-nowrap text-[13px]/5">{facts.filter(Boolean).join("，")}</span>
					{manifest.homepage && (
						<>
							{" "}
							<a href={manifest.homepage} target="_blank" rel="noreferrer" className="rounded-md underline underline-offset-4">
								主页
							</a>
						</>
					)}
				</div>
				{error && <Problem>{error}</Problem>}
				<Setback plugin={plugin} offer={offer} onInstall={install} />
				<div className="md:-ml-1">
					<Tabs
						label={name}
						value={tab}
						items={bodies}
						link={(next) => ({ to: FROM, params: { plugin: id, tab: next }, search: {} })}
					/>
				</div>
			</div>
			<Suspense key={tab} fallback={<Loading />}>
				{bodies[tab]?.body()}
			</Suspense>
			{consent}
			{leaving && (
				<Uninstall
					plugin={plugin}
					onClose={() => setLeaving(false)}
					onDone={() => void navigate({ to: "/skills/{-$tab}", params: { tab: "plugins" } })}
				/>
			)}
		</Page>
	);
}
