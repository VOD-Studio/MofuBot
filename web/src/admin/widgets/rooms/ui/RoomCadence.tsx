import { useState } from "react";
import type { ChatRoom } from "#admin/entities/site/model/types.ts";
import { useAction } from "#admin/shared/ui/action.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Advanced, Check, Field, Text } from "#admin/shared/ui/field.tsx";

type Cadence = ChatRoom["cadence"];
type Hours = NonNullable<Cadence["quiet_hours"]>;
type Draft = { minutes: string; enabled: boolean; hours: Hours };

export function RoomCadence({
	cadence,
	timezone,
	onSave,
}: {
	cadence: Cadence;
	timezone: string;
	onSave: (value: Cadence) => Promise<unknown>;
}) {
	const [draft, setDraft] = useState<Draft | null>(null);
	const [state, run] = useAction();
	const old = cadence.quiet_hours;
	const value = draft ?? {
		minutes: String(cadence.min_interval_minutes),
		enabled: old !== null,
		hours: old ?? { from: "22:00", to: "08:00", timezone: timezone.includes("/") ? timezone : "UTC" },
	};
	const patchHours = (patch: Partial<Hours>) => setDraft({ ...value, hours: { ...value.hours, ...patch } });
	const minutes = Number(value.minutes);
	const hours = value.enabled ? { ...value.hours, timezone: value.hours.timezone.trim() } : null;
	const valid =
		/^\d+$/.test(value.minutes) &&
		minutes <= 1440 &&
		(!hours || (hours.from && hours.to && hours.from !== hours.to && hours.timezone));
	const changed =
		minutes !== cadence.min_interval_minutes ||
		hours?.from !== old?.from ||
		hours?.to !== old?.to ||
		hours?.timezone !== old?.timezone;
	return (
		<div className="mt-3">
			<Advanced title="这个群的主动发言节奏">
				<form
					onSubmit={(event) => {
						event.preventDefault();
						if (valid && changed) {
							void run(async () => {
								await onSave({ min_interval_minutes: minutes, quiet_hours: hours });
								setDraft(null);
							});
						}
					}}
				>
					<fieldset disabled={state === "busy"} className="flex min-w-0 flex-col gap-3">
						<p className="text-mut text-sm">最短间隔和免打扰也适用于定时通知。点名、命令和私聊不受影响。</p>
						<Field label="最短间隔（分钟）" note="0 表示不限，最多 1440 分钟。">
							<Text inputMode="numeric" value={value.minutes} onChange={(minutes) => setDraft({ ...value, minutes })} required />
						</Field>
						<Check label="每天免打扰" value={value.enabled} onChange={(enabled) => setDraft({ ...value, enabled })} />
						{hours && (
							<>
								<div className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,7rem),1fr))] gap-2">
									<Field label="开始时间">
										<Text type="time" className="px-2" value={hours.from} onChange={(from) => patchHours({ from })} required />
									</Field>
									<Field label="结束时间">
										<Text type="time" className="px-2" value={hours.to} onChange={(to) => patchHours({ to })} required />
									</Field>
								</div>
								{hours.from !== "" && hours.from === hours.to && <p className="text-mut text-sm">开始和结束不能相同。</p>}
								<Field label="免打扰时区" note="例如 Asia/Shanghai；结束早于开始时，免打扰会持续到次日。">
									<Text value={value.hours.timezone} onChange={(timezone) => patchHours({ timezone })} required />
								</Field>
							</>
						)}
						<Button type="submit" state={state} disabled={!valid || !changed}>
							保存主动发言节奏
						</Button>
					</fieldset>
				</form>
			</Advanced>
		</div>
	);
}
