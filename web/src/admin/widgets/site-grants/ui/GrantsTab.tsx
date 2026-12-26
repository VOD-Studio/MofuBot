import { useState } from "react";
import type { Grants, Settings, SiteFunction } from "#admin/entities/site/model/types.ts";
import { amend, change, useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Empty, Hint, Tag } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Area, Check, Field } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { TONES } from "#admin/shared/ui/tone.ts";
import { number, when } from "#common/format.ts";

const STATE = {
	granted: { label: "已授权", tone: "mint" },
	waiting: { label: "等站长答复", tone: "lemon" },
	missing: { label: "没有授权", tone: "off" },
} as const;

/** 机器人在这个网站的权限：看站长同意了哪些，没有的向站长申请 */
export function GrantsTab({ base }: { base: string }) {
	// 站长在网站上点同意后，这里自己变过来
	const grants = useData<Grants>(`${base}/grants`, ({ request }) => (request && !request.answered_at ? 3000 : 15_000));
	const { functions } = useData<{ functions: SiteFunction[] }>(`${base}/functions`);
	const settings = useData<Settings>(`${base}/settings`);
	const [picked, setPicked] = useState<ReadonlySet<string>>(new Set());
	const [reason, setReason] = useState("");
	const list = functions.filter((f) => f.grant);
	if (list.length === 0)
		return (
			<Empty title="没有要授权的功能">网站还没有登记这类功能，例如踢人、发内容、开游戏。登记方法见接入协议里的 grant。</Empty>
		);

	const { request } = grants;
	const waiting = request && !request.answered_at ? request : null;
	const stateOf = ({ name }: SiteFunction): keyof typeof STATE => {
		if (grants.all || grants.functions.includes(name)) return "granted";
		return waiting?.all || waiting?.functions?.includes(name) ? "waiting" : "missing";
	};
	const missing = list.filter((f) => stateOf(f) !== "granted");
	const chosen = missing.filter((f) => picked.has(f.name)).map((f) => f.name);
	const ask = async (body: { all: true } | { functions: string[] }) => {
		await change("POST", `${base}/grants`, { ...body, reason });
		setPicked(new Set());
		setReason("");
		toast("申请交给网站了，等站长答复");
	};
	const pick = (name: string) => {
		const next = new Set(picked);
		if (!next.delete(name)) next.add(name);
		setPicked(next);
	};
	return (
		<Columns className="lg:grid-cols-[minmax(0,1fr)_22rem]">
			<Column className="gap-4">
				<ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,18rem),1fr))] gap-3">
					{list.map((f) => {
						const state = stateOf(f);
						const on = picked.has(f.name);
						const look = "flex h-full w-full flex-col items-start gap-2 rounded-[28px] px-5 py-4 text-left transition-colors";
						const body = (
							<>
								<span className="wrap-anywhere">{f.title || f.name}</span>
								<span className="wrap-anywhere text-mut text-sm">{f.description}</span>
								<span className="mt-auto flex flex-wrap gap-1.5">
									<Tag tone={STATE[state].tone}>{STATE[state].label}</Tag>
									{f.risk === "confirm" && <Tag tone="paper">每次先问本人</Tag>}
								</span>
							</>
						);
						return (
							<li key={f.name}>
								{state === "granted" ? (
									<div className={cn(look, TONES.mint)}>{body}</div>
								) : (
									<button
										type="button"
										aria-pressed={on}
										onClick={() => pick(f.name)}
										className={cn(look, "aria-pressed:bg-lilac", TONES[STATE[state].tone])}
									>
										{body}
									</button>
								)}
							</li>
						);
					})}
				</ul>
				<Hint>同意和收回都在网站的授权页面里，由站长本人操作，这里只能申请。</Hint>
			</Column>
			<Column className="gap-4">
				{waiting && (
					<Card tone="lemon" tape title="等站长答复" hint={`${when(waiting.requested_at)} 提出`} className="gap-2!">
						<p>
							{waiting.all ? "申请了全部功能，包括以后新增的。" : `申请了 ${number(waiting.functions?.length ?? 0)} 项功能。`}
						</p>
						{waiting.reason && <p className="wrap-anywhere text-mut">{waiting.reason}</p>}
						<Hint>再次申请会代替这一次。</Hint>
					</Card>
				)}
				{missing.length > 0 ? (
					<Card tone="sky" title="申请权限" hint="先在旁边选，也可以一次申请全部">
						<Field label="理由" help="站长会看到">
							<Area value={reason} onChange={setReason} rows={2} maxLength={200} placeholder="想帮忙管理聊天室" />
						</Field>
						<div className="grid grid-cols-2 gap-2.5">
							<Button kind="primary" disabled={chosen.length === 0} onClick={() => ask({ functions: chosen })}>
								{chosen.length > 0 ? `申请 ${number(chosen.length)} 项` : "申请选中的"}
							</Button>
							<Button onClick={() => ask({ all: true })}>申请全部</Button>
						</div>
					</Card>
				) : (
					<Card tone="mint" title="都授权了" hint={grants.all ? "以后新增的功能也能直接用" : "以后新增的功能要再申请"} />
				)}
				<Card tone="off" title="谁能让它做">
					<Check
						label="只听管理员的"
						help="关掉时，网站里有相应权限的人都能叫它做。没有人叫它时，它不会自己动手。"
						value={settings.grant_admin_only}
						onChange={(value) => amend<Settings>(`${base}/settings`, (now) => ({ ...now, grant_admin_only: value }))}
					/>
				</Card>
			</Column>
		</Columns>
	);
}
