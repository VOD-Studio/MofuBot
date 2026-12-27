import type { Place } from "#admin/entities/place/model/usePlaces.ts";
import { PlaceLink } from "#admin/entities/place/ui/PlaceLink.tsx";
import type { ChatRoom } from "#admin/entities/site/model/types.ts";

/** 正在看的聊天室。手机上名字已经在弹层的标题里 */
export const RoomName = ({ room, place }: { room: ChatRoom; place?: Place }) => (
	<div className="min-w-0">
		<h2 className="truncate font-cute text-2xl/8.5 max-lg:hidden">{room.name || room.id}</h2>
		<p className="text-mut text-sm">
			{place && (
				<>
					<PlaceLink place={place} className="rounded-md underline underline-offset-4">
						{place.name}
					</PlaceLink>
					{`，${place.robot.name}接待。`}
				</>
			)}
			{room.direct ? "私聊，总会回复" : Date.parse(room.paused_until) > Date.now() ? "正在安静" : "群聊"}
		</p>
	</div>
);
