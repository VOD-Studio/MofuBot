import { useQueries } from "@tanstack/react-query";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { read, refresh } from "#admin/shared/api/query.ts";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Skeleton, Tag } from "#admin/shared/ui/display.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Column } from "#admin/shared/ui/scroll.tsx";
import { useGrants } from "../api/query.ts";
import { countGrants, matchesRoom, roomPending, sortRooms, ticketStatus } from "../model/permissions.ts";
import type { GrantRoom, GrantSite } from "../model/types.ts";
import { Abilities, type GrantLookup, Stale, Unknown } from "./Abilities.tsx";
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
	askers,
}: {
	peer: GrantSite;
	path: string;
	robot: string;
	lookup: GrantLookup;
	/** 更新失败时，上次查到的时间 */
	stale?: number;
	problem?: string;
	askers: ReactNode;
}) {
	const now = Date.now();
	const rooms = sortRooms(peer.rooms ?? [], now);
	const peerPath = `${path}/${encodeURIComponent(peer.id)}`;
	const roomPath = ({ id }: GrantRoom) => `${peerPath}/rooms/${encodeURIComponent(id)}`;
	// 有群在等答复时先看它。之后由管理员选，刷新时不换掉正在看的
	const [selected, setSelected] = useState(() => rooms.find((r) => roomPending(r, now)));
	const room = rooms.find(({ id }) => id === selected?.id);
	const choices = selected && !room ? [...rooms, selected] : rooms;
	// 只标出查过的群有几项权限，不为了列表逐群查询
	const looked = useQueries({ queries: choices.map((r) => ({ ...read<GrantSite>(roomPath(r)), enabled: false })) });
	const mark = (r: GrantRoom, i: number) => {
		const data = looked[i]?.data;
		const seen = data && !data.problem && matchesRoom(data, peer.id, r.id) ? data : undefined;
		if (seen ? ticketStatus(seen.request, now) === "pending" : roomPending(r, now)) return <Tag tone="lemon">等授权</Tag>;
		return seen && <Granted count={countGrants(seen, now)} />;
	};
	const options = [
		...choices.map((r, i) => ({ value: r.id, label: r.name, note: mark(r, i) })),
		{ value: ALL, label: "全站", note: peer.problem === undefined && <Granted count={countGrants(peer, now)} /> },
	];
	return (
		<Column
			label="能做的事"
			view={JSON.stringify([peer.id, selected?.id])}
			className="gap-5 lg:pt-4"
			pin={
				<div className="flex flex-wrap items-center gap-x-4 gap-y-2">
					<h2 className="wrap-anywhere min-w-0 flex-1 font-cute text-2xl/8 max-lg:hidden">{peer.name}</h2>
					<span className="max-lg:hidden">查看范围</span>
					<div className="min-w-0 max-lg:w-full lg:w-100">
						<Choice
							label="查看范围"
							tall
							value={selected?.id ?? ALL}
							onChange={(value) => setSelected(choices.find(({ id }) => id === value))}
							options={options}
						/>
					</div>
				</div>
			}
		>
			{room ? (
				<RoomGrants key={room.id} peer={peer} path={roomPath(room)} listPath={path} room={room} robot={robot} />
			) : selected ? (
				<Unknown title="此群已不在可查列表里" lookup={lookup} />
			) : (
				<SiteGrants peer={peer} peerPath={peerPath} robot={robot} lookup={lookup} stale={stale} problem={problem} />
			)}
			<div className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,18.75rem),1fr))] items-start gap-3">
				{askers}
				<AdvanceRequest path={path} site={peer} robot={robot} />
			</div>
		</Column>
	);
}

const Granted = ({ count }: { count: number }) =>
	count > 0 ? <Tag tone="mint">{`能用 ${count} 项`}</Tag> : <Tag tone="paper">未授权</Tag>;

function SiteGrants({
	peer,
	peerPath,
	robot,
	lookup,
	stale,
	problem,
}: {
	peer: GrantSite;
	peerPath: string;
	robot: string;
	lookup: GrantLookup;
	stale?: number;
	problem?: string;
}) {
	if ((peer.problem !== undefined && stale === undefined) || peer.room_id !== undefined)
		return <Unknown title={`暂时查不到${peer.name}`} problem={peer.problem} lookup={lookup} />;
	const count = countGrants(peer, Date.now());
	return (
		<>
			{stale !== undefined && <Stale at={stale} problem={problem} lookup={lookup} />}
			<Request site={peer} place={peer.name} robot={robot} withdrawPath={peerPath} />
			{count === 0 && (
				<Card tone="sky" title="没有全站授权">
					<p>{`${robot}在具体的群里仍可能有权限，在上面选一个群就能看到。`}</p>
				</Card>
			)}
			<Abilities scope="site" functions={peer.functions ?? []} request={peer.request} lookup={lookup} />
		</>
	);
}

function RoomGrants({
	peer,
	path,
	listPath,
	room,
	robot,
}: {
	peer: GrantSite;
	path: string;
	listPath: string;
	room: GrantRoom;
	robot: string;
}) {
	const { query, sites, stale: failed } = useGrants<GrantSite>(path, one);
	const found = sites?.[0];
	const match = found && matchesRoom(found, peer.id, room.id) ? found : undefined;
	const waiting = match && ticketStatus(match.request, Date.now()) === "pending";
	// 群里有了结果时，列表里的标记也要跟着变
	const before = useRef(waiting);
	useEffect(() => {
		if (before.current !== undefined && waiting !== undefined && before.current !== waiting) void refresh(listPath);
		before.current = waiting;
	}, [waiting, listPath]);

	if (query.isPending)
		return (
			<div role="status" aria-label="正在读取">
				<Skeleton className="h-32 rounded-[28px]" />
			</div>
		);
	const stale = match?.stale ?? failed;
	if (!match || (match.problem !== undefined && match.stale === undefined))
		return <Unknown title="暂时查不到这个群" problem={query.error?.message || match?.problem} lookup={query} />;
	return (
		<>
			{stale !== undefined && <Stale at={stale} problem={match.problem || query.error?.message} lookup={query} />}
			{match.request ? (
				<Request site={match} place={room.name} robot={robot} withdrawPath={path} />
			) : (
				<Card tone="sky" tape title="不用提前申请">
					<p>{`在跨站群里 @${robot}，说出要做的事。缺权限时它会在群里发卡，只申请本群这一项。`}</p>
				</Card>
			)}
			<Abilities
				scope="room"
				functions={match.functions ?? []}
				request={match.request}
				everywhere={peer.functions ?? []}
				lookup={query}
			/>
		</>
	);
}
