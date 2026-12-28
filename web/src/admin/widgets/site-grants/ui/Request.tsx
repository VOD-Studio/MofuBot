import { useState } from "react";
import { change } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Advanced, Area, Field } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Picks } from "#admin/shared/ui/picks.tsx";
import { moment, when } from "#common/format.ts";
import { hasGrant, isPaused, siteRequest, siteRequestOptions, ticketStatus } from "../model/permissions.ts";
import type { GrantSite } from "../model/types.ts";

const MAX_REASON = 200;

/** 最近一次申请的结果。只说权限，不说事情办完没有 */
export function Request({
	site,
	place,
	robot,
	withdrawPath,
	disabled,
}: {
	site: GrantSite;
	/** 申请用在哪里：群名或网站名 */
	place: string;
	robot: string;
	withdrawPath: string;
	disabled: boolean;
}) {
	const { request } = site;
	const now = Date.now();
	const status = ticketStatus(request, now);
	if (!request || !status) return null;
	const inRoom = site.room_id !== undefined;
	const title = (name: string) => site.functions?.find((f) => f.name === name)?.title || name;
	const names = (request.functions ?? []).map(title).join("、");
	// 有人叫它做事才来申请的，要说清那件事没有做
	const undone = request.continue_until && request.functions?.length === 1 ? names : "";
	const nothing = undone ? `没有新增权限，也没有${undone}。` : "没有新增权限。";
	const again = inRoom ? `还需要的话，在群里重新 @${robot}。` : "需要时可以再申请。";
	const where = names ? `${place} · ${names}` : place;
	const preventsContinue =
		request.continue_until && site.functions?.some((f) => request.functions.includes(f.name) && isPaused(f));

	if (status === "pending")
		return (
			<Card tone="lemon" tape title={inRoom ? "等群主或对方站长授权" : "等对方站长授权"} className="gap-3.5">
				<p className="wrap-anywhere -mt-2.5 text-lg">{where}</p>
				<Facts
					items={[
						["答复期限", moment(request.expires_at)],
						["发起的人", request.requested_by],
					]}
				/>
				<div className="flex flex-wrap items-center gap-x-4 gap-y-2.5">
					<Button
						disabled={disabled}
						onClick={() => {
							if (ticketStatus(request, Date.now()) === "pending") return change("DELETE", withdrawPath);
						}}
					>
						撤回申请
					</Button>
					<Hint>{inRoom ? "只撤回本群这份申请，已有权限不受影响" : "只撤回这份全站申请，已有权限不受影响"}</Hint>
				</div>
				{(request.reason || request.continue_until) && (
					<p className="wrap-anywhere">
						{request.reason}
						{request.continue_until &&
							(preventsContinue
								? "申请中的部分功能已暂停，获准也不会继续执行暂停的操作。"
								: Date.parse(request.continue_until) > now
									? `${when(request.continue_until)} 前授权会接着办，之后授权只对以后有效。`
									: "原来的要求已过期，现在授权只对以后有效。")}
					</p>
				)}
			</Card>
		);

	if (status === "approved") {
		const given = (site.functions ?? []).filter(
			(f) => request.functions.includes(f.name) && hasGrant(f, now) && (!inRoom || f.grant_scope !== "site" || f.room_granted),
		);
		if (given.length === 0)
			return (
				<Card tone="off" title="获准的权限已经失效" hint={where}>
					<p>{`到期或被收回了。${again}`}</p>
				</Card>
			);
		const ends = [
			...new Set(given.map((f) => (f.expires_at ? moment(f.expires_at) : f.permanent ? "长期有效" : "对方没有说明"))),
		];
		return (
			<Card tone="mint" title={inRoom ? "本群申请已获准" : "已授予全站权限"} className="gap-3.5">
				<p className="wrap-anywhere -mt-2.5 text-lg">{`${place} · ${given.map((f) => f.title || f.name).join("、")}`}</p>
				<Facts items={[["权限有效至", ends.join("、")]]} />
				{inRoom && <Hint>这里只看得到权限。那件事办完没有，看群里的消息。</Hint>}
			</Card>
		);
	}

	const waiting = status === "rejected" && request.retry_at && Date.parse(request.retry_at) > now;
	const { heading, tone } = ENDED[status];
	return (
		<Card tone={tone} title={heading} hint={where}>
			<p className="wrap-anywhere">
				{status === "rejected"
					? `${waiting ? `${moment(request.retry_at as string)} 后可以再申请。` : ""}没有新增权限，已有权限不变。`
					: `${nothing}${again}`}
			</p>
		</Card>
	);
}

const ENDED = {
	rejected: { heading: "没有授权", tone: "peach" },
	withdrawn: { heading: "申请已撤回", tone: "off" },
	expired: { heading: "申请无人答复，已过期", tone: "off" },
} as const;

const Facts = ({ items }: { items: [string, string | undefined][] }) => (
	<dl className="grid grid-cols-[repeat(auto-fit,minmax(8rem,1fr))] gap-x-4 gap-y-2.5">
		{items.map(
			([name, value]) =>
				value && (
					<div key={name}>
						<dt className="text-mut text-sm">{name}</dt>
						<dd className="wrap-anywhere">{value}</dd>
					</div>
				),
		)}
	</dl>
);

export function AdvanceRequest({
	path,
	site,
	robot,
	disabled,
}: {
	path: string;
	site: GrantSite;
	robot: string;
	disabled: boolean;
}) {
	const [open, setOpen] = useState(false);
	const [picks, setPicks] = useState<string[]>([]);
	const [reason, setReason] = useState("");
	const [sending, setSending] = useState(false);
	const now = Date.now();
	const options = siteRequestOptions(site, now);
	if (options.length === 0) return null;
	const selected = picks.filter((name) => options.some((f) => f.name === name));

	const close = () => {
		setOpen(false);
		setPicks([]);
		setReason("");
	};
	const send = async () => {
		if (sending || disabled) return;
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
		<Advanced title="提前申请全站权限">
			<Hint>{`一般用不到。只有想让${robot}在这个网站的所有群里都能做某件事时，才需要申请。`}</Hint>
			{open ? (
				<fieldset aria-label="提前申请全站权限" disabled={sending || disabled} className="flex min-w-0 flex-col gap-4">
					{options.some((f) => hasGrant(f, now)) && (
						<Hint>已授权的功能可以重新申请委托。请在理由中说明，只有对方明确勾选才会委托，授权期限按新答复更新。</Hint>
					)}
					<Picks
						label="选择要申请的功能"
						options={options.map((f) => [f.name, hasGrant(f, now) ? `${f.title || f.name}（申请委托）` : f.title || f.name])}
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
				<Button kind="plain" className="self-start" disabled={disabled} onClick={() => setOpen(true)}>
					选择要申请的权限
				</Button>
			)}
		</Advanced>
	);
}
