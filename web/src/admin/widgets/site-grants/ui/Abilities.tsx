import { Button } from "#admin/shared/ui/button.tsx";
import { Empty, Hint, Problem, Tag } from "#admin/shared/ui/display.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { TONES, type Tone } from "#admin/shared/ui/tone.ts";
import { dated, moment, when } from "#common/format.ts";
import { hasGrant, sortFunctions, ticketStatus } from "../model/permissions.ts";
import type { GrantFunction, GrantTicket } from "../model/types.ts";

type Scope = "home" | "site" | "room";

export interface GrantLookup {
	refetch: () => unknown;
	isFetching: boolean;
}

export function Abilities({
	functions,
	scope,
	lookup,
	request,
	everywhere,
}: {
	functions: GrantFunction[];
	scope: Scope;
	lookup?: GrantLookup;
	request?: GrantTicket;
	/** 所有群都能用的功能，用来说明一个群的权限从哪里来 */
	everywhere?: GrantFunction[];
}) {
	const now = Date.now();
	const waiting = ticketStatus(request, now) === "pending" ? (request?.functions ?? []) : [];
	return (
		<Card title="功能权限" actions={lookup && <Refresh lookup={lookup} />} className="gap-2.5">
			{functions.length === 0 ? (
				<Empty>此范围没有列出可查看的功能。</Empty>
			) : (
				<ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,18.75rem),1fr))] gap-3">
					{sortFunctions(functions, waiting, now).map((f) => {
						const { tone, tag, status, note } = standing(f, { scope, now, request, waiting, everywhere });
						return (
							<li key={f.name} className={`min-w-0 rounded-[28px] px-4.5 py-4 ${TONES[tone]}`}>
								<h3 className="wrap-anywhere font-cute text-[19px]/7">{f.title || f.name}</h3>
								{f.description && <Hint>{f.description}</Hint>}
								<p className="wrap-anywhere mt-2.5 text-sm/6.5">
									<Tag tone={tag} className="mr-1.5">
										{status}
									</Tag>
									{note}
								</p>
							</li>
						);
					})}
				</ul>
			)}
		</Card>
	);
}

/** 一项功能此刻能不能用，以及为什么 */
function standing(
	f: GrantFunction,
	{
		scope,
		now,
		request,
		waiting,
		everywhere,
	}: { scope: Scope; now: number; request?: GrantTicket; waiting: string[]; everywhere?: GrantFunction[] },
): { tone: Tone; tag: Tone | "paper"; status: string; note: string } {
	const each = f.confirm ? "每次先请本人确认" : "";
	if (hasGrant(f, now)) {
		const until = f.expires_at ? `至 ${dated(f.expires_at)}` : f.permanent ? "长期有效" : "";
		const from =
			scope === "room" ? (everywhere?.some((s) => s.name === f.name && hasGrant(s, now)) ? "来自全站" : "来自本群") : "";
		return { tone: "mint", tag: "mint", status: "可用", note: [from, until, each].filter(Boolean).join("，") };
	}
	if (scope === "home") return { tone: "off", tag: "paper", status: "已停用", note: "" };
	if (waiting.includes(f.name) && request)
		return { tone: "lemon", tag: "lemon", status: "等授权", note: `到 ${moment(request.expires_at)}` };
	const expired = f.expires_at !== undefined && Date.parse(f.expires_at) <= now;
	return {
		tone: "off",
		tag: expired ? "peach" : "paper",
		status: expired ? "已到期" : scope === "site" ? "没有全站权限" : "没有权限",
		note: hint(f, scope, now, request),
	};
}

function hint(f: GrantFunction, scope: Scope, now: number, request?: GrantTicket) {
	if (scope === "site") return "";
	if (f.site_only) return "只能申请全站权限";
	if (request?.status === "rejected" && request.functions?.includes(f.name) && request.retry_at) {
		if (Date.parse(request.retry_at) > now) return `${moment(request.retry_at)} 后可以再申请`;
	}
	return "用到时会在群里申请";
}

/** 从来没有查到过时，说明没有查到不等于没有权限 */
export function Unknown({ title, problem, lookup }: { title: string; problem?: string; lookup: GrantLookup }) {
	return (
		<Card tone="off" title={title} hint="这不代表没有权限，也不是申请被驳回。">
			{problem && <Problem>{problem}</Problem>}
			<Refresh lookup={lookup} labeled />
		</Card>
	);
}

/** 更新失败时，下面仍是上次查到的内容 */
export function Stale({ at, problem, lookup }: { at: number; problem?: string; lookup: GrantLookup }) {
	return (
		<div role="status" className="flex flex-wrap items-center gap-x-4 gap-y-2 rounded-3xl bg-off py-2 pr-2 pl-4.5">
			<div className="min-w-0 flex-1 basis-48">
				<p>{`${when(new Date(at).toISOString())} 查到的，刚才更新失败`}</p>
				{problem && <Hint>{problem}</Hint>}
			</div>
			<Refresh lookup={lookup} labeled />
		</div>
	);
}

function Refresh({ lookup, labeled }: { lookup: GrantLookup; labeled?: boolean }) {
	return (
		<Button
			className="self-start"
			kind={labeled ? "" : "plain"}
			icon={labeled ? undefined : "refresh"}
			label={labeled ? undefined : "重新查询"}
			state={lookup.isFetching ? "busy" : ""}
			onClick={() => {
				void lookup.refetch();
			}}
		>
			{labeled ? "重新查询" : undefined}
		</Button>
	);
}
