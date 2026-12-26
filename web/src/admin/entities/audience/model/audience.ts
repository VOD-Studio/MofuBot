import type { ROOM_HINTS } from "../ui/AudienceFields.tsx";

export interface Audience {
	access: string;
	sites: string[];
	/** 另行允许的用户 ID */
	people: string[] | null;
	/** 允许使用的聊天室，写作“网站 ID/聊天室 ID”，"*" 是全部，null 随 access 决定 */
	rooms: string[] | null;
}
type Rooms = keyof typeof ROOM_HINTS;

/** 聊天室里能不能用，没有单独设置时对所有人开放的才能用 */
export function roomsOf({ access, rooms }: Audience): Rooms {
	if (!rooms) return access === "all" ? "on" : "off";
	return rooms.includes("*") ? "on" : rooms.length > 0 ? "some" : "off";
}
