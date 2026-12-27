import { Button } from "#admin/shared/ui/button.tsx";
import { Empty, Hint, Problem, Tag } from "#admin/shared/ui/display.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { locale } from "#common/format.ts";
import { hasGrant, ticketStatus } from "../model/permissions.ts";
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
}: {
	functions: GrantFunction[];
	scope: Scope;
	lookup?: GrantLookup;
	request?: GrantTicket;
}) {
	const now = Date.now();
	const pending = ticketStatus(request, now) === "pending" ? request : undefined;
	return (
		<Card title="功能权限" actions={lookup && <Refresh lookup={lookup} />}>
			{functions.length === 0 ? (
				<Empty>此范围没有列出可查看的功能。</Empty>
			) : (
				<ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,16rem),1fr))] gap-3">
					{functions.map((f) => (
						<Ability key={f.name} value={f} scope={scope} now={now} pending={pending} />
					))}
				</ul>
			)}
		</Card>
	);
}

function Ability({ value, scope, now, pending }: { value: GrantFunction; scope: Scope; now: number; pending?: GrantTicket }) {
	const { title, name, description, confirm, expires_at, permanent, site_only } = value;
	const granted = hasGrant(value, now);
	const waiting = !granted && pending?.functions?.includes(name);
	const expiry = grantDate(expires_at);
	const expired = expires_at !== undefined && Date.parse(expires_at) <= now;
	const status = abilityStatus(scope, granted, expired);
	return (
		<li className="flex min-w-0 flex-col gap-2.5 rounded-[28px] bg-off px-4.5 py-4">
			<h3 className="wrap-anywhere font-cute text-lg/6.5">{title || name}</h3>
			{description && <Hint>{description}</Hint>}
			<div className="mt-auto flex flex-wrap gap-1.5">
				{waiting ? <Tag tone="lemon">申请中</Tag> : <Tag tone={granted ? "mint" : expired ? "peach" : "paper"}>{status}</Tag>}
				{confirm && <Tag tone="paper">每次执行前需本人确认</Tag>}
				{scope !== "home" && site_only && <Tag tone="paper">仅可全站申请</Tag>}
				{scope === "room" && !pending && !granted && !site_only && <Tag tone="sky">可在群里按需申请</Tag>}
			</div>
			{scope !== "home" && (granted || expired) && (
				<Hint>{expiry ? `授权有效期至 ${expiry}` : permanent ? "长期有效" : "对方未提供有效期"}</Hint>
			)}
		</li>
	);
}

function abilityStatus(scope: Scope, granted: boolean, expired: boolean) {
	if (granted) return scope === "site" ? "全站可用" : "可用";
	if (scope === "home") return "已停用";
	if (expired) return "授权已过期";
	return scope === "site" ? "未获全站授权" : "尚未授权";
}

export function QueryProblem({ title, problem, lookup }: { title: string; problem?: string; lookup: GrantLookup }) {
	return (
		<Card tone="off" title={title}>
			{problem && <Problem>{problem}</Problem>}
			<Refresh lookup={lookup} labeled />
		</Card>
	);
}

function Refresh({ lookup, labeled }: { lookup: GrantLookup; labeled?: boolean }) {
	return (
		<Button
			className="self-start"
			kind={labeled ? "" : "plain"}
			icon="refresh"
			label={labeled ? undefined : "刷新"}
			state={lookup.isFetching ? "busy" : ""}
			onClick={() => {
				void lookup.refetch();
			}}
		>
			{labeled ? "重新查询" : undefined}
		</Button>
	);
}

export function grantDate(value?: string) {
	if (!value || !Number.isFinite(Date.parse(value))) return undefined;
	return new Date(value).toLocaleString(locale, { dateStyle: "medium", timeStyle: "short" });
}
