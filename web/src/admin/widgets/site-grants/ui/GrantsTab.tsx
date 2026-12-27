import { useState } from "react";
import { personaOf } from "#admin/entities/persona/lib/library.ts";
import type { PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import { type Settings, type Site, siteName } from "#admin/entities/site/model/types.ts";
import { amend, useData } from "#admin/shared/api/query.ts";
import { ButtonLink } from "#admin/shared/ui/button.tsx";
import { Hint, Skeleton } from "#admin/shared/ui/display.tsx";
import { Check } from "#admin/shared/ui/field.tsx";
import { Die } from "#admin/shared/ui/icon.tsx";
import { Item, List } from "#admin/shared/ui/list.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Column, Columns, Scroll } from "#admin/shared/ui/scroll.tsx";
import { useGrants } from "../api/query.ts";
import { hasGrant, ticketStatus } from "../model/permissions.ts";
import type { GrantSite, SiteFunction } from "../model/types.ts";
import { Abilities, QueryProblem } from "./Abilities.tsx";
import { PeerGrants } from "./PeerGrants.tsx";

export function GrantsTab({ base, site }: { base: string; site: Site }) {
	const path = `${base}/grants`;
	const query = useGrants<{ sites: GrantSite[] }>(path, ({ sites }) => sites);
	const settings = useData<Settings>(`${base}/settings`);
	const { functions: own } = useData<{ functions: SiteFunction[] }>(`${base}/functions`);
	const library = useData<PersonaLibrary>("personas");
	const robot = personaOf(library, library.on_duty[site.id]?.persona).name;
	const [chosen, setChosen] = useState<string>();
	const name = siteName(site);
	const peers = query.data?.sites ?? [];
	const viewed = chosen ?? peers[0]?.id ?? "";
	// 刷新时列表顺序可能变化，不能因此换掉正在看的站点。
	if (chosen === undefined && query.data) setChosen(viewed);
	const peer = peers.find((s) => s.id === viewed);
	const now = Date.now();
	const askers = (
		<Card tone="off" title="谁能叫它做" className="gap-1.5">
			<Check
				label={`只听${name}管理员的`}
				help="开启后，外站群主也不能直接指挥它。关闭后，仍由群所属网站核对发起人资格。"
				value={settings.chat.admins_only}
				onChange={(admins_only) =>
					amend<Settings>(`${base}/settings`, (current) => ({ ...current, chat: { ...current.chat, admins_only } }))
				}
			/>
		</Card>
	);

	return (
		<Columns className="lg:grid-cols-[14.5rem_minmax(0,1fr)]">
			<Column className="gap-3" pin={<h2 className="px-3.5 font-cute text-lg">在哪里</h2>}>
				<Scroll className="max-lg:max-h-52">
					<List label="在哪里">
						<Item
							media={<Die name={name} size={42} />}
							title={name}
							hint="本站"
							selected={viewed === ""}
							onClick={() => setChosen("")}
						/>
						<li className="px-3.5 pt-3 pb-1 font-cute text-mut">跨站的网站</li>
						{peers.map((s) => (
							<Item
								key={s.id}
								media={<Die name={s.name} size={42} />}
								title={s.name}
								hint={query.isError ? "现在查不到" : standing(s, now)}
								selected={viewed === s.id}
								onClick={() => setChosen(s.id)}
							/>
						))}
						{query.isPending && (
							<li aria-label="正在读取" className="px-3.5">
								<Skeleton className="h-12 rounded-2xl" />
							</li>
						)}
						{!query.isPending && !query.isError && peers.length === 0 && (
							<li className="px-3.5">
								<Hint>还没有和别的网站互通。</Hint>
							</li>
						)}
					</List>
				</Scroll>
				{query.isError && viewed === "" && <QueryProblem title="查不到跨站的网站" problem={query.error.message} lookup={query} />}
			</Column>
			{peer ? (
				<PeerGrants key={JSON.stringify([base, peer.id])} peer={peer} path={path} lookup={query} askers={askers} />
			) : viewed !== "" ? (
				<Column className="gap-4">
					<QueryProblem
						title={query.isError ? "查不到跨站的网站" : "此网站已不在跨站列表里"}
						problem={query.error?.message}
						lookup={query}
					/>
					{askers}
				</Column>
			) : (
				<Column label="能做的事" view="" className="gap-5">
					<Card tone="mint" tape title={`${robot}在${name}能做的事`} hint="直接接入的网站不用申请。">
						<Hint>不想让机器人使用某项功能，可以到“功能”里关掉。</Hint>
						<ButtonLink
							to="/channels/site/$site/{-$tab}"
							params={{ site: site.id, tab: "functions" }}
							kind="plain"
							className="self-start"
						>
							管理本站功能
						</ButtonLink>
					</Card>
					<Abilities
						scope="home"
						functions={own.map((f) => ({
							name: f.name,
							title: f.title,
							description: f.description,
							confirm: f.risk === "confirm",
							granted: !settings.disabled_functions.includes(f.name),
						}))}
					/>
					{askers}
				</Column>
			)}
		</Columns>
	);
}

function standing(site: GrantSite, now: number) {
	if (site.problem) return "现在查不到";
	if (ticketStatus(site.request, now) === "pending") return "全站申请中";
	if (!site.functions?.length) return "没有列出功能";
	const count = site.functions.filter((f) => hasGrant(f, now)).length;
	return count === 0 ? "未获全站授权" : `全站可用 ${count} 项`;
}
