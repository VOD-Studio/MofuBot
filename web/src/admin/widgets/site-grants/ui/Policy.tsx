import type { Settings } from "#admin/entities/site/model/types.ts";
import { amend } from "#admin/shared/api/query.ts";
import { useAhead } from "#admin/shared/ui/action.ts";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Check } from "#admin/shared/ui/field.tsx";
import { Tip } from "#admin/shared/ui/tip.tsx";
import { changePeerPolicy, type PeerPolicy, peerPolicy } from "../model/permissions.ts";

export function Policy({ path, name, chat, peer }: { path: string; name: string; chat: Settings["chat"]; peer?: string }) {
	const policy = peer === undefined ? "inherit" : peerPolicy(chat.peer_admins_only, peer);
	const [value, saving, set] = useAhead<PeerPolicy>(policy, (next) => {
		if (peer === undefined) return;
		return amend<Settings>(
			path,
			(current) => ({
				...current,
				chat: { ...current.chat, peer_admins_only: changePeerPolicy(current.chat.peer_admins_only, peer, next) },
			}),
			{ cacheResponse: true },
		);
	});
	const inherited = chat.admins_only ? "继承本站默认（仅本站管理员）" : "继承本站默认（不附加管理员限制）";
	return (
		<div className="rounded-3xl bg-off px-4.5 py-2.5 [--field:var(--paper)]">
			{peer === undefined ? (
				<Check
					label={`默认只听${name}管理员的`}
					help="没有单独设置的互通站点也沿用此默认。关掉不等于授权：群所属网站仍会核对发起人资格。"
					value={chat.admins_only}
					onChange={(admins_only) =>
						amend<Settings>(path, (current) => ({ ...current, chat: { ...current.chat, admins_only } }), { cacheResponse: true })
					}
				/>
			) : (
				<fieldset disabled={saving} className="flex min-w-0 flex-wrap items-center gap-x-5 gap-y-2">
					<div className="flex items-center gap-1">
						<h3 className="font-cute text-lg">谁可以指挥机器人</h3>
						<Tip>这只控制本站是否接受对方群里的指挥。对方网站仍会核对资格、审批和授权；放开不会赋予任何群管理权限。</Tip>
					</div>
					<div className="ml-auto w-full min-w-0 max-w-md flex-1 basis-72">
						<Choice
							tall
							label="此站指挥策略"
							value={value}
							options={[
								{ value: "inherit", label: inherited },
								{ value: "admins", label: "仅本站管理员" },
								{ value: "open", label: "不附加管理员限制" },
							]}
							onChange={(next) => void set(next as PeerPolicy)}
						/>
					</div>
				</fieldset>
			)}
		</div>
	);
}
