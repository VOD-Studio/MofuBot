import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuTrigger,
} from "#admin/shared/ui/base/dropdown-menu.tsx";
import { Button } from "#admin/shared/ui/button.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { report } from "#admin/shared/ui/feedback.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import type { GrantManagement } from "../api/manage.ts";
import { managesGrant } from "../model/permissions.ts";
import type { GrantAction, GrantFunction, GrantSite } from "../model/types.ts";
import type { GrantLookup } from "./Abilities.tsx";

const ACTIONS = {
	pause: { single: "暂停", all: "暂停全部" },
	resume: { single: "恢复", all: "恢复全部" },
	release: { single: "交还", all: "交还全部授权" },
} as const;
const ORDER: GrantAction[] = ["pause", "resume", "release"];

export function GrantButtons({
	label,
	site,
	management,
	now,
	fn,
	lookup,
}: {
	label: string;
	site: GrantSite;
	management: GrantManagement;
	now: number;
} & ({ fn: GrantFunction; lookup?: never } | { fn?: never; lookup: GrantLookup })) {
	const functions = fn ? [fn] : (site.functions ?? []);
	const resume = fn && managesGrant(site, fn, "resume", now);
	const actions = ORDER.filter(
		(action) => !(resume && action === "resume") && functions.some((f) => managesGrant(site, f, action, now)),
	);
	const menu = !!lookup || actions.length > 0;
	return (
		<>
			{resume && (
				<Button kind="plain" disabled={management.disabled} onClick={() => management.run("resume", functions)}>
					恢复
				</Button>
			)}
			{menu && (
				<DropdownMenu>
					<DropdownMenuTrigger
						aria-label={`${label} 的更多操作`}
						className="grid size-11 shrink-0 place-items-center rounded-2xl transition-colors hover:bg-lilac data-[state=open]:bg-lilac"
					>
						<Icon name="more" size={26} />
					</DropdownMenuTrigger>
					<DropdownMenuContent className="max-w-[min(21rem,calc(100vw-1.5rem))]">
						{lookup && (
							<>
								<div className="px-3.5 py-2">
									<Hint>{label}</Hint>
								</div>
								<DropdownMenuItem disabled={lookup.isFetching} onSelect={() => void lookup.refetch()}>
									<Icon name="refresh" size={22} />
									重新查询
								</DropdownMenuItem>
							</>
						)}
						{actions.map((action) => (
							<DropdownMenuItem
								key={action}
								className={action === "release" ? "text-bad data-highlighted:bg-pink" : undefined}
								disabled={management.disabled}
								onSelect={() => {
									const items = functions.filter((f) => managesGrant(site, f, action, now));
									void management.run(action, items).catch(report);
								}}
							>
								{fn ? ACTIONS[action].single : ACTIONS[action].all}
							</DropdownMenuItem>
						))}
						{lookup && !!functions.length && (
							<div className="flex flex-col gap-1.5 px-3.5 py-2">
								<Hint>
									{site.can_pause
										? "暂停不收回授权，但会停止调用和自动申请。恢复后仍要遵守对方的授权和发起人规则。"
										: "当前连接未提供暂停或恢复操作。"}
								</Hint>
								{!site.can_release && <Hint>对方未提供在线交还操作，不能在这里交还已有授权。</Hint>}
								{site.room_id !== undefined && (
									<Hint>本群只能交还直接授权；继承来的全站权限须切换到全站管理。全站暂停不能在群里解除。</Hint>
								)}
							</div>
						)}
					</DropdownMenuContent>
				</DropdownMenu>
			)}
		</>
	);
}
