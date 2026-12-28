/** 对方网站开放的一项功能 */
export interface GrantFunction {
	name: string;
	title: string;
	description?: string;
	category?: string;
	ask?: "room_admin" | "local_admin" | "local_user";
	revision?: string;
	approval?: boolean;
	delegation?: boolean;
	delegated?: boolean;
	grant_scope?: "room" | "site";
	/** 同时有全站权限时，也可能有本群直接授权 */
	room_granted?: boolean;
	paused?: boolean;
	site_paused?: boolean;
	/** 每次都要请人确认 */
	confirm?: boolean;
	granted?: boolean;
	expires_at?: string;
	permanent?: boolean;
	site_only?: boolean;
}
export interface GrantRoom {
	id: string;
	name: string;
	/** 本群申请的答复期限，没有待答复的申请或网站没有提供时省略 */
	pending_until?: string;
}
export interface GrantTicket {
	status: "pending" | "approved" | "rejected" | "withdrawn" | "expired";
	functions: string[];
	reason?: string;
	created_at: string;
	expires_at: string;
	/** 发起申请的人显示的名字 */
	requested_by?: string;
	/** 此前获准会接着办原来的事 */
	continue_until?: string;
	/** 被拒绝后可以再次申请的时间 */
	retry_at?: string;
}
/** 一个互通的网站，以及机器人在那里的权限 */
export interface GrantSite {
	id: string;
	name: string;
	rooms?: GrantRoom[];
	room_id?: string;
	functions: GrantFunction[] | null;
	can_release?: boolean;
	can_pause?: boolean;
	request?: GrantTicket;
	/** 为什么查不到 */
	problem?: string;
}

export type GrantAction = "release" | "pause" | "resume";

/** 直接接入的网站登记的功能，只取这里要用的 */
export interface SiteFunction {
	name: string;
	title: string;
	description: string;
	risk: string;
}
