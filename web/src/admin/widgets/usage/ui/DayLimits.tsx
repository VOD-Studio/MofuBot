import { useState } from "react";
import { type Place, usePlaces } from "#admin/entities/place/model/usePlaces.ts";
import { PlaceIcon } from "#admin/entities/place/ui/PlaceIcon.tsx";
import { PlaceLink } from "#admin/entities/place/ui/PlaceLink.tsx";
import type { Settings } from "#admin/entities/site/model/types.ts";
import { useData } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Empty, Hint } from "#admin/shared/ui/display.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { about } from "#common/format.ts";

/** 每个地方每天的上限，点一个去那里改 */
export function DayLimits() {
	const [open, setOpen] = useState(false);
	const { places } = usePlaces();
	return (
		<>
			<Button onClick={() => setOpen(true)}>每日上限</Button>
			{open && (
				<Dialog title="每日上限" onClose={() => setOpen(false)}>
					{places.length === 0 ? (
						<Empty>还没有地方可去。</Empty>
					) : (
						<>
							<Hint>到了上限，那个地方当天就不再回答。点一个去改。</Hint>
							<ul className="flex flex-col gap-2.5">
								{places.map((p) => (
									<li key={p.id}>
										<PlaceLink
											place={p}
											className="flex items-center gap-3.5 rounded-3xl bg-off px-4 py-3 transition-colors hover:bg-sky"
										>
											<PlaceIcon place={p} />
											<span className="min-w-0 flex-1">
												<span className="block truncate font-cute text-lg/6.5">{p.name}</span>
												<span className="block text-mut text-sm">
													{p.platform ? <OfPlatform place={p} /> : <OfSite place={p} />}
												</span>
											</span>
											<Icon name="next" size={20} />
										</PlaceLink>
									</li>
								))}
							</ul>
						</>
					)}
				</Dialog>
			)}
		</>
	);
}

const limits = (list: [string, number][]) => {
	const set = list.filter(([, n]) => n > 0);
	return set.length === 0 ? "没有上限" : set.map(([name, n]) => `${name} ${about(n)}`).join("，");
};

function OfSite({ place }: { place: Place }) {
	const { limits: now } = useData<Settings>(`sites/${place.site.id}/settings`);
	return limits([
		["每人消息", now.user_messages],
		["token", now.tokens],
		["画图", now.pictures],
		["语音", now.voices],
		["唱歌", now.songs],
	]);
}

const OfPlatform = ({ place: { platform } }: { place: Place }) =>
	limits([
		["每人消息", platform?.day_messages ?? 0],
		["每人画图", platform?.day_pictures ?? 0],
	]);
