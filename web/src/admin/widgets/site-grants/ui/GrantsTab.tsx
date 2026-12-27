import { useState } from "react";
import { personaOf } from "#admin/entities/persona/lib/library.ts";
import type { PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import { type Settings, type Site, siteName } from "#admin/entities/site/model/types.ts";
import { amend, useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Empty, Hint, Tag } from "#admin/shared/ui/display.tsx";
import { Check } from "#admin/shared/ui/field.tsx";
import { Die, Icon } from "#admin/shared/ui/icon.tsx";
import { Item, List } from "#admin/shared/ui/list.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Column, Columns, Scroll } from "#admin/shared/ui/scroll.tsx";
import { TONES } from "#admin/shared/ui/tone.ts";
import { type GrantFunction, type GrantSite, type SiteFunction, waiting } from "../model/types.ts";
import { Request } from "./Request.tsx";

/** 机器人在互通的网站里能做的事，没有权限的可以向对方站长申请 */
export function GrantsTab({ base, site }: { base: string; site: Site }) {
	const { sites } = useData<{ sites: GrantSite[] }>(`${base}/grants`, ({ sites }) => sites.some(waiting) && 15_000);
	const settings = useData<Settings>(`${base}/settings`);
	const { functions: own } = useData<{ functions: SiteFunction[] }>(`${base}/functions`);
	const library = useData<PersonaLibrary>("personas");
	const robot = personaOf(library, library.on_duty[site.id]?.persona).name;
	const [chosen, setChosen] = useState<string | null>(null);
	const [picks, setPicks] = useState<Record<string, string[]>>({});
	const name = siteName(site);
	// 直接接入的网站不用申请，关掉的在“功能”里打开
	const home: GrantSite = {
		id: "",
		name,
		functions: own.map((f) => ({
			name: f.name,
			title: f.title,
			description: f.description,
			confirm: f.risk === "confirm",
			granted: !settings.disabled_functions.includes(f.name),
		})),
	};
	const far = [home, ...sites].find((s) => s.id === (chosen ?? sites[0]?.id ?? "")) ?? home;
	const functions = far.functions ?? [];
	const wait = waiting(far);
	// 等答复时不能再选，选过的留着，撤回后接着用
	const picked = (wait ? [] : (picks[far.id] ?? [])).filter((name) => functions.some((f) => f.name === name && !f.granted));
	const flip = (name: string) =>
		setPicks((now) => ({ ...now, [far.id]: picked.includes(name) ? picked.filter((v) => v !== name) : [...picked, name] }));
	const entry = (s: GrantSite) => (
		<Item
			key={s.id}
			media={<Die name={s.name} size={42} />}
			title={s.name}
			hint={standing(s)}
			selected={s === far}
			onClick={() => setChosen(s.id)}
		/>
	);
	return (
		<Columns className="lg:grid-cols-[14.5rem_minmax(0,1fr)] xl:grid-cols-[14.5rem_minmax(0,1fr)_20rem]">
			<Column>
				<Scroll className="max-lg:max-h-60">
					<List label="在哪里">
						{entry(home)}
						<li className="px-3.5 pt-3 pb-1 font-cute text-mut">跨站的网站</li>
						{sites.map(entry)}
						{sites.length === 0 && (
							<li className="px-3.5">
								<Hint>还没有和别的网站互通。</Hint>
							</li>
						)}
					</List>
				</Scroll>
			</Column>
			<Column label="能做的事" view={far.id} className="gap-4">
				<Card
					title={`${robot}在${far.name}能做的事`}
					hint={far === home ? "直接接入的网站。" : "通过跨站互通连着，由对方站长决定。"}
				>
					{functions.length === 0 && <Empty>{far.problem || "那边没有开放给机器人的功能。"}</Empty>}
					<ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,14.5rem),1fr))] gap-3">
						{functions.map((f) => (
							<li key={f.name}>
								<Ability
									value={f}
									asked={wait && far.request?.functions.includes(f.name)}
									locked={wait || far === home}
									picked={picked.includes(f.name)}
									onFlip={() => flip(f.name)}
								/>
							</li>
						))}
					</ul>
				</Card>
			</Column>
			<Column className="gap-4.5 lg:max-xl:col-start-2">
				{far === home ? (
					<Card tone="mint" tape title="不用申请">
						<p>自己接入的网站，登记了什么就能用什么。不想让它用的，到“功能”里关掉。</p>
					</Card>
				) : (
					functions.length > 0 && <Request key={far.id} base={base} site={far} picked={picked} />
				)}
				<Card tone="off" title="谁能叫它做" className="gap-1.5">
					<Check
						label={`只听${name}管理员的`}
						value={settings.chat.admins_only}
						onChange={(admins_only) =>
							amend<Settings>(`${base}/settings`, (now) => ({ ...now, chat: { ...now.chat, admins_only } }))
						}
					/>
					<Hint>关掉后，在那个网站有同样权限的人都能叫它做。没有人叫，它不会自己动手。</Hint>
				</Card>
			</Column>
		</Columns>
	);
}

function standing(site: GrantSite) {
	const all = site.functions ?? [];
	const has = all.filter((f) => f.granted).length;
	if (site.problem) return "现在查不到";
	if (waiting(site)) return "等站长答复";
	if (all.length === 0) return "没有开放功能";
	return has === 0 ? "还没有权限" : has === all.length ? "全部权限" : `能用 ${has} 项`;
}

/** 一项功能，没有权限的点一下选上 */
function Ability({
	value: { title, name, description, confirm, granted },
	asked,
	locked,
	picked,
	onFlip,
}: {
	value: GrantFunction;
	asked?: boolean;
	locked: boolean;
	picked: boolean;
	onFlip: () => void;
}) {
	const tone = granted ? "mint" : asked ? "lemon" : "off";
	return (
		<button
			type="button"
			aria-pressed={picked}
			disabled={granted || locked}
			onClick={onFlip}
			className={cn(
				"flex h-35 w-full flex-col rounded-[28px] px-4.5 py-4 text-left transition-colors",
				picked ? "bg-lilac-deep" : TONES[tone],
			)}
		>
			<span className="flex h-7 items-center justify-between gap-2">
				<span className="min-w-0 truncate font-cute text-[19px]">{title || name}</span>
				{picked && <Icon name="check" size={24} />}
			</span>
			<span className="line-clamp-2 min-h-11 text-mut text-sm/5.5">{description}</span>
			<span className="mt-auto flex gap-1.5">
				<Tag tone={granted ? "mint" : asked ? "lemon" : "paper"}>{granted ? "能用" : asked ? "等答复" : "没有权限"}</Tag>
				{confirm && <Tag tone="paper">每次先请人确认</Tag>}
			</span>
		</button>
	);
}
