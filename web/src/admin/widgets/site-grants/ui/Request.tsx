import { useState } from "react";
import { change } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint, Problem, Tag } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Area, Check, Field } from "#admin/shared/ui/field.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { moment, when } from "#common/format.ts";
import { hasGrant, isPaused, siteRequest, siteRequestOptions, ticketStatus } from "../model/permissions.ts";
import type { GrantSite } from "../model/types.ts";

const MAX_REASON = 200;
const ENDED = {
	rejected: "没有授权",
	withdrawn: "申请已撤回",
	expired: "申请无人答复，已过期",
};

/** 最近一次申请的结果。只说权限，不说事情办完没有 */
export function Request({
	site,
	place,
	robot,
	withdrawPath,
	disabled,
	open,
	onOpenChange,
}: {
	site: GrantSite;
	place: string;
	robot: string;
	withdrawPath: string;
	disabled: boolean;
	open: boolean;
	onOpenChange: (open: boolean) => void;
}) {
	const { request } = site;
	const now = Date.now();
	const status = ticketStatus(request, now);
	if (!request || !status) return null;
	const inRoom = site.room_id !== undefined;
	const names = request.functions.map((name) => site.functions?.find((f) => f.name === name)?.title || name).join("、");
	const pending = status === "pending";
	const title = pending
		? inRoom
			? "等群主或对方站长授权"
			: "等对方站长授权"
		: status === "approved"
			? inRoom
				? "上次本群申请已获准"
				: "上次全站申请已获准"
			: ENDED[status];
	const given = site.functions?.filter(
		(f) => request.functions.includes(f.name) && hasGrant(f, now) && (!inRoom || f.grant_scope !== "site" || f.room_granted),
	);
	const again = inRoom ? `还需要的话，在群里重新 @${robot}。` : "需要时可以再申请。";
	const preventsContinue =
		request.continue_until && site.functions?.some((f) => request.functions.includes(f.name) && isPaused(f));
	return (
		<>
			<button
				type="button"
				onClick={() => onOpenChange(true)}
				className="flex min-h-12 min-w-0 flex-wrap items-center gap-x-3 gap-y-1 rounded-2xl bg-off/70 px-4 py-2 text-left hover:bg-off"
			>
				<Tag
					tone={pending ? "lemon" : status === "rejected" ? "peach" : "paper"}
					className="h-auto min-h-6.5 max-w-full whitespace-normal"
				>
					{title}
				</Tag>
				<span className="min-w-0 flex-1 basis-28 truncate text-sm">{names}</span>
				{pending && <span className="text-mut text-sm">{`到 ${moment(request.expires_at)}`}</span>}
				<Icon name="next" size={16} />
			</button>
			{open && (
				<Dialog
					title={title}
					onClose={() => onOpenChange(false)}
					actions={
						pending && (
							<Button
								disabled={disabled}
								onClick={async () => {
									if (ticketStatus(request, Date.now()) !== "pending") throw new Error("权限状态已变化，请刷新后重试");
									await change("DELETE", withdrawPath);
									onOpenChange(false);
								}}
							>
								撤回申请
							</Button>
						)
					}
				>
					<p className="wrap-anywhere">{names ? `${place} · ${names}` : place}</p>
					{request.requested_by && <Hint>{`发起的人：${request.requested_by}`}</Hint>}
					{request.reason && <p className="wrap-anywhere whitespace-pre-wrap">{request.reason}</p>}
					{pending ? (
						<>
							<Hint>{`答复期限：${moment(request.expires_at)}`}</Hint>
							{request.continue_until && (
								<p>
									{preventsContinue
										? "申请中的部分功能已暂停，获准也不会继续执行暂停的操作。"
										: Date.parse(request.continue_until) > now
											? `${when(request.continue_until)} 前授权会接着办，之后授权只对以后有效。`
											: "原来的要求已过期，现在授权只对以后有效。"}
								</p>
							)}
							<Hint>{inRoom ? "只撤回本群这份申请，已有权限不受影响" : "只撤回这份全站申请，已有权限不受影响"}</Hint>
						</>
					) : status === "approved" ? (
						<>
							{!given ? (
								<Hint>未查到功能清单。</Hint>
							) : given.length ? (
								<ul className="flex flex-col gap-2">
									{given.map((f) => (
										<li
											key={f.name}
											className="wrap-anywhere"
										>{`${f.title || f.name} · ${f.expires_at ? `至 ${moment(f.expires_at)}` : f.permanent ? "长期有效" : "对方没有说明有效期"}`}</li>
									))}
								</ul>
							) : (
								<Hint>{`到期或被收回了。${again}`}</Hint>
							)}
							{inRoom && <Hint>这里只看得到权限。那件事办完没有，看群里的消息。</Hint>}
						</>
					) : status === "rejected" ? (
						<p>{`${request.retry_at && Date.parse(request.retry_at) > now ? `${moment(request.retry_at)} 后可以再申请。` : ""}没有新增权限，已有权限不变。`}</p>
					) : (
						<p>{`${request.continue_until && request.functions.length === 1 ? `没有新增权限，也没有${names}。` : "没有新增权限。"}${again}`}</p>
					)}
				</Dialog>
			)}
		</>
	);
}

export function AdvanceRequest({
	path,
	site,
	initial,
	disabled,
	onClose,
}: {
	path: string;
	site: GrantSite;
	initial: string[];
	disabled: boolean;
	onClose: () => void;
}) {
	const now = Date.now();
	const options = siteRequestOptions(site, now);
	// 同一项在授权前后分别是申请权限和申请委托，不把用户选中的一种悄悄换成另一种。
	const [picks, setPicks] = useState(
		() => new Map(options.filter((f) => initial.includes(f.name)).map((f) => [f.name, hasGrant(f, now)])),
	);
	const [reason, setReason] = useState("");
	const [sending, setSending] = useState(false);
	const selected = options.filter((f) => picks.get(f.name) === hasGrant(f, now));
	const delegates = selected.filter((f) => picks.get(f.name));
	const names = delegates.map((f) => f.title || f.name).join("、");
	const note = names ? `请将「${names}」委托给本站管理员发起。` : "";
	const prefix = [...note].length > MAX_REASON / 2 ? "请将所选已有授权的功能委托给本站管理员发起。" : note;
	const message = [prefix, reason.trim()].filter(Boolean).join("\n");
	const length = [...message].length;
	const changed = picks.size !== selected.length;
	const send = async () => {
		const at = Date.now();
		const body = siteRequest(site, [...picks.keys()], message, at);
		if (disabled || !body || body.functions.length !== picks.size || selected.some((f) => hasGrant(f, at) !== picks.get(f.name)))
			throw new Error("权限状态已变化，请刷新后重试");
		if (length > MAX_REASON) throw new Error(`理由最多 ${MAX_REASON} 个字`);
		setSending(true);
		try {
			await change("POST", path, body);
			toast(`已向 ${site.name} 发送全站申请`);
		} finally {
			setSending(false);
		}
	};
	return (
		<Dialog
			title="申请权限"
			onClose={onClose}
			onSave={send}
			saveLabel="提交全站申请"
			saveDisabled={disabled || !selected.length || changed || length > MAX_REASON}
		>
			<Hint>{`向 ${site.name} 申请全站权限，获准后适用于该站的所有群。`}</Hint>
			<fieldset disabled={sending || disabled} className="flex min-w-0 flex-col gap-2">
				<legend className="pb-2 font-cute text-lg">选择要申请的功能</legend>
				{options.map((f) => {
					const granted = hasGrant(f, now);
					return (
						<div key={f.name} className="rounded-2xl bg-off px-4 py-1.5">
							<Check
								label={granted ? `${f.title || f.name}（申请委托）` : f.title || f.name}
								note={granted ? "已有授权，申请委托本站管理员发起" : f.description}
								value={picks.get(f.name) === granted}
								onChange={(on) => {
									const next = new Map(picks);
									if (on) next.set(f.name, granted);
									else next.delete(f.name);
									setPicks(next);
								}}
							/>
						</div>
					);
				})}
				{(changed || !options.length) && <Problem>权限状态已变化，请刷新后重试</Problem>}
			</fieldset>
			{prefix && <Hint>对方明确同意后才会委托，授权期限以新答复为准。</Hint>}
			<Field label="理由，站长会看到" note={`${length} / ${MAX_REASON}`}>
				{prefix && <Hint>{prefix}</Hint>}
				<Area value={reason} onChange={setReason} />
			</Field>
			{length > MAX_REASON && <Problem>{`理由最多 ${MAX_REASON} 个字`}</Problem>}
		</Dialog>
	);
}
