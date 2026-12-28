import { useState } from "react";
import { Button } from "#admin/shared/ui/button.tsx";
import { Empty, Hint, Problem, Tag } from "#admin/shared/ui/display.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { dated, moment, when } from "#common/format.ts";
import type { GrantManagement } from "../api/manage.ts";
import { hasGrant, isPaused, policyConflict, sortFunctions, ticketStatus } from "../model/permissions.ts";
import type { GrantFunction, GrantSite } from "../model/types.ts";
import { GrantButtons } from "./GrantButtons.tsx";

export interface GrantLookup {
	refetch: () => unknown;
	isFetching: boolean;
}

interface Controls {
	site: GrantSite;
	management: GrantManagement;
	adminsOnly: boolean;
	requestable: readonly GrantFunction[];
	onApply: (name: string) => void;
}

export function Abilities({
	functions,
	...controls
}: { functions: readonly GrantFunction[] | null } & (Controls | { site?: undefined })) {
	const { site } = controls;
	if (!functions?.length)
		return (
			<Empty>{functions === null ? "未查到功能清单。" : site ? "对方没有在此范围开放任何功能。" : "本站未登记功能。"}</Empty>
		);
	const now = Date.now();
	const waiting = ticketStatus(site?.request, now) === "pending" ? (site?.request?.functions ?? []) : [];
	const groups = Map.groupBy(functions, (f) => f.category?.trim() ?? "");
	return (
		<div className="@container flex min-w-0 flex-col gap-6">
			{[...groups].map(([category, items]) => (
				<section
					key={category}
					className="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-1.5 @min-[42rem]:grid-cols-[minmax(0,1.2fr)_minmax(0,0.7fr)_minmax(0,1fr)_13.25rem]"
				>
					<div className="col-span-full grid grid-cols-subgrid items-center px-4.5 text-mut text-sm">
						<h3 className="wrap-anywhere font-cute text-xl text-ink">
							{category || (groups.size > 1 ? "其他功能" : "功能权限")}
						</h3>
						<span className="hidden @min-[42rem]:block">{site ? "授权状态" : "状态"}</span>
						<span className="hidden @min-[42rem]:block">使用条件</span>
						{controls.site &&
							!controls.site.problem &&
							(controls.site.can_pause || controls.site.can_release || controls.requestable.length > 0) && (
								<span className="hidden text-right @min-[42rem]:block">管理</span>
							)}
					</div>
					<ul className="col-span-full grid grid-cols-subgrid gap-y-1.5">
						{sortFunctions(items, waiting, now).map((f) => (
							<Ability
								key={f.name}
								fn={f}
								now={now}
								waiting={waiting.includes(f.name)}
								controls={controls.site ? controls : undefined}
							/>
						))}
					</ul>
				</section>
			))}
		</div>
	);
}

function Ability({ fn: f, now, waiting, controls }: { fn: GrantFunction; now: number; waiting: boolean; controls?: Controls }) {
	const [open, setOpen] = useState(false);
	const site = controls?.site;
	const inRoom = site?.room_id !== undefined;
	const granted = hasGrant(f, now);
	const paused = isPaused(f);
	const expired = f.expires_at !== undefined && Date.parse(f.expires_at) <= now;
	const source =
		inRoom &&
		granted &&
		(f.grant_scope === "site"
			? "继承全站授权"
			: f.room_granted || f.grant_scope === "room"
				? "本群直接授权"
				: "对方未说明授权来源");
	const request = site?.request;
	const retry = request?.status === "rejected" && request.functions.includes(f.name) && request.retry_at;
	const title = f.title || f.name;
	const conflict = controls && policyConflict(f, controls.adminsOnly);
	const who = requester(f);
	const condition = granted && f.delegated ? "已委托本站管理员" : f.approval ? "支持单次审批" : who;
	return (
		<li className="col-span-full grid min-w-0 grid-cols-subgrid items-center gap-y-2 rounded-3xl bg-off/65 px-4.5 py-3.5 transition-colors hover:bg-off">
			<h4 className="min-w-0">
				<button
					type="button"
					aria-expanded={open}
					onClick={() => setOpen(!open)}
					className="group flex min-h-11 w-full flex-col justify-center gap-0.5 rounded-xl text-left"
				>
					<span className="flex max-w-full items-center gap-1.5">
						<span className="wrap-anywhere min-w-0 font-cute text-[19px]/6.5">{title}</span>
						<Icon name="next" size={16} className="shrink-0 transition-transform group-aria-expanded:rotate-90" />
					</span>
					{f.description && (
						<span className="wrap-anywhere line-clamp-1 text-mut text-sm group-aria-expanded:line-clamp-none">
							{f.description}
						</span>
					)}
				</button>
			</h4>
			<div className="flex min-w-0 max-w-36 flex-col items-end gap-1.5 text-right @min-[42rem]:items-start @min-[42rem]:text-left [&>span]:h-auto [&>span]:min-h-6.5 [&>span]:max-w-full [&>span]:whitespace-normal">
				{paused ? (
					<Tag>{f.site_paused ? "全站已暂停" : "已暂停"}</Tag>
				) : granted ? (
					<Tag tone="mint">{site ? "已授权" : "可用"}</Tag>
				) : !waiting ? (
					<Tag tone={expired ? "peach" : "off"}>{!site ? "已停用" : expired ? "已到期" : "未授权"}</Tag>
				) : null}
				{waiting && <Tag tone="lemon">待答复</Tag>}
				{paused && granted && <Hint>保留授权</Hint>}
				{source && <Hint>{source}</Hint>}
			</div>
			<div className="col-span-full flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-[15px] @min-[27rem]:col-span-1 @min-[42rem]:flex-col @min-[42rem]:items-start">
				{site && <span className="wrap-anywhere">{condition}</span>}
				{conflict && (
					<Tag className="h-auto min-h-6.5 max-w-full whitespace-normal" tone="peach">
						指挥条件可能冲突
					</Tag>
				)}
				{f.confirm && <Hint>执行前需确认</Hint>}
				{inRoom && !granted && f.site_only && <Hint>只能申请全站权限</Hint>}
				{retry && Date.parse(retry) > now && <Hint>{`${moment(retry)} 后可以再申请`}</Hint>}
			</div>
			{controls && (
				<div className="col-span-full flex min-w-0 flex-wrap items-center justify-end gap-1 empty:hidden @min-[27rem]:col-span-1">
					{controls.requestable.includes(f) && (
						<Button
							kind="plain"
							className="bg-sky px-3.5 text-base"
							disabled={controls.management.disabled}
							onClick={() => controls.onApply(f.name)}
						>
							{granted ? "申请委托" : "申请权限"}
						</Button>
					)}
					<GrantButtons label={title} site={controls.site} fn={f} management={controls.management} now={now} />
				</div>
			)}
			{open && (
				<div className="col-span-full flex min-w-0 flex-col gap-1.5 rounded-2xl bg-paper px-4 py-3">
					<Hint>{f.revision ? `${f.name} · ${f.revision}` : f.name}</Hint>
					{granted && site && (
						<Hint>{f.expires_at ? `至 ${dated(f.expires_at)}` : f.permanent ? "长期有效" : "对方没有说明有效期"}</Hint>
					)}
					{inRoom && granted && f.grant_scope === "site" && f.room_granted && <Hint>另有本群授权</Hint>}
					{waiting && request && <Hint>{`到 ${moment(request.expires_at)}`}</Hint>}
					{f.paused && <Hint>本范围已暂停</Hint>}
					{f.confirm && <Hint>执行前需由符合资格的人员确认。</Hint>}
					{controls && <Eligibility fn={f} adminsOnly={controls.adminsOnly} />}
					{inRoom && !granted && !waiting && !paused && !f.site_only && !(retry && Date.parse(retry) > now) && (
						<Hint>有资格的人在群里提出请求时，机器人可发起本群申请。</Hint>
					)}
					{inRoom && (source || f.site_paused) && (
						<Hint>本群只能交还直接授权；继承来的全站权限须切换到全站管理。全站暂停不能在群里解除。</Hint>
					)}
				</div>
			)}
		</li>
	);
}

function requester(f: GrantFunction) {
	return f.ask === "room_admin"
		? "群主或群管理员"
		: f.ask === "local_admin"
			? "对方网站的群主或群管理员"
			: f.ask === "local_user"
				? "对方网站的本地用户"
				: "对方未说明发起人资格";
}

function Eligibility({ fn: f, adminsOnly }: { fn: GrantFunction; adminsOnly: boolean }) {
	const who = requester(f);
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
			<Refresh lookup={lookup} />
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
			<Refresh lookup={lookup} />
		</div>
	);
}

function Refresh({ lookup }: { lookup: GrantLookup }) {
	return (
		<Button
			className="self-start"
			state={lookup.isFetching ? "busy" : ""}
			onClick={() => {
				void lookup.refetch();
			}}
		>
			重新查询
		</Button>
	);
}
