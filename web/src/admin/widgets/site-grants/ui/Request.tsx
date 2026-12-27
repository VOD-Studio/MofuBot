import { useState } from "react";
import { change } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Area, Field } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Picks } from "#admin/shared/ui/picks.tsx";
import { siteRequest, siteRequestOptions, ticketStatus } from "../model/permissions.ts";
import type { GrantSite } from "../model/types.ts";
import { grantDate } from "./Abilities.tsx";

const MAX_REASON = 200;
const TICKET = {
	pending: { title: "申请中，等站长答复", tone: "lemon" },
	approved: { title: "申请已批准", tone: "mint" },
	rejected: { title: "申请已驳回", tone: "peach" },
	withdrawn: { title: "申请已撤回", tone: "off" },
	expired: { title: "申请已过期", tone: "off" },
} as const;

export function Request({ site, withdrawPath }: { site: GrantSite; withdrawPath: string }) {
	const { request } = site;
	const status = ticketStatus(request, Date.now());
	if (!request || !status) return null;
	const { title, tone } = TICKET[status];
	const heading = status === "pending" && site.room_id ? "申请中，等群主或对方站长答复" : title;
	const names = (request.functions ?? []).map((name) => site.functions?.find((f) => f.name === name)?.title || name);
	const created = grantDate(request.created_at);
	const expiry = grantDate(request.expires_at);
	return (
		<Card tone={tone} title={heading} hint={site.room_id === undefined ? "全站申请" : "当前群的申请"}>
			{names.length > 0 && <p className="wrap-anywhere">{names.join("、")}</p>}
			{request.reason && <p className="wrap-anywhere rounded-[18px] bg-paper px-4 py-3">{request.reason}</p>}
			{site.room_id !== undefined && <Hint>这里只显示权限申请进度。请到群里查看操作确认和执行结果。</Hint>}
			<div className="flex flex-wrap gap-x-4 gap-y-1">
				{created && <Hint>{`提交于 ${created}`}</Hint>}
				{expiry && (status === "pending" || status === "expired") && <Hint>{`答复期限：${expiry}`}</Hint>}
			</div>
			{status === "pending" && (
				<Button
					className="self-start"
					onClick={() => {
						if (ticketStatus(request, Date.now()) === "pending") return change("DELETE", withdrawPath);
					}}
				>
					撤回申请
				</Button>
			)}
		</Card>
	);
}

export function AdvanceRequest({ path, site }: { path: string; site: GrantSite }) {
	const [open, setOpen] = useState(false);
	const [picks, setPicks] = useState<string[]>([]);
	const [reason, setReason] = useState("");
	const [sending, setSending] = useState(false);
	const options = siteRequestOptions(site, Date.now());
	if (options.length === 0) return null;
	const selected = picks.filter((name) => options.some((f) => f.name === name));

	const close = () => {
		setOpen(false);
		setPicks([]);
		setReason("");
	};
	const send = async () => {
		if (sending) return;
		const body = siteRequest(site, selected, reason, Date.now());
		if (!body) return;
		if ([...body.reason].length > MAX_REASON) throw new Error(`理由最多 ${MAX_REASON} 个字`);
		setSending(true);
		try {
			await change("POST", path, body);
			close();
			toast(`已向 ${site.name} 发送全站申请`);
		} finally {
			setSending(false);
		}
	};
	return (
		<Card tone="off" title="提前申请全站权限" hint={`${site.name} · 全站`}>
			<Hint>这是可选的提前申请，不是使用跨站群的前提。批准后，权限会用于对方网站的所有群，不限于某个群。</Hint>
			{open ? (
				<fieldset aria-label="提前申请全站权限" disabled={sending} className="flex min-w-0 flex-col gap-4">
					<Picks
						label="选择要申请的功能"
						options={options.map(({ name, title }) => [name, title || name])}
						value={selected}
						onChange={setPicks}
					/>
					<Field label="理由，站长会看到">
						<Area rows={3} value={reason} onChange={setReason} />
					</Field>
					<div className="flex flex-wrap gap-2">
						<Button kind="primary" disabled={!selected.length} onClick={send}>
							提交全站申请
						</Button>
						<Button kind="plain" onClick={close}>
							取消
						</Button>
					</div>
				</fieldset>
			) : (
				<Button kind="plain" className="self-start" onClick={() => setOpen(true)}>
					选择要申请的功能
				</Button>
			)}
		</Card>
	);
}
