import { Button } from "#admin/shared/ui/button.tsx";
import { Empty, Hint, Problem, Tag } from "#admin/shared/ui/display.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { TONES, type Tone } from "#admin/shared/ui/tone.ts";
import { dated, moment, when } from "#common/format.ts";
import type { GrantManagement } from "../api/manage.ts";
import { hasGrant, isPaused, policyConflict, sortFunctions, ticketStatus } from "../model/permissions.ts";
import type { GrantFunction, GrantSite } from "../model/types.ts";
import { GrantButtons } from "./GrantButtons.tsx";

export interface GrantLookup {
	refetch: () => unknown;
	isFetching: boolean;
}

export function Abilities({
	functions,
	site,
	adminsOnly = false,
	management,
}: {
	functions: readonly GrantFunction[] | null;
	site?: GrantSite;
	adminsOnly?: boolean;
	management?: GrantManagement;
}) {
	const now = Date.now();
	const waiting = ticketStatus(site?.request, now) === "pending" ? (site?.request?.functions ?? []) : [];
	const groups = Map.groupBy(functions ?? [], (f) => f.category?.trim() ?? "");
	return (
		<Card title="功能权限" className="gap-4">
			{!functions?.length ? (
				<Empty>{functions === null ? "未查到功能清单。" : site ? "对方没有在此范围开放任何功能。" : "本站未登记功能。"}</Empty>
			) : (
				[...groups].map(([category, items]) => (
					<section key={category} aria-label={category || "其他功能"} className="flex min-w-0 flex-col gap-2.5">
						{site && <h3 className="wrap-anywhere font-cute px-1 text-lg/6">{category || "其他功能"}</h3>}
						<ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,18.75rem),1fr))] gap-3">
							{sortFunctions(items, waiting, now).map((f) => (
								<Ability
									key={f.name}
									fn={f}
									site={site}
									now={now}
									waiting={waiting.includes(f.name)}
									adminsOnly={adminsOnly}
									management={management}
								/>
							))}
						</ul>
					</section>
				))
			)}
		</Card>
	);
}

function Ability({
	fn: f,
	site,
	now,
	waiting,
	adminsOnly,
	management,
}: {
	fn: GrantFunction;
	site?: GrantSite;
	now: number;
	waiting: boolean;
	adminsOnly: boolean;
	management?: GrantManagement;
}) {
	const inRoom = site?.room_id !== undefined;
	const granted = hasGrant(f, now);
	const paused = isPaused(f);
	const conflict = site && policyConflict(f, adminsOnly);
	const expired = f.expires_at !== undefined && Date.parse(f.expires_at) <= now;
	const color: Tone = paused || conflict ? "off" : granted ? "mint" : waiting ? "lemon" : "off";
	const source =
		inRoom &&
		granted &&
		(f.grant_scope === "site"
			? "继承全站授权"
			: f.room_granted || f.grant_scope === "room"
				? "本群直接授权"
				: "对方未说明授权来源");
	const until = granted && (f.expires_at ? `至 ${dated(f.expires_at)}` : f.permanent ? "长期有效" : "");
	const supporting = [source, inRoom && granted && f.grant_scope === "site" && f.room_granted && "另有本群授权", until]
		.filter(Boolean)
		.join(" · ");
	const request = site?.request;
	const pending = waiting && request ? `到 ${moment(request.expires_at)}` : "";
	return (
		<li className={`flex min-w-0 flex-col gap-2.5 rounded-[28px] px-4.5 py-4 ${TONES[color]}`}>
			<div>
				<h4 className="wrap-anywhere font-cute text-[19px]/7">{f.title || f.name}</h4>
				{f.description && <Hint>{f.description}</Hint>}
			</div>
			<div className="flex flex-wrap gap-1.5">
				{granted ? (
					<Tag tone="mint">{site ? "已授权" : "可用"}</Tag>
				) : (
					<Tag tone={expired ? "peach" : "paper"}>{!site ? "已停用" : expired ? "已到期" : "未授权"}</Tag>
				)}
				{waiting && <Tag tone="lemon">等授权</Tag>}
				{f.site_paused && <Tag tone="peach">全站已暂停</Tag>}
				{f.paused && <Tag tone="peach">本范围已暂停</Tag>}
				{conflict && <Tag tone="peach">指挥条件可能冲突</Tag>}
				{f.approval && <Tag tone="sky">支持单次审批</Tag>}
				{granted && f.delegated && <Tag tone="mint">已委托本站管理员</Tag>}
			</div>
			{supporting && <Hint>{supporting}</Hint>}
			{pending && <Hint>{pending}</Hint>}
			{f.confirm && <Hint>执行前需由符合资格的人员确认。</Hint>}
			{site && <Eligibility fn={f} adminsOnly={adminsOnly} />}
			{inRoom && !granted && !waiting && !paused && (
				<Hint>
					{f.site_only
						? "只能申请全站权限"
						: request?.status === "rejected" &&
								request.functions.includes(f.name) &&
								request.retry_at &&
								Date.parse(request.retry_at) > now
							? `${moment(request.retry_at)} 后可以再申请`
							: "有资格的人在群里提出请求时，机器人可发起本群申请。"}
				</Hint>
			)}
			{site && management && <GrantButtons site={site} functions={[f]} management={management} now={now} />}
		</li>
	);
}

function Eligibility({ fn: f, adminsOnly }: { fn: GrantFunction; adminsOnly: boolean }) {
	const who =
		f.ask === "room_admin"
			? "群主或群管理员"
			: f.ask === "local_admin"
				? "对方网站的群主或群管理员"
				: f.ask === "local_user"
					? "对方网站的本地用户"
					: "对方未说明发起人资格";
	return (
		<div className="flex flex-col gap-1">
			<Hint>{f.ask ? `默认发起人：${who}` : who}</Hint>
			{policyConflict(f, adminsOnly) && (
				<Hint>
					{f.ask === "room_admin"
						? "本站只听本站管理员，对方还要求群管理资格。发起人须同时符合两边的要求；可调整此站指挥策略，但不会放宽对方的限制。"
						: "本站只听本站管理员，对方要求使用对方网站的账号。要让对方的成员发起，请调整此站指挥策略。"}
				</Hint>
			)}
			{f.delegated ? (
				<Hint>对方已明确委托，有资格的本站管理员可按对方规则发起，仍需确认。</Hint>
			) : (
				f.delegation && <Hint>尚未委托本站管理员；授予委托须经对方明确同意。</Hint>
			)}
			{f.approval && <Hint>没有直接资格或委托的人，符合本站策略后可以申请单次审批，获批后还需本人确认。</Hint>}
		</div>
	);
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
				<Hint>仅供查看，刷新成功前不能管理授权。</Hint>
				{problem && <Problem>{problem}</Problem>}
			</div>
			<Refresh lookup={lookup} labeled />
		</div>
	);
}

export function Refresh({ lookup, labeled }: { lookup: GrantLookup; labeled?: boolean }) {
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
