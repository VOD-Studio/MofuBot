import { type ReactNode, Suspense, useState } from "react";
import { type ChatRoom, type Site, siteName } from "#admin/entities/site/model/types.ts";
import { useData } from "#admin/shared/api/query.ts";
import { lines } from "#admin/shared/lib/lines.ts";
import { Hint, Skeleton } from "#admin/shared/ui/display.tsx";
import { Area, Field } from "#admin/shared/ui/field.tsx";
import { Picks } from "#admin/shared/ui/picks.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { Terms, Tip } from "#admin/shared/ui/tip.tsx";
import { type Audience, roomsOf } from "../model/audience.ts";

/** 全部网站，实际保存成空的列表 */
const EVERY = "*";

/** 设置一项能力给谁用、在哪些聊天室和网站用 */
export function AudienceFields({
	value,
	sites,
	noRooms,
	onChange,
}: {
	value: Audience;
	sites: Site[];
	/** 只能在聊天窗口里用，不需要设置聊天室 */
	noRooms?: boolean;
	onChange: (change: Partial<Audience>) => void;
}) {
	// 选了“选几个”但还没有选时，与“不能用”的取值相同
	const [picking, setPicking] = useState(false);
	const rooms = picking ? "some" : roomsOf(value);
	const shown = value.sites.length > 0 ? sites.filter((s) => value.sites.includes(s.id)) : sites;
	return (
		<>
			<Group
				title="谁可以用"
				help={
					<Terms
						items={[
							["所有人", "没登录的访客也能用"],
							["登录用户", "登录之后才能用"],
							["管理员", "只有网站的管理员能用"],
						]}
					/>
				}
			>
				<Seg
					label="谁可以用"
					value={value.access}
					onChange={(access) => onChange({ access })}
					items={[
						["all", "所有人"],
						["users", "登录用户"],
						["admins", "管理员"],
					]}
				/>
			</Group>
			{value.access === "admins" && (
				<Field label="还有这些人" help="用户 ID 在“对话”的回答过程里能看到。" note="每行一个用户 ID。">
					<Area rows={1} value={lines.from(value.people ?? [])} onChange={(v) => onChange({ people: v ? v.split("\n") : [] })} />
				</Field>
			)}
			{!noRooms && (
				<Group
					title="聊天室里"
					help={
						<Terms
							items={[
								["能用", "聊天室里分不清是谁，说话的人都能用到"],
								["不能用", "只在聊天窗口里能用"],
								["选几个", "只在选中的聊天室里能用"],
							]}
						/>
					}
				>
					<Seg
						label="聊天室里"
						value={rooms}
						onChange={(v) => {
							setPicking(v === "some");
							onChange({ rooms: v === "on" ? ["*"] : v === "off" ? [] : (value.rooms ?? []).filter((id) => id !== "*") });
						}}
						items={[
							["on", "能用"],
							["off", "不能用"],
							["some", "选几个"],
						]}
					/>
					{rooms === "some" &&
						shown.map((s) => (
							<Suspense key={s.id} fallback={<Skeleton className="h-11 w-full rounded-2xl" />}>
								<RoomPicker
									site={s}
									named={shown.length > 1}
									value={value.rooms ?? []}
									onChange={(list) => {
										setPicking(true);
										onChange({ rooms: list });
									}}
								/>
							</Suspense>
						))}
				</Group>
			)}
			{sites.length > 1 && (
				<Group title="用在哪些网站">
					<Picks
						label="用在哪些网站"
						options={[[EVERY, "全部"], ...sites.map((s): [string, string] => [s.id, siteName(s)])]}
						value={value.sites.length > 0 ? value.sites : [EVERY]}
						onChange={(list) =>
							onChange({ sites: value.sites.length > 0 && list.includes(EVERY) ? [] : list.filter((id) => id !== EVERY) })
						}
					/>
				</Group>
			)}
		</>
	);
}

const Group = ({ title, help, children }: { title: string; help?: ReactNode; children: ReactNode }) => (
	<div className="flex flex-col gap-1.5">
		<div className="flex items-center gap-1">
			<h3 className="font-cute text-lg/6.5">{title}</h3>
			{help && <Tip>{help}</Tip>}
		</div>
		{children}
	</div>
);

/** 从一个网站的聊天室里选几个 */
function RoomPicker({
	site,
	named,
	value,
	onChange,
}: {
	site: Site;
	named: boolean;
	value: string[];
	onChange: (value: string[]) => void;
}) {
	const { rooms } = useData<{ rooms: ChatRoom[] }>(`sites/${site.id}/rooms`);
	return (
		<>
			{named && <h4 className="font-cute text-mut">{siteName(site)}</h4>}
			{rooms.length > 0 ? (
				<Picks
					label={`${siteName(site)}的聊天室`}
					options={rooms.map((r) => [`${site.id}/${r.id}`, r.name || r.id])}
					value={value}
					onChange={onChange}
				/>
			) : (
				<Hint>还没有聊天室，它加入之后会出现在这里。</Hint>
			)}
		</>
	);
}
