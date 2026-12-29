import { said } from "#admin/entities/plugin/lib/text.ts";
import type { Described, PageInfo, Permission, UIInfo } from "#admin/entities/plugin/model/types.ts";
import type { Language } from "#admin/shared/i18n/i18n.ts";
import type { Tone } from "#admin/shared/ui/tone.ts";

/** 它要做的一件事。title 由后台说明，note 多半是插件自己的理由 */
export interface Power {
	id: string;
	icon: string;
	tone: Tone;
	title: string;
	note?: string;
	optional?: boolean;
}

const KNOWN: Record<string, Pick<Power, "icon" | "tone" | "title">> = {
	storage: { icon: "database", tone: "mint", title: "保存自己的数据" },
	"users.read": { icon: "users", tone: "pink", title: "看每个人存在它那里的数据" },
	models: { icon: "sparkle", tone: "lilac", title: "用你配置的模型" },
	search: { icon: "search", tone: "sky", title: "查网站公开的内容" },
	render: { icon: "image", tone: "lemon", title: "把网页画成图片" },
	uploads: { icon: "upload", tone: "sky", title: "收下上传的文件" },
	"state.read": { icon: "info", tone: "sky", title: "查看其他插件的角色状态" },
	"mood.read": { icon: "heart", tone: "pink", title: "查看机器人的当前心情" },
	"mood.nudge": { icon: "sliders", tone: "peach", title: "温和地影响机器人的心情" },
	"voice.direct": { icon: "volume", tone: "lilac", title: "调整语音的语气与演绎细节" },
	"events.lifecycle": { icon: "bell", tone: "sky", title: "接收角色与插件的状态事件" },
	"events.chat": { icon: "mail", tone: "peach", title: "接收聊天室的消息与回复事件" },
	schedule: { icon: "clock", tone: "lemon", title: "在后台按计划定时运行任务" },
	notify: { icon: "bell", tone: "pink", title: "向已绑定或订阅的对象发主动提醒" },
	"chat.read": { icon: "mail", tone: "peach", title: "看聊天室里的每条消息、附件和谁进了群" },
	"chat.send": { icon: "forward", tone: "sky", title: "在聊天平台的群和私聊里发消息" },
	"chat.moderate": { icon: "lock", tone: "pink", title: "在群里删消息、禁言、踢人和封禁" },
	"service.call": { icon: "server", tone: "mint", title: "调用其他插件公开的服务" },
};
/** 没有写权限的插件能用的 */
const BASICS: Permission[] = [{ id: "models" }, { id: "search" }, { id: "render" }];

const allowed = (p: Permission, language: Language): Power => {
	// 后面可能还要接一句，插件写的句号去掉
	const reason = said(language, p.reason, p.locales).replace(/[。.]$/, "");
	const base =
		KNOWN[p.id] ??
		(p.id.startsWith("service.call:")
			? { icon: "server", tone: "mint" as Tone, title: `调用插件 ${p.id.slice("service.call:".length)} 的服务` }
			: { icon: "lock", tone: "off" as Tone, title: p.id });
	return {
		...base,
		id: p.id,
		note: [reason, p.optional && "可以不给"].filter(Boolean).join("，") || undefined,
		optional: p.optional,
	};
};

/** 装上以后它能做什么 */
export function powersOf({ network, permissions }: Described, language: Language): Power[] {
	const out: Power[] = [];
	if (!network) out.push({ id: "network", icon: "globe", tone: "off", title: "没有写明会连接哪些网站" });
	else if (network.length > 0)
		out.push({ id: "network", icon: "globe", tone: "sky", title: `连接 ${network.join("、")}`, note: "联网只能告知，拦不住" });
	return [...out, ...(permissions ?? BASICS).map((p) => allowed(p, language))];
}

/** 换版本以后多了什么、少了什么。granted 是已经给了的可选权限 */
export function changedPowers(old: Described, next: Described, granted: string[], language: Language) {
	const has = (list: Permission[] | undefined, id: string) => (list ?? BASICS).some((p) => p.id === id);
	const mine = (p: Permission) => !p.optional || granted.includes(p.id);
	const added = (next.permissions ?? BASICS).filter(
		(p) => !(old.permissions ?? BASICS).some((o) => o.id === p.id && (mine(o) || p.optional)),
	);
	const gone = (old.permissions ?? BASICS).filter((p) => !has(next.permissions, p.id));
	const connect = (hosts: string[], tone: Tone): Power[] =>
		hosts.length > 0 ? [{ id: "network", icon: "globe", tone, title: `连接 ${hosts.join("、")}` }] : [];
	// 原来没有说明的，不知道多了没有
	const hosts = (a?: string[], b?: string[]) => (a && b ? b.filter((h) => !a.includes(h)) : []);
	return {
		added: [
			...connect(hosts(old.network, next.network), "sky"),
			...(old.network && !next.network ? powersOf({ ...next, permissions: [] }, language) : []),
			...added.map((p) => allowed(p, language)),
		],
		gone: [...connect(hosts(next.network, old.network), "off"), ...gone.map((p) => allowed(p, language))],
	};
}

const PLACES: Record<string, { title: string; note?: string; tone: Tone }> = {
	settings: { title: "这个插件的设置里", tone: "sky" },
	"app/admin": { title: "后台的“插件应用”", tone: "mint" },
	"app/user": { title: "每个人自己的应用", note: "从聊天窗口打开，不进后台", tone: "lemon" },
	"app/site": { title: "整个网站共用的应用", note: "登录的人从聊天窗口打开", tone: "mint" },
	"app/room": { title: "每个聊天室共用的应用", note: "在聊天室里的人才能打开", tone: "sky" },
	"overview.card": { title: "概览的小组件", note: "你加上才有", tone: "lilac" },
	"robot.tab": { title: "机器人页的一栏", tone: "pink" },
	"chat.toolbar": { title: "聊天窗口的输入框旁", tone: "peach" },
	"message.menu": { title: "聊天窗口里消息的菜单", note: "本人点了才会拿到那一句", tone: "peach" },
};

/** 旧式页面只在后台打开。同名应用也可能有多个入口。 */
export function screenPlace(screen: UIInfo | PageInfo) {
	if (!("at" in screen)) return PLACES["app/admin"];
	return PLACES[screen.at === "app" ? `app/${screen.audience}` : screen.at];
}

/** 装上以后出现在哪里，同一个地方的写在一起 */
export function placesOf({ ui, pages }: Described, language: Language) {
	const groups = Map.groupBy([...(ui ?? []), ...(pages ?? [])], screenPlace);
	return [...groups].flatMap(([place, list]) => {
		const names = list.map((u) => said(language, u.title, u.locales)).join("、");
		return place ? [{ ...place, note: [names, place.note].filter(Boolean).join("，") }] : [];
	});
}
