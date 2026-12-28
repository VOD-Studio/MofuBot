import { useQueries } from "@tanstack/react-query";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { read, refresh } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Hint, Skeleton, Tag } from "#admin/shared/ui/display.tsx";
import { Column } from "#admin/shared/ui/scroll.tsx";
import { useGrantManagement } from "../api/manage.ts";
import { useGrants } from "../api/query.ts";
import {
	countGrants,
	hasGrant,
	isPaused,
	matchesRoom,
	roomPending,
	siteRequestOptions,
	sortRooms,
	ticketStatus,
} from "../model/permissions.ts";
import type { GrantRoom, GrantSite } from "../model/types.ts";
import { Abilities, type GrantLookup, Stale, Unknown } from "./Abilities.tsx";
import { GrantButtons } from "./GrantButtons.tsx";
import { AdvanceRequest, Request } from "./Request.tsx";

const ALL = "";
const one = (site: GrantSite) => [site];

export function PeerGrants({
	peer,
	path,
	robot,
	lookup,
	stale,
	problem,
	policy,
}: {
	peer: GrantSite;
	path: string;
	robot: string;
	lookup: GrantLookup;
	/** 更新失败时，上次查到的时间 */
	stale?: number;
	problem?: string;
	policy: { node: ReactNode; adminsOnly: boolean; sourceOnline: boolean };
}) {
	const now = Date.now();
	const rooms = sortRooms(peer.rooms ?? [], now);
	const peerPath = `${path}/${encodeURIComponent(peer.id)}`;
	const roomPath = ({ id }: GrantRoom) => `${peerPath}/rooms/${encodeURIComponent(id)}`;
	// 有群在等答复时先看它。之后由管理员选，刷新时不换掉正在看的。
	const [selected, setSelected] = useState(() => rooms.find((r) => roomPending(r, now)));
	const [applying, setApplying] = useState<string[]>();
	const [viewRequest, setViewRequest] = useState(false);
	const room = rooms.find(({ id }) => id === selected?.id);
	const choices = selected && !room ? [...rooms, selected] : rooms;
	// 只标出查过的群有几项权限，不为了列表逐群查询。
	const looked = useQueries({ queries: choices.map((r) => ({ ...read<GrantSite>(roomPath(r)), enabled: false })) });
	const mark = (r: GrantRoom, i: number) => {
		const read = looked[i];
		const data = read?.isSuccess ? read.data : undefined;
		const seen = data && !data.problem && matchesRoom(data, peer.id, r.id) ? data : undefined;
		if (seen ? ticketStatus(seen.request, now) === "pending" : roomPending(r, now)) return <Tag tone="lemon">等授权</Tag>;
		return seen && seen.functions !== null && <Granted count={countGrants(seen, now)} />;
	};
	const options = [
		...choices.map((r, i) => ({ value: r.id, label: r.name, note: mark(r, i) })),
		{ value: ALL, label: "全站", note: !problem && peer.functions !== null && <Granted count={countGrants(peer, now)} /> },
	];
	const scopePath = room ? roomPath(room) : peerPath;
	const { query: roomQuery, sites, stale: failed } = useGrants<GrantSite>(scopePath, one, !!room);
	const candidate = sites?.[0];
	const local = room && candidate && matchesRoom(candidate, peer.id, room.id) ? candidate : undefined;
	const waiting = local && ticketStatus(local.request, now) === "pending";
	// 群里有了结果时，列表里的标记也要跟着变。
	const before = useRef({ room: room?.id, waiting });
	useEffect(() => {
		if (
			before.current.room === room?.id &&
			before.current.waiting !== undefined &&
			waiting !== undefined &&
			before.current.waiting !== waiting
		)
			void refresh(path);
		before.current = { room: room?.id, waiting };
	}, [waiting, path, room?.id]);

	const scope = selected ? local : peer.room_id === undefined ? peer : undefined;
	const activeLookup = room ? roomQuery : lookup;
	const lastKnown = room ? (local?.stale ?? failed) : stale;
	const issue = room ? local?.problem || roomQuery.error?.message : problem;
	const visible = scope && (!issue || lastKnown !== undefined) ? scope : undefined;
	const place = `${peer.name} · ${room?.name ?? "全站"}`;
	const management = useGrantManagement({
		listPath: path,
		path: scopePath,
		site: visible,
		place,
		disabled:
			!policy.sourceOnline || !!issue || lastKnown !== undefined || activeLookup.isFetching || visible?.functions === null,
	});
	const functions = visible?.functions ?? null;
	const requestable = visible && !selected && !issue && lastKnown === undefined ? siteRequestOptions(visible, now) : [];
	const pending = ticketStatus(visible?.request, now) === "pending";
	return (
		<Column
			label="能做的事"
			view={JSON.stringify([peer.id, selected?.id])}
			className="gap-5"
			pin={
				<div className="flex flex-wrap items-center gap-x-4 gap-y-2">
					<h2 className="min-w-0 max-w-[40%] truncate font-cute text-2xl max-lg:hidden" title={peer.name}>
						{peer.name}
					</h2>
					<div className="min-w-0 max-w-xs flex-1 basis-32 lg:max-w-56">
						<Choice
							label="查看范围"
							value={selected?.id ?? ALL}
							onChange={(value) => {
								setSelected(choices.find(({ id }) => id === value));
								setApplying(undefined);
								setViewRequest(false);
							}}
							options={options}
						/>
					</div>
					{visible && lastKnown === undefined && !issue && (
						<div className="ml-auto flex items-center gap-2">
							{pending ? (
								<Button onClick={() => setViewRequest(true)}>查看申请</Button>
							) : requestable.length > 0 ? (
								<Button kind="primary" disabled={management.disabled} onClick={() => setApplying([])}>
									申请权限
								</Button>
							) : null}
							<GrantButtons
								key={scopePath}
								site={visible}
								management={management}
								now={now}
								lookup={activeLookup}
								label={place}
							/>
						</div>
					)}
				</div>
			}
		>
			{visible ? (
				<>
					{lastKnown !== undefined && <Stale at={lastKnown} problem={issue} lookup={activeLookup} />}
					{!policy.sourceOnline && <Hint>本站未连接，权限管理暂不可用。</Hint>}
					{!!functions?.length && (
						<Hint>{`对方开放了 ${functions.length} 项功能，机器人已获得其中 ${countGrants(visible, now)} 项授权`}</Hint>
					)}
					{visible.request && (
						<Request
							site={visible}
							place={place}
							robot={robot}
							withdrawPath={scopePath}
							disabled={management.disabled}
							open={viewRequest}
							onOpenChange={setViewRequest}
						/>
					)}
					{room && !pending && functions?.some((f) => !f.site_only && !hasGrant(f, now) && !isPaused(f)) && (
						<Hint>{`有资格的人在跨站群里 @${robot}，说出要做的事。缺权限时，机器人可在群里申请本群权限。`}</Hint>
					)}
					{applying && !selected && (
						<AdvanceRequest
							path={path}
							site={visible}
							initial={applying}
							disabled={management.disabled}
							onClose={() => setApplying(undefined)}
						/>
					)}
				</>
			) : room && roomQuery.isPending ? (
				<div role="status" aria-label="正在读取">
					<Skeleton className="h-32 rounded-[28px]" />
				</div>
			) : (
				<Unknown
					title={room ? "暂时查不到这个群" : selected ? "此群已不在可查列表里" : `暂时查不到${peer.name}`}
					problem={issue}
					lookup={activeLookup}
				/>
			)}
			<fieldset disabled={!!issue || lastKnown !== undefined} className="min-w-0">
				{policy.node}
			</fieldset>
			{visible && (
				<Abilities
					functions={functions}
					site={visible}
					adminsOnly={policy.adminsOnly}
					management={management}
					requestable={requestable}
					onApply={(name) => setApplying([name])}
				/>
			)}
		</Column>
	);
}

const Granted = ({ count }: { count: number }) =>
	count > 0 ? <Tag tone="mint">{`已授权 ${count} 项`}</Tag> : <Tag tone="paper">未授权</Tag>;
