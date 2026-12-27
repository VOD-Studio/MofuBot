import { useState } from "react";
import { change } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Area, Field } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { when } from "#common/format.ts";
import { type GrantSite, waiting } from "../model/types.ts";

/** 与服务端的上限一致 */
const MAX_REASON = 200;

/** 向对方站长申请，或者正在等的那次申请 */
export function Request({ base, site, picked }: { base: string; site: GrantSite; picked: string[] }) {
	const [reason, setReason] = useState("");
	const all = site.functions ?? [];
	const { request } = site;
	if (request && waiting(site)) {
		const names = request.functions.map((name) => all.find((f) => f.name === name)?.title || name);
		return (
			<Card tone="lemon" tape title="等站长答复" hint={when(request.created_at)}>
				<p className="wrap-anywhere">{names.length === all.length ? "全部权限" : names.join("、")}</p>
				{request.reason && <p className="wrap-anywhere rounded-[18px] bg-paper px-4 py-3">{request.reason}</p>}
				<Button onClick={() => change("DELETE", `${base}/grants/${encodeURIComponent(site.id)}`)}>撤回申请</Button>
			</Card>
		);
	}
	if (all.every((f) => f.granted))
		return (
			<Card tone="mint" tape title="都能用了">
				<p>以后新增的功能要再申请。站长随时可以收回，收回后马上生效。</p>
			</Card>
		);
	const ask = async (what: { functions: string[] } | { all: true }) => {
		if (reason.length > MAX_REASON) throw new Error(`理由最多 ${MAX_REASON} 个字`);
		await change("POST", `${base}/grants`, { site: site.id, reason: reason.trim(), ...what });
		setReason("");
		toast("发给站长了");
	};
	return (
		<Card tone="sky" tape title="向站长申请" hint="先在旁边选，也可以一次要全部。">
			{request?.status === "rejected" && <Hint>上次的申请，对方站长没有同意。</Hint>}
			{request?.status === "expired" && <Hint>上次的申请过期了，对方站长没有答复。</Hint>}
			<Field label="理由，站长会看到">
				<Area rows={3} value={reason} placeholder="想帮忙管管发广告的人" onChange={setReason} />
			</Field>
			<div className="grid grid-cols-2 gap-2.5">
				<Button kind="primary" disabled={picked.length === 0} onClick={() => ask({ functions: picked })}>
					{picked.length > 0 ? `申请 ${picked.length} 项` : "申请选中的"}
				</Button>
				<Button onClick={() => ask({ all: true })}>申请全部</Button>
			</div>
		</Card>
	);
}
