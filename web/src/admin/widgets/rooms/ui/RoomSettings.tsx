import type { Place } from "#admin/entities/place/model/usePlaces.ts";
import { PlaceLink } from "#admin/entities/place/ui/PlaceLink.tsx";
import type { ChatRoom, ChatSettings, Settings } from "#admin/entities/site/model/types.ts";
import { amend } from "#admin/shared/api/query.ts";
import { useSettled } from "#admin/shared/ui/action.ts";
import { Button, ButtonLink } from "#admin/shared/ui/button.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { report } from "#admin/shared/ui/feedback.tsx";
import { Check } from "#admin/shared/ui/field.tsx";
import { Picks } from "#admin/shared/ui/picks.tsx";
import { Hours } from "./Hours.tsx";

const VOLUMES = [
	{ label: "只答话", value: 0 },
	{ label: "偶尔", value: 0.1 },
	{ label: "适中", value: 0.3 },
	{ label: "话多", value: 0.7 },
] as const;
const nearest = (frequency: number) =>
	VOLUMES.reduce(
		(best, v, i) => (Math.abs(v.value - frequency) < Math.abs((VOLUMES[best]?.value ?? 0) - frequency) ? i : best),
		0,
	);

/** 改一个聊天室的设置，其余的保持服务端现在的样子 */
const saveRoom = (base: string, room: ChatRoom, patch: Partial<ChatRoom>) =>
	amend<{ rooms: ChatRoom[] }>(`${base}/rooms`, ({ rooms }) => ({ ...(rooms.find((r) => r.id === room.id) ?? room), ...patch }));

export function RoomSettings({
	base,
	room,
	rooms,
	settings,
	saveChat,
	place,
}: {
	base: string;
	room: ChatRoom;
	rooms: ChatRoom[];
	settings: Settings;
	saveChat: (patch: Partial<ChatSettings>) => Promise<unknown>;
	place?: Place;
}) {
	const save = (patch: Partial<ChatRoom>) => saveRoom(base, room, patch);
	const [frequency, setFrequency] = useSettled((value: number) => save({ frequency: value }));
	const paused = Date.parse(room.paused_until) > Date.now();
	const volume = nearest(frequency ?? room.frequency ?? settings.chat.frequency);
	const followsDefault = frequency === null && room.frequency === null;
	return (
		<section aria-label="这个群的设置" className="flex flex-col">
			<h2 className="wrap-anywhere font-cute text-2xl/8.5 max-lg:hidden">{room.name || room.id}</h2>
			<p className="mb-3.5 text-mut text-sm">
				{place && (
					<>
						<PlaceLink place={place} className="rounded-md underline underline-offset-4">
							{place.name}
						</PlaceLink>
						{`，${place.robot.name}接待。`}
					</>
				)}
				{room.direct ? "私聊，总会回复" : paused ? "正在安静" : "群聊"}
			</p>
			{!room.direct && (
				<>
					<label className="relative flex h-13 items-center justify-between overflow-hidden rounded-[20px] bg-pink px-4.5 has-focus-visible:outline-2 has-focus-visible:outline-accent has-focus-visible:outline-offset-2">
						<span
							aria-hidden="true"
							className="striped absolute inset-y-0 left-0 rounded-[20px] [--stripe-a:var(--pink-deep)] [--stripe-b:light-dark(#ffd7e3,#6b3650)] transition-[width] duration-450 ease-out-soft"
							style={{ width: `${25 + volume * 25}%` }}
						/>
						<span className="relative">说多少</span>
						<span className="relative font-cute text-lg">{VOLUMES[volume]?.label}</span>
						<input
							type="range"
							min={0}
							max={VOLUMES.length - 1}
							value={volume}
							aria-valuetext={VOLUMES[volume]?.label}
							onChange={(e) => setFrequency(VOLUMES[e.currentTarget.valueAsNumber]?.value ?? 0)}
							className="absolute inset-0 m-0 size-full cursor-ew-resize opacity-0"
						/>
					</label>
					<div className="mt-1.5 flex h-7 items-center text-mut text-sm">
						{followsDefault ? (
							"跟随说话的习惯"
						) : (
							<button
								type="button"
								onClick={() => save({ frequency: null }).catch(report)}
								className="rounded-lg underline underline-offset-4"
							>
								改回跟随说话的习惯
							</button>
						)}
					</div>
					<Hours periods={settings.chat.periods} onSave={(periods) => saveChat({ periods })} />
				</>
			)}
			<div className="mt-3">
				{!room.direct && (
					<>
						<Check label="没叫它也看着群里" value={room.listen} onChange={(listen) => save({ listen })} />
						<Check label="学大家的说法" value={room.learn} onChange={(learn) => save({ learn })} />
						<Check label="更新后告诉大家" value={room.announce} onChange={(announce) => save({ announce })} />
					</>
				)}
				<Check label="记住聊过的事" value={room.remember} onChange={(remember) => save({ remember })} />
				{/* 其他平台的开关在平台账号上 */}
				{!room.platform && (
					<Check label="在网站的聊天室里发言" value={settings.chat.enabled} onChange={(enabled) => saveChat({ enabled })} />
				)}
			</div>
			{!room.direct && <Circle base={base} room={room} rooms={rooms} />}
			<Button
				className="mt-3"
				onClick={() => save({ paused_until: new Date(paused ? 0 : Date.now() + 24 * 3600_000).toISOString() })}
			>
				{paused ? "恢复说话" : "安静一天"}
			</Button>
			{place && (
				<ButtonLink
					to="/robots/{-$tab}/{-$robot}"
					params={{ tab: "memory", robot: place.robot.id }}
					search={{ site: place.site.id }}
					className="mt-3"
				>
					记住的事和说法
				</ButtonLink>
			)}
		</section>
	);
}

/** 选择与这个群互通的群，互通的群共用同一个 circle */
function Circle({ base, room, rooms }: { base: string; room: ChatRoom; rooms: ChatRoom[] }) {
	const others = rooms.filter((r) => !r.direct && r.id !== room.id);
	if (others.length === 0) return null;
	const linked = others.filter((r) => room.circle && r.circle === room.circle);
	const pick = async (ids: string[]) => {
		const circle = room.circle || others.find((r) => ids.includes(r.id) && r.circle)?.circle || room.id;
		const join = others.filter((r) => ids.includes(r.id) && r.circle !== circle);
		const leave = linked.filter((r) => !ids.includes(r.id));
		if (room.circle !== circle) await saveRoom(base, room, { circle });
		for (const r of join) await saveRoom(base, r, { circle });
		for (const r of leave) await saveRoom(base, r, { circle: "" });
	};
	return (
		<div className="mt-3 flex flex-col gap-1.5">
			<h3 className="font-cute text-[19px]/6.5">和哪些群互通</h3>
			<Hint>它会在这些群里提起彼此聊过的事，选中的群之间也互通。</Hint>
			<Picks
				label="和哪些群互通"
				options={others.map((r) => [r.id, r.name || r.id])}
				value={linked.map((r) => r.id)}
				onChange={pick}
			/>
		</div>
	);
}
