/** 首页要看的事，键都是网站或平台账号的编号 */
export interface Overview {
	/** 今天在各处说了多少句 */
	said: Record<string, number>;
	/** 新学到、还没有看过的说法 */
	pending: Record<string, number>;
	recent: OverviewEvent[];
}
export interface OverviewEvent {
	kind: "said" | "called" | "diary" | "moment";
	place: string;
	/** 聊天室的名字，私聊为空 */
	room: string;
	/** 说的话、功能的名称或文章的开头，私聊为空 */
	text: string;
	at: string;
}
/** 按浏览器的时区划分今天 */
export const OVERVIEW = `overview?offset=${-new Date().getTimezoneOffset()}`;
