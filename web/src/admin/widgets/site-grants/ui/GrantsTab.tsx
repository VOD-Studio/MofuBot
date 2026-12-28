import { useState } from "react";
import { personaOf } from "#admin/entities/persona/lib/library.ts";
import type { PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import { type Settings, type Site, siteName } from "#admin/entities/site/model/types.ts";
import { useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { ButtonLink } from "#admin/shared/ui/button.tsx";
import { Hint, Skeleton, Tag } from "#admin/shared/ui/display.tsx";
import { Die, Icon } from "#admin/shared/ui/icon.tsx";
import { Item, List } from "#admin/shared/ui/list.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Column, Columns, useWide } from "#admin/shared/ui/scroll.tsx";
import { useGrants } from "../api/query.ts";
import { countGrants, peerPolicy, roomPending, ticketStatus } from "../model/permissions.ts";
import type { GrantSite, SiteFunction } from "../model/types.ts";
import { Abilities, Unknown } from "./Abilities.tsx";
import { PeerGrants } from "./PeerGrants.tsx";
import { Policy } from "./Policy.tsx";

const HOME = "";
const every = ({ sites }: { sites: GrantSite[] }) => sites;

export function GrantsTab({ base, site }: { base: string; site: Site }) {
	const path = `${base}/grants`;
	const { query, sites: peers = [], stale } = useGrants<{ sites: GrantSite[] }>(path, every);
	const settings = useData<Settings>(`${base}/settings`);
	const { functions: own } = useData<{ functions: SiteFunction[] }>(`${base}/functions`);
	const library = useData<PersonaLibrary>("personas");
	const robot = personaOf(library, library.on_duty[site.id]?.persona).name;
	const now = Date.now();
	const wide = useWide();
	const [chosen, setChosen] = useState<string>();
	const [open, setOpen] = useState(false);
	const name = siteName(site);
	// 先看有群在等答复的网站
	const viewed = chosen ?? (peers.find((s) => pendingRooms(s, now) > 0) ?? peers[0])?.id ?? HOME;
	// 刷新时列表顺序可能变化，不能因此换掉正在看的站点。
	if (chosen === undefined && query.data) setChosen(viewed);
	const peer = peers.find((s) => s.id === viewed);
	const pick = (id: string) => {
		setChosen(id);
		setOpen(false);
	};
	const policy = peer ? peerPolicy(settings.chat.peer_admins_only, peer.id) : "inherit";
	const askers = <Policy path={`${base}/settings`} name={name} chat={settings.chat} peer={peer?.id} />;
	const list = (
		<List label="在哪里">
			<li className="px-3.5 pb-1 font-cute text-base text-mut">接入网站</li>
			<Item
				media={<Die name={name} size={42} />}
				title={name}
				hint="本站默认设置"
				selected={viewed === HOME}
				onClick={() => pick(HOME)}
			/>
			<li className="px-3.5 pt-4 pb-1 font-cute text-base text-mut">互通站点</li>
			{peers.map((s) => {
				const waiting = pendingRooms(s, now);
				return (
					<Item
						key={s.id}
						media={<Die name={s.name} size={42} />}
						title={s.name}
						hint={standing(s, now)}
						tag={waiting > 0 && <Tag tone="lemon">{`${waiting} 个群待答复`}</Tag>}
						selected={viewed === s.id}
						onClick={() => pick(s.id)}
					/>
				);
			})}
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
	);

	return (
		<Columns className="max-lg:gap-y-2 lg:grid-cols-[15.25rem_minmax(0,1fr)]">
			<Column className="gap-3">
				{wide ? (
					list
				) : (
					<>
						<button
							type="button"
							aria-expanded={open}
							onClick={() => setOpen(!open)}
							className="flex min-h-11 w-full items-center gap-2 rounded-2xl px-1.5 text-left"
						>
							<span className="wrap-anywhere min-w-0 flex-1 font-cute text-lg/6.5">{peer?.name ?? name}</span>
							{open ? "收起" : "切换"}
							<Icon
								name="next"
								size={18}
								className={cn("transition-transform duration-300 ease-spring", open ? "-rotate-90" : "rotate-90")}
							/>
						</button>
						{open && list}
					</>
				)}
				{query.isError && !query.data && viewed === HOME && (
					<Unknown title="暂时查不到跨站的网站" problem={query.error?.message} lookup={query} />
				)}
			</Column>
			{peer ? (
				<PeerGrants
					key={JSON.stringify([base, peer.id])}
					peer={peer}
					path={path}
					robot={robot}
					lookup={query}
					stale={peer.stale ?? stale}
					problem={peer.problem || query.error?.message}
					policy={{
						node: askers,
						adminsOnly: policy === "inherit" ? settings.chat.admins_only : policy === "admins",
						sourceOnline: site.online,
					}}
				/>
			) : viewed !== HOME ? (
				<Column className="gap-4">
					<Unknown title="此网站已不在跨站列表里" problem={query.error?.message} lookup={query} />
				</Column>
			) : (
				<Column label="能做的事" view="" className="gap-5">
					<Card
						title={`${robot}在${name}能做的事`}
						hint="直接接入的网站不用申请。"
						help="不想让机器人使用某项功能，可以到“功能”里关掉。"
						actions={
							<ButtonLink to="/channels/site/$site/{-$tab}" params={{ site: site.id, tab: "functions" }}>
								管理本站功能
							</ButtonLink>
						}
					/>
					{askers}
					<Abilities
						functions={own.map((f) => ({
							name: f.name,
							title: f.title,
							description: f.description,
							confirm: f.risk === "confirm",
							granted: !settings.disabled_functions.includes(f.name),
						}))}
					/>
				</Column>
			)}
		</Columns>
	);
}

const pendingRooms = (site: GrantSite, now: number) => (site.rooms ?? []).filter((r) => roomPending(r, now)).length;

function standing(site: GrantSite & { stale?: number }, now: number) {
	if (site.problem !== undefined && site.stale === undefined) return "现在查不到";
	if (site.stale !== undefined) return "上次查询记录";
	if (ticketStatus(site.request, now) === "pending") return "全站申请中";
	if (site.functions === null) return "未查到功能清单";
	if (!site.functions.length) return "未开放功能";
	const count = countGrants(site, now);
	return count === 0 ? "未获全站授权" : `全站已授权 ${count} 项`;
}
