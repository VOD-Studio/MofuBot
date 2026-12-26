import { useState } from "react";
import type { ChatRoom, ChatSettings, Settings, Site } from "#admin/entities/site/model/types.ts";
import { amend, useData } from "#admin/shared/api/query.ts";
import { Empty } from "#admin/shared/ui/display.tsx";
import { Check } from "#admin/shared/ui/field.tsx";
import { Die } from "#admin/shared/ui/icon.tsx";
import { Item, List } from "#admin/shared/ui/list.tsx";
import { Detail } from "#admin/shared/ui/page.tsx";
import { Column, Columns, useWide } from "#admin/shared/ui/scroll.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { when } from "#common/format.ts";
import { MemoryView } from "./MemoryView.tsx";
import { RoomSettings } from "./RoomSettings.tsx";
import { Talk } from "./Talk.tsx";

export function ChatTab({ base, site }: { base: string; site: Site }) {
	const [view, setView] = useState<"rooms" | "memory">("rooms");
	return (
		<>
			<Seg
				label="聊天室"
				className="self-start"
				value={view}
				onChange={setView}
				items={[
					["rooms", "在哪些群里"],
					["memory", "记住的事和说法"],
				]}
			/>
			{view === "rooms" ? <Rooms base={base} site={site} /> : <MemoryView base={base} />}
		</>
	);
}

function Rooms({ base, site }: { base: string; site: Site }) {
	const { rooms } = useData<{ rooms: ChatRoom[] }>(`${base}/rooms`, () => 10_000);
	const settings = useData<Settings>(`${base}/settings`);
	const [chosen, setChosen] = useState("");
	const wide = useWide();
	const room = rooms.find((r) => r.id === chosen) ?? rooms[0];
	const saveChat = (patch: Partial<ChatSettings>) =>
		amend<Settings>(`${base}/settings`, (now) => ({ ...now, chat: { ...now.chat, ...patch } }));
	if (!room)
		return (
			<Empty title="还没有加入聊天室">
				把助手的账号加进网站的聊天室，那里有人说话之后就会出现在这里。
				<div className="mx-auto mt-4 max-w-xs text-left text-ink">
					<Check label="在群里发言" value={settings.chat.enabled} onChange={(enabled) => saveChat({ enabled })} />
				</div>
			</Empty>
		);
	const name = room.name || room.id;
	const talk = <Talk key={room.id} base={base} site={site} room={room} />;
	const controls = <RoomSettings key={room.id} base={base} room={room} rooms={rooms} settings={settings} saveChat={saveChat} />;
	return (
		<Columns at="xl" className="lg:grid-cols-[15rem_minmax(0,1fr)] xl:grid-cols-[16rem_minmax(0,1fr)_17.75rem]">
			<Column>
				<List label="聊天室">
					{rooms.map((r) => (
						<Item
							key={r.id}
							media={<Die name={r.name || r.id} size={42} />}
							title={
								<span className="flex items-baseline justify-between gap-2">
									<span className="truncate">{r.name || r.id}</span>
									<time className="shrink-0 font-normal font-sans text-[13px] text-mut">{when(r.active_at)}</time>
								</span>
							}
							hint={
								(r.platform ? `${r.platform} · ` : "") +
								(r.direct ? "私聊" : Date.parse(r.paused_until) > Date.now() ? "安静一天" : r.last || "发了图片")
							}
							selected={wide ? r === room : r.id === chosen}
							onClick={() => setChosen(r.id)}
						/>
					))}
				</List>
			</Column>
			{wide ? (
				<>
					<Column>{talk}</Column>
					<Column className="lg:max-xl:col-start-2">{controls}</Column>
				</>
			) : (
				<Detail title={name} open={room.id === chosen} onClose={() => setChosen("")}>
					<div className="flex flex-col gap-6">
						{talk}
						<div className="px-2">{controls}</div>
					</div>
				</Detail>
			)}
		</Columns>
	);
}
