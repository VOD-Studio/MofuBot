/** 网站可以授权给 MofuBot 的一项功能 */
export interface Grantable {
	name: string;
	title: string;
	description: string;
	group?: string;
	risk: "read" | "write" | "confirm";
}

/** 网站返回的授权情况，字段见接入协议的“授权页面” */
export interface Granted {
	all?: boolean;
	functions: string[];
	request?: { id: string; all?: boolean; functions?: string[]; reason?: string; requested_at: string } | null;
	available: Grantable[];
}

export interface Answer {
	all: boolean;
	functions: string[];
	/** 这次答复的申请 */
	answered?: string;
}

/** 直接请求网站自己的接口，带着网站的登录状态。MofuBot 不参与，因此不能替站长同意 */
export async function call(src: string, answer?: Answer): Promise<Granted> {
	const response = await fetch(src, {
		method: answer ? "PUT" : "GET",
		credentials: "same-origin",
		headers: answer ? { "content-type": "application/json" } : {},
		body: answer && JSON.stringify(answer),
	});
	const data = await response.json().catch(() => null);
	if (!response.ok || !Array.isArray(data?.available)) throw new Error(data?.error?.message || "没有连上网站，过一会儿再试");
	return data;
}
