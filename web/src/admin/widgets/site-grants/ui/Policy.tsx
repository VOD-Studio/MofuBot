import type { Settings } from "#admin/entities/site/model/types.ts";
import { amend } from "#admin/shared/api/query.ts";
import { useAhead } from "#admin/shared/ui/action.ts";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Check, Field } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { changePeerPolicy, type PeerPolicy, peerPolicy } from "../model/permissions.ts";

export function Policy({ path, name, chat, peer }: { path: string; name: string; chat: Settings["chat"]; peer?: string }) {
	const policy = peer === undefined ? "inherit" : peerPolicy(chat.peer_admins_only, peer);
	const [value, saving, set] = useAhead<PeerPolicy>(policy, (next) => {
		if (peer === undefined) return;
		return amend<Settings>(path, (current) => ({
			...current,
			chat: { ...current.chat, peer_admins_only: changePeerPolicy(current.chat.peer_admins_only, peer, next) },
		}));
	});
	const inherited = chat.admins_only ? "继承本站默认（仅本站管理员）" : "继承本站默认（不附加管理员限制）";
	return (
		<Card tone="off" title="谁能叫它做" className="gap-2.5">
			{peer === undefined ? (
				<Check
					label={`默认只听${name}管理员的`}
					help="没有单独设置的互通站点也沿用此默认。关掉不等于授权：群所属网站仍会核对发起人资格。"
					value={chat.admins_only}
					onChange={(admins_only) => amend<Settings>(path, (current) => ({ ...current, chat: { ...current.chat, admins_only } }))}
				/>
			) : (
				<>
					<fieldset disabled={saving}>
						<Field label="此站指挥策略">
							<Choice
								value={value}
								options={[
									{ value: "inherit", label: inherited },
									{ value: "admins", label: "仅本站管理员" },
									{ value: "open", label: "不附加管理员限制" },
								]}
								onChange={(next) => void set(next as PeerPolicy)}
							/>
						</Field>
					</fieldset>
					<Hint>这只控制本站是否接受对方群里的指挥。对方网站仍会核对资格、审批和授权；放开不会赋予任何群管理权限。</Hint>
				</>
			)}
		</Card>
	);
}
