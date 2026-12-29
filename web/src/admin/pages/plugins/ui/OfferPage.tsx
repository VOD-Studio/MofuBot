import { useNavigate, useParams, useSearch } from "@tanstack/react-router";
import { useState } from "react";
import { channelList, channelTag } from "#admin/entities/plugin/lib/channels.ts";
import { about, said, spoken } from "#admin/entities/plugin/lib/text.ts";
import type { Market, Offer } from "#admin/entities/plugin/model/types.ts";
import { PluginIcon } from "#admin/entities/plugin/ui/PluginIcon.tsx";
import { picture } from "#admin/entities/plugin/ui/Screen.tsx";
import type { ServiceStatus } from "#admin/entities/service/model/types.ts";
import { useData } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { BackLink } from "#admin/shared/ui/BackLink.tsx";
import { Button, ButtonLink } from "#admin/shared/ui/button.tsx";
import { Empty, Hint, Tag } from "#admin/shared/ui/display.tsx";
import { Card, Page } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { TONES } from "#admin/shared/ui/tone.ts";
import { details } from "#admin/widgets/plugins/lib/gives.ts";
import { origin, trust } from "#admin/widgets/plugins/lib/market.ts";
import { placesOf, powersOf } from "#admin/widgets/plugins/lib/powers.ts";
import { useInstall } from "#admin/widgets/plugins/ui/Consent.tsx";
import { VersionPicker } from "#admin/widgets/plugins/ui/Market.tsx";
import { Powers } from "#admin/widgets/plugins/ui/Powers.tsx";
import { dated, size } from "#common/format.ts";

const Back = () => <BackLink to="/skills/{-$tab}" params={{ tab: "plugins" }} search={{ market: true }} aria-label="插件市场" />;

/** 市场里一个插件的介绍：长什么样、出现在哪里、要做什么 */
export function OfferPage() {
	const { plugin: id } = useParams({ from: "/market/$plugin" });
	const { source } = useSearch({ from: "/market/$plugin" });
	const { plugins } = useData<Market>("market");
	const offer = plugins.find((o) => o.id === id && (!source || o.source === source));
	if (!offer)
		return (
			<Page title="没有这个插件" back={<Back />}>
				<Empty>
					<p className="mb-4">它已经不在目录里了，或者目录暂时读不到。</p>
					<ButtonLink to="/skills/{-$tab}" params={{ tab: "plugins" }} search={{ market: true }}>
						去市场
					</ButtonLink>
				</Empty>
			</Page>
		);
	return <Introduction key={`${offer.source} ${id}`} offer={offer} />;
}

function Introduction({ offer: o }: { offer: Offer }) {
	const language = useLanguage();
	const status = useData<ServiceStatus>("status");
	const navigate = useNavigate();
	const mine = o.installed !== "" && (!o.installed_from || o.installed_from === o.source);
	const [version, setVersion] = useState(o.update || (mine && o.installed) || o.version);
	const release = o.versions.find((r) => r.version === version) ?? o;
	const open = (plugin: string) => navigate({ to: "/plugins/$plugin/{-$tab}", params: { plugin, tab: undefined } });
	const [install, consent] = useInstall((p) => open(p.manifest.id));
	const languages = spoken(o);
	const powers = powersOf(o, language);
	const places = placesOf(o, language);
	const gives = details(o.capabilities, language);
	const limit = channelTag(o.channels);
	const only = channelList(o.channels);
	const facts = [origin(o.source), o.author !== "MofuBot" && o.author, version, release.date && `${dated(release.date)}更新`];
	return (
		<Page
			title={o.name}
			back={
				<>
					<Back />
					<PluginIcon plugin={o} size={44} />
				</>
			}
			badge={
				<>
					{limit && <Tag tone="sky">{limit}</Tag>}
					<span className="text-mut">{facts.filter(Boolean).join("，")}</span>
				</>
			}
			actions={
				<>
					{mine && (
						<Button kind={o.installed === version ? "primary" : ""} onClick={() => open(o.id)}>
							{o.installed === version ? "已安装，去看看" : "去看看"}
						</Button>
					)}
					{(!mine || o.installed !== version) && (
						<Button kind="primary" onClick={() => install({ offer: o, version })}>
							{mine ? `换成 ${version}` : "安装"}
						</Button>
					)}
				</>
			}
		>
			<Columns className="lg:grid-cols-[minmax(0,1fr)_22rem] 2xl:grid-cols-[minmax(0,1fr)_28rem]">
				<Column className="gap-7">
					<p className="wrap-anywhere text-lg/8">{about(o, language)}</p>
					<Previews offer={o} />
					{places.length > 0 && (
						<Card title="装上以后，它会出现在">
							<ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,17rem),1fr))] gap-3">
								{places.map((p) => (
									<li key={p.title} className={cn("rounded-[28px] px-5 py-4", TONES[p.tone])}>
										<span className="block font-cute text-[19px]/7">{p.title}</span>
										<span className="wrap-anywhere block text-mut text-sm">{p.note}</span>
									</li>
								))}
							</ul>
						</Card>
					)}
					{gives.length > 0 && (
						<Card title="聊天里能用的">
							<dl className="flex flex-col gap-3">
								{gives.map((g) => (
									<div key={g.name} className="rounded-3xl bg-off px-5 py-3.5">
										<dt className="font-cute text-[17px]/6">
											{g.name} <span className="font-normal text-mut">{g.count}</span>
										</dt>
										<dd className="wrap-anywhere text-[15px]/6.5">{g.text}</dd>
									</div>
								))}
							</dl>
						</Card>
					)}
				</Column>
				<Column className="gap-7">
					<Card title="它要做这些" className="gap-1!">
						{powers.length > 0 ? <Powers list={powers} /> : <Hint>它不联网，也不用别的权限。</Hint>}
					</Card>
					<Card title="装之前" dotted>
						<VersionPicker offer={o} value={version} onChange={setVersion} />
						<div className="flex flex-col gap-1">
							{only && <p>{`仅适用于 ${only}，其他渠道不会加载。`}</p>}
							{release.min_mofubot && <p>{`需要 MofuBot ${release.min_mofubot} 以上，你的是 ${status.version}。`}</p>}
							{release.size ? <p>{`安装包 ${size(release.size)}。`}</p> : null}
							{languages && <p>{`说明有 ${languages}。`}</p>}
							{o.homepage && (
								<p>
									<a href={o.homepage} target="_blank" rel="noreferrer" className="rounded-md underline underline-offset-4">
										作者的主页
									</a>
								</p>
							)}
						</div>
						{o.source !== "bundled" && <Hint>{trust()}</Hint>}
						{release.blocked && <Tag tone="lemon">现在的 MofuBot 装不了这一版</Tag>}
					</Card>
				</Column>
			</Columns>
			{consent}
		</Page>
	);
}

/** 预览图，横着翻 */
function Previews({ offer: { previews } }: { offer: Offer }) {
	const language = useLanguage();
	if (!previews || previews.length === 0) return null;
	return (
		// tabIndex 让方向键也能横着翻
		<section aria-label="预览" tabIndex={0} className="-mx-2 flex shrink-0 gap-4 overflow-x-auto rounded-3xl px-2 pt-1 pb-3">
			{previews.map((p) => {
				const title = said(language, p.title, p.locales);
				return (
					<figure key={p.src} className="flex shrink-0 flex-col items-center gap-2">
						<img
							src={picture(p.src)}
							alt={title}
							loading="lazy"
							className={cn(
								"h-80 rounded-[28px] bg-off object-cover shadow-[0_8px_18px_-8px_var(--shade)]",
								p.phone ? "aspect-[9/16]" : "aspect-[16/10] max-w-[82vw]",
							)}
						/>
						<figcaption className="text-mut text-sm">{title}</figcaption>
					</figure>
				);
			})}
		</section>
	);
}
