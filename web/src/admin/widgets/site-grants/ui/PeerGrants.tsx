import { type ReactNode, useState } from "react";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Hint, Skeleton } from "#admin/shared/ui/display.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Column } from "#admin/shared/ui/scroll.tsx";
import { useGrants } from "../api/query.ts";
import { matchesRoom } from "../model/permissions.ts";
import type { GrantRoom, GrantSite } from "../model/types.ts";
import { Abilities, type GrantLookup, QueryProblem } from "./Abilities.tsx";
import { AdvanceRequest, Request } from "./Request.tsx";

export function PeerGrants({
	peer,
	path,
	lookup,
	askers,
}: {
	peer: GrantSite;
	path: string;
	lookup: GrantLookup & { error: Error | null };
	askers: ReactNode;
}) {
	const [selected, setSelected] = useState<GrantRoom>();
	const rooms = peer.rooms ?? [];
	const room = rooms.find(({ id }) => id === selected?.id);
	const choices = selected && !room ? [...rooms, selected] : rooms;
	const peerPath = `${path}/${encodeURIComponent(peer.id)}`;
	return (
		<Column
			label="能做的事"
			view={JSON.stringify([peer.id, selected?.id])}
			className="gap-5"
			pin={
				<Card title={peer.name} hint="跨站权限">
					{choices.length > 0 && (
						<div className="max-w-sm">
							<Choice
								label="查看权限范围"
								value={selected ? `room:${selected.id}` : ""}
								onChange={(value) => setSelected(value ? choices.find(({ id }) => `room:${id}` === value) : undefined)}
								options={[
									{ value: "", label: "全站授权" },
									...choices.map(({ id, name }) => ({ value: `room:${id}`, label: name })),
								]}
							/>
						</div>
					)}
				</Card>
			}
		>
			{!selected && <OnDemand />}
			{lookup.error ? (
				<QueryProblem title="查不到跨站的网站" problem={lookup.error.message} lookup={lookup} />
			) : room ? (
				<RoomGrants key={room.id} peerId={peer.id} peerPath={peerPath} room={room} />
			) : selected ? (
				<QueryProblem title="此群已不在可查列表里" lookup={lookup} />
			) : peer.problem || peer.room_id !== undefined ? (
				<QueryProblem title="查不到全站权限" problem={peer.problem} lookup={lookup} />
			) : (
				<>
					<Card title="全站授权">
						<Hint>这里只显示对方授予所有群的权限。没有全站授权，不代表在具体群里也没有权限。</Hint>
						{rooms.length === 0 && <Hint>对方没有列出可以查询的群。</Hint>}
						{!peer.request && <Hint>这个范围还没有权限申请。</Hint>}
					</Card>
					<Request site={peer} withdrawPath={peerPath} />
					<Abilities scope="site" functions={peer.functions ?? []} request={peer.request} lookup={lookup} />
					<AdvanceRequest path={path} site={peer} />
				</>
			)}
			{askers}
		</Column>
	);
}

function OnDemand() {
	return (
		<Card tone="sky" tape title="不用提前申请">
			<p>
				在跨站群里 @
				机器人，说出要做的事。缺少群权限时，它会发卡，只申请本群这项操作需要的权限。获批后会尝试继续，需本人确认的操作会另发确认卡。
			</p>
		</Card>
	);
}

function RoomGrants({ peerId, peerPath, room }: { peerId: string; peerPath: string; room: GrantRoom }) {
	const path = `${peerPath}/rooms/${encodeURIComponent(room.id)}`;
	const query = useGrants<GrantSite>(path, (scope) => [scope]);
	const match = query.data && matchesRoom(query.data, peerId, room.id);
	return (
		<>
			<Card title={`群权限：${room.name}`}>
				<Hint>这里只显示机器人在这个群里可用的权限，包括对方授予所有群的权限。</Hint>
				{match && !query.isError && !query.data?.problem && !query.data?.request && <Hint>这个范围还没有权限申请。</Hint>}
			</Card>
			{query.isPending ? (
				<div role="status" aria-label="正在读取">
					<Skeleton className="h-32 rounded-[28px]" />
				</div>
			) : query.isError || !query.data || !match || query.data.problem ? (
				<QueryProblem
					title="查不到这个群的权限"
					problem={query.error?.message || (match ? query.data?.problem : undefined)}
					lookup={query}
				/>
			) : (
				<>
					{query.data.request ? <Request site={query.data} withdrawPath={path} /> : <OnDemand />}
					<Abilities scope="room" functions={query.data.functions ?? []} request={query.data.request} lookup={query} />
				</>
			)}
		</>
	);
}
