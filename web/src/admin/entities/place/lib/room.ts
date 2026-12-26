/** 聊天室在哪里：平台账号的编号，或者网站自己 */
export const placeOf = (site: string, room: string) => /^platform:([^:]+):/.exec(room)?.[1] ?? site;

/** 只留下在这些地方的，base 是 sites/编号 */
export const within =
	(base: string, places: string[]) =>
	({ room_id }: { room_id: string }) =>
		places.includes(placeOf(base.replace("sites/", ""), room_id));
