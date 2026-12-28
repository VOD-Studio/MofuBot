import { Button } from "#admin/shared/ui/button.tsx";
import { report } from "#admin/shared/ui/feedback.tsx";
import type { GrantManagement } from "../api/manage.ts";
import { managesGrant } from "../model/permissions.ts";
import type { GrantAction, GrantFunction, GrantSite } from "../model/types.ts";

const ACTIONS = {
	pause: { single: "暂停", short: "暂停全部", all: "暂停当前范围全部" },
	resume: { single: "恢复", short: "恢复全部", all: "恢复当前范围全部" },
	release: { single: "交还", short: "交还全部", all: "交还当前范围全部授权" },
} as const;
const ORDER: GrantAction[] = ["pause", "resume", "release"];

export function GrantButtons({
	site,
	functions,
	management,
	now,
	bulk = false,
}: {
	site: GrantSite;
	functions: readonly GrantFunction[];
	management: GrantManagement;
	now: number;
	bulk?: boolean;
}) {
	const buttons = ORDER.flatMap((action) => {
		const items = functions.filter((f) => managesGrant(site, f, action, now));
		if (!items.length) return [];
		const { all, short, single } = ACTIONS[action];
		const title = items[0]?.title || items[0]?.name;
		return [
			<Button
				key={action}
				kind={action === "release" && bulk ? "danger" : bulk ? "" : "plain"}
				label={bulk ? all : `${single}：${title}`}
				disabled={management.disabled}
				onClick={() => {
					if (action === "release") {
						void management.run(action, items).catch(report);
						return;
					}
					return management.run(action, items);
				}}
			>
				{bulk ? (
					<>
						<span className="sm:hidden">{short}</span>
						<span className="max-sm:hidden">{all}</span>
					</>
				) : (
					single
				)}
			</Button>,
		];
	});
	if (!buttons.length) return null;
	return bulk ? buttons : <div className="mt-auto flex flex-wrap gap-1">{buttons}</div>;
}
