/** 对方网站开放的一项功能 */
export interface GrantFunction {
	name: string;
	title: string;
	description?: string;
	/** 每次都要请人确认 */
	confirm?: boolean;
	granted?: boolean;
}
export interface GrantTicket {
	status: "pending" | "approved" | "rejected" | "withdrawn" | "expired";
	functions: string[];
	reason?: string;
	created_at: string;
	expires_at: string;
}
/** 一个互通的网站，以及机器人在那里的权限 */
export interface GrantSite {
	id: string;
	name: string;
	functions: GrantFunction[] | null;
	request?: GrantTicket;
	/** 为什么查不到 */
	problem?: string;
}

/** 还在等对方站长答复 */
export const waiting = ({ request }: GrantSite) => request?.status === "pending" && Date.parse(request.expires_at) > Date.now();

/** 直接接入的网站登记的功能，只取这里要用的 */
export interface SiteFunction {
	name: string;
	title: string;
	description: string;
	risk: string;
}
