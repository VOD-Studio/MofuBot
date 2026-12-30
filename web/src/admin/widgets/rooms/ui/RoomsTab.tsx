import { type ReactNode, useState } from "react";
import { placeOf } from "#admin/entities/place/lib/room.ts";
import type { Place } from "#admin/entities/place/model/usePlaces.ts";
import type { ChatRoom, ChatSettings, Settings, Site } from "#admin/entities/site/model/types.ts";
import { amend, useData } from "#admin/shared/api/query.ts";
import { Empty } from "#admin/shared/ui/display.tsx";
import { Check } from "#admin/shared/ui/field.tsx";
import { Die, Icon } from "#admin/shared/ui/icon.tsx";
import { Item, List } from "#admin/shared/ui/list.tsx";
import { Detail } from "#admin/shared/ui/page.tsx";
import { Column, Columns, useWide } from "#admin/shared/ui/scroll.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { when } from "#common/format.ts";
import { RoomName } from "./RoomName.tsx";
import { RoomSettings } from "./RoomSettings.tsx";
import { Talk } from "./Talk.tsx";

/** places 是这个网站和归在它下面的平台账号 */
export function RoomsTab({ site, places }: { site: Site; places: Place[] }) {
	const base = `sites/${site.id}`;
	const { rooms: all } = useData<{ rooms: ChatRoom[] }>(`${base}/rooms`, () => 10_000);
	const settings = useData<Settings>(`${base}/settings`);
	const [chosen, setChosen] = useState("");
	const wide = useWide();
	const [type, setType] = useState("");
	const at = (room: ChatRoom) => places.find((p) => p.id === placeOf(site.id, room.id));
	// 有好几种地方时才能只看一种
	const types = [...new Map(all.flatMap((r) => at(r) ?? []).map((p) => [p.type, p.icon]))];
	const rooms = all.filter((r) => !type || at(r)?.type === type);
	const room = rooms.find((r) => r.id === chosen) ?? rooms[0];
	const saveChat = (patch: Partial<ChatSettings>) =>
		amend<Settings>(`${base}/settings`, (now) => ({ ...now, chat: { ...now.chat, ...patch } }), { cacheResponse: true });
	if (!room)
		return (
			<Empty title="还没有加入聊天室">
				有人在网站的聊天室或聊天平台上说话之后，就会出现在这里。
				<div className="mx-auto mt-4 max-w-xs text-left text-ink">
					<Check label="在群里发言" value={settings.chat.enabled} onChange={(enabled) => saveChat({ enabled })} />
				</div>
			</Empty>
		);
	const name = room.name || room.id;
	const talk = <Talk key={room.id} base={base} site={site} room={room} />;
	const controls = (
		<RoomSettings key={room.id} base={base} room={room} rooms={all} settings={settings} saveChat={saveChat} place={at(room)} />
	);
	const title = <RoomName room={room} place={at(room)} />;
	return (
		<Columns at="xl" className="lg:grid-cols-[15rem_minmax(0,1fr)] xl:grid-cols-[16rem_minmax(0,1fr)_17.75rem]">
			<Column
				className="gap-3"
				view={type}
				pin={
					types.length > 1 && (
						<Seg
							label="只看"
							value={type}
							onChange={setType}
							items={[
								["", "全部"],
								...types.map(([name, icon]): [string, ReactNode] => [
									name,
									<span key={name} role="img" aria-label={name} title={name} className="grid h-11 place-items-center">
										<Icon name={icon} size={30} />
									</span>,
								]),
							]}
						/>
					)
				}
			>
				<List label="聊天室">
					{rooms.map((r) => (
						<Item
							key={r.id}
							media={
								<span className="relative shrink-0">
									<Die name={r.name || r.id} size={42} />
									{types.length > 1 && at(r) && (
										<span className="absolute -right-2 -bottom-1.5">
											<Icon name={at(r)?.icon ?? "chat"} size={24} />
										</span>
									)}
								</span>
							}
							title={
								<span className="flex items-baseline justify-between gap-2">
									<span className="truncate">{r.name || r.id}</span>
									<time className="shrink-0 font-normal font-sans text-[13px] text-mut">{when(r.active_at)}</time>
								</span>
							}
							hint={r.direct ? "私聊" : Date.parse(r.paused_until) > Date.now() ? "安静一天" : r.last || "发了图片"}
							selected={wide ? r === room : r.id === chosen}
							onClick={() => setChosen(r.id)}
						/>
					))}
				</List>
			</Column>
			{wide ? (
				<>
					<Column pin={title}>{talk}</Column>
					<Column className="lg:max-xl:col-start-2">{controls}</Column>
				</>
			) : (
				<Detail title={name} view={room.id} open={room.id === chosen} onClose={() => setChosen("")}>
					<div className="flex flex-col gap-4">
						{title}
						{talk}
						<div className="px-2">{controls}</div>
					</div>
				</Detail>
			)}
		</Columns>
	);
}
