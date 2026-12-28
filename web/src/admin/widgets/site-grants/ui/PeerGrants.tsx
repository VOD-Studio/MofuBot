import { useQueries } from "@tanstack/react-query";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { read, refresh } from "#admin/shared/api/query.ts";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Hint, Skeleton, Tag } from "#admin/shared/ui/display.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Column } from "#admin/shared/ui/scroll.tsx";
import { useGrantManagement } from "../api/manage.ts";
import { useGrants } from "../api/query.ts";
import { countGrants, matchesRoom, roomPending, sortRooms, ticketStatus } from "../model/permissions.ts";
import type { GrantRoom, GrantSite } from "../model/types.ts";
import { Abilities, type GrantLookup, Refresh, Stale, Unknown } from "./Abilities.tsx";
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
	const room = rooms.find(({ id }) => id === selected?.id);
	const choices = selected && !room ? [...rooms, selected] : rooms;
	// 只标出查过的群有几项权限，不为了列表逐群查询。
	const looked = useQueries({ queries: choices.map((r) => ({ ...read<GrantSite>(roomPath(r)), enabled: false })) });
	const mark = (r: GrantRoom, i: number) => {
		const read = looked[i];
		const data = read?.isSuccess ? read.data : undefined;
		const seen = data && !data.problem && matchesRoom(data, peer.id, r.id) ? data : undefined;
		if (seen ? ticketStatus(seen.request, now) === "pending" : roomPending(r, now)) return <Tag tone="lemon">等授权</Tag>;
		return seen && <Granted count={countGrants(seen, now)} />;
	};
	const options = [
		...choices.map((r, i) => ({ value: r.id, label: r.name, note: mark(r, i) })),
		{ value: ALL, label: "全站", note: !problem && <Granted count={countGrants(peer, now)} /> },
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
	const place = room?.name ?? peer.name;
	const management = useGrantManagement({
		listPath: path,
		path: scopePath,
		site: visible,
		place,
		disabled:
			!policy.sourceOnline || !!issue || lastKnown !== undefined || activeLookup.isFetching || visible?.functions === null,
	});
	const functions = visible?.functions ?? null;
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
			tools={
				visible &&
				lastKnown === undefined && (
					<div className="flex min-w-0 flex-wrap items-start gap-2">
						{functions && (
							<GrantButtons key={scopePath} site={visible} functions={functions} management={management} now={now} bulk />
						)}
						<Refresh lookup={activeLookup} />
					</div>
				)
			}
		>
			{visible ? (
				<>
					{lastKnown !== undefined && <Stale at={lastKnown} problem={issue} lookup={activeLookup} />}
					{!policy.sourceOnline && <Hint>本站未连接，权限管理暂不可用。</Hint>}
					{visible.request ? (
						<Request site={visible} place={place} robot={robot} withdrawPath={scopePath} disabled={management.disabled} />
					) : room && functions?.length ? (
						<Card tone="sky" tape title="不用提前申请">
							<p>{`有资格的人在跨站群里 @${robot}，说出要做的事。缺权限时，机器人可在群里申请本群权限。`}</p>
						</Card>
					) : null}
					{functions?.length && !issue ? <ManagementHint site={visible} /> : null}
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
			<div className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,18.75rem),1fr))] items-start gap-3">
				{policy.node}
				{visible && !selected && !issue && lastKnown === undefined && (
					<AdvanceRequest path={path} site={visible} robot={robot} disabled={management.disabled} />
				)}
			</div>
			{visible && <Abilities functions={functions} site={visible} adminsOnly={policy.adminsOnly} management={management} />}
		</Column>
	);
}

const Granted = ({ count }: { count: number }) =>
	count > 0 ? <Tag tone="mint">{`已授权 ${count} 项`}</Tag> : <Tag tone="paper">未授权</Tag>;

function ManagementHint({ site }: { site: GrantSite }) {
	return (
		<div className="flex flex-col gap-1 px-1">
			{site.can_pause ? (
				<Hint>暂停不收回授权，但会停止调用和自动申请。恢复后仍要遵守对方的授权和发起人规则。</Hint>
			) : (
				<Hint>当前连接未提供暂停或恢复操作。</Hint>
			)}
			{!site.can_release && <Hint>对方未提供在线交还操作，不能在这里交还已有授权。</Hint>}
			{site.room_id !== undefined && (
				<Hint>本群只能交还直接授权；继承来的全站权限须切换到全站管理。全站暂停不能在群里解除。</Hint>
			)}
		</div>
	);
}
