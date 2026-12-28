/**
 * 官网给已知插件补上的图标、分类、命令示例和数据来源，也决定它们的先后。
 * 目录里还没有这些内容；这里没有写到的插件照样会列出来，用通用图标，排在最后。
 */
export interface Note {
	/** 24×24 的线条图标，路径来自 Lucide（ISC） */
	icon: string;
	kind: Kind;
	commands: string[];
	/** 要不要联网，以及数据从哪里来 */
	data: [string, string];
}
export const KINDS = ["查询", "资讯", "群里玩", "工具"] as const;
export type Kind = (typeof KINDS)[number];

export const NOTES: Record<string, Note> = {
	weather: {
		icon: "M12 2v2 M4.93 4.93l1.41 1.41 M20 12h2 M19.07 4.93l-1.41 1.41 M15.947 12.65a4 4 0 0 0-5.925-4.128 M13 22H7a5 5 0 1 1 4.9-6H13a3 3 0 0 1 0 6",
		kind: "查询",
		commands: ["/weather 杭州，浙江", "/weather 北京"],
		data: ["联网", "Open-Meteo，免费接口限非商业用途"],
	},
	calendar: {
		icon: "M8 2v3 M16 2v3 M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1 -2 2h-14a2 2 0 0 1 -2 -2v-14a2 2 0 0 1 2 -2z M3 9h18 M8 13h.01 M12 13h.01 M16 13h.01 M8 17h.01 M12 17h.01 M16 17h.01",
		kind: "查询",
		commands: ["/calendar", "/calendar 2027-02-06"],
		data: ["离线", "支持 1901–2099 年"],
	},
	exchange: {
		icon: "M13.744 17.736a6 6 0 1 1-7.48-7.48 M15 6h1v4 M6.134 14.768l.866-.5 2 3.464 M10 8a6 6 0 1 0 12 0a6 6 0 1 0 -12 0",
		kind: "查询",
		commands: ["/exchange 100 USD CNY"],
		data: ["联网", "Frankfurter，参考价不含手续费"],
	},
	meme: {
		icon: "M12 5v16 M16 13h2 M16 9h2 M20.001 19A2 2 0 0 0 22 17V5a2 2 0 0 0-1.999-2L16 3.002A5 5 0 0 0 12 5a5 5 0 0 0-4-2H4a2 2 0 0 0-2 2v12a2 2 0 0 0 1.999 2H8a5 5 0 0 1 4 2 5 5 0 0 1 4-2z M6 13h2 M6 9h2",
		kind: "查询",
		commands: ["/meme 名字", "/newmemes"],
		data: ["联网", "梗 Wiki，回答附出处"],
	},
	rss: {
		icon: "M4 11a9 9 0 0 1 9 9 M4 4a16 16 0 0 1 16 16 M4 19a1 1 0 1 0 2 0a1 1 0 1 0 -2 0",
		kind: "资讯",
		commands: ["/rss", "/rss Go 博客"],
		data: ["联网", "管理员填写的公开地址，最多 12 个"],
	},
	bangumi: {
		icon: "M17 2l-5 5-5-5 M4 7h16a2 2 0 0 1 2 2v11a2 2 0 0 1 -2 2h-16a2 2 0 0 1 -2 -2v-11a2 2 0 0 1 2 -2z",
		kind: "资讯",
		commands: ["/bangumi wed", "/watchlist", "/bili 946974"],
		data: ["联网", "Bangumi 放送日历和 B 站公开动态"],
	},
	trending: {
		icon: "M12 3q1 4 4 6.5t3 5.5a1 1 0 0 1-14 0 5 5 0 0 1 1-3 1 1 0 0 0 5 0c0-2-1.5-3-1.5-5q0-2 2.5-4",
		kind: "资讯",
		commands: ["/trending", "/trending hn", "/trending wiki"],
		data: ["联网", "两个来源各取最多五条"],
	},
	discover: {
		icon: "M2 12a10 10 0 1 0 20 0a10 10 0 1 0 -20 0 M16.24 7.76l-1.804 5.411a2 2 0 0 1-1.265 1.265L7.76 16.24l1.804-5.411a2 2 0 0 1 1.265-1.265z",
		kind: "资讯",
		commands: ["/latest", "/random", "/discover 关键词"],
		data: ["本站", "只查当前网站的公开内容"],
	},
	rhythm: {
		icon: "M12 2a10 10 0 1 0 10 10A10 10 0 0 0 12 2z M12 6v6l4 2",
		kind: "群里玩",
		commands: [],
		data: ["离线", "按作息与健康联动发言频率和语音"],
	},
	checkin: {
		icon: "M8 2v3 M16 2v3 M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1 -2 2h-14a2 2 0 0 1 -2 -2v-14a2 2 0 0 1 2 -2z M3 9h18 M9 15l2 2 4-4",
		kind: "群里玩",
		commands: ["/checkin", "/rank", "/stamps"],
		data: ["本站", "积分只在插件内使用"],
	},
	poll: {
		icon: "M9 12l2 2 4-4 M5 7c0-1.1.9-2 2-2h10a2 2 0 0 1 2 2v12H5z M22 19H2",
		kind: "群里玩",
		commands: ["/poll 周末去哪 公园 海边", "/vote 2"],
		data: ["本站", "模型不能代投"],
	},
	raffle: {
		icon: "M12 7v14 M20 11v8a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2v-8 M7.5 7a1 1 0 0 1 0-5A4.8 8 0 0 1 12 7a4.8 8 0 0 1 4.5-5 1 1 0 0 1 0 5 M4 7h16a1 1 0 0 1 1 1v2a1 1 0 0 1 -1 1h-16a1 1 0 0 1 -1 -1v-2a1 1 0 0 1 1 -1z",
		kind: "群里玩",
		commands: ["/raffle 纪念卡", "/join", "/pickwinner"],
		data: ["本站", "插件不发放奖品"],
	},
	quiz: {
		icon: "M21.42 10.922a1 1 0 0 0-.019-1.838L12.83 5.18a2 2 0 0 0-1.66 0L2.6 9.08a1 1 0 0 0 0 1.832l8.57 3.908a2 2 0 0 0 1.66 0z M22 10v6 M6 12.5V16a6 3 0 0 0 12 0v-3.5",
		kind: "群里玩",
		commands: ["/quiz", "/answer 选项编号"],
		data: ["本站", "资料撤下后不计分"],
	},
	slacking: {
		icon: "M10 2v2 M14 2v2 M16 8a1 1 0 0 1 1 1v8a4 4 0 0 1-4 4H7a4 4 0 0 1-4-4V9a1 1 0 0 1 1-1h14a4 4 0 1 1 0 8h-1 M6 2v2",
		kind: "群里玩",
		commands: ["/slacking"],
		data: ["离线", "下班时间可在后台调整"],
	},
	hitokoto: {
		icon: "M16 3a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2 1 1 0 0 1 1 1v1a2 2 0 0 1-2 2 1 1 0 0 0-1 1v2a1 1 0 0 0 1 1 6 6 0 0 0 6-6V5a2 2 0 0 0-2-2z M5 3a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2 1 1 0 0 1 1 1v1a2 2 0 0 1-2 2 1 1 0 0 0-1 1v2a1 1 0 0 0 1 1 6 6 0 0 0 6-6V5a2 2 0 0 0-2-2z",
		kind: "群里玩",
		commands: ["/hitokoto"],
		data: ["离线", "本地短句"],
	},
	toolbox: {
		icon: "M4 10h8a2 2 0 0 1 2 2v8a2 2 0 0 1 -2 2h-8a2 2 0 0 1 -2 -2v-8a2 2 0 0 1 2 -2z M17.92 14l3.5-3.5a2.24 2.24 0 0 0 0-3l-5-4.92a2.24 2.24 0 0 0-3 0L10 6 M6 18h.01 M10 14h.01 M15 6h.01 M18 9h.01",
		kind: "工具",
		commands: ["/draw", "/dice 2d20+3", "/计算 (2+3)*4"],
		data: ["离线", "示例插件，可以照着写"],
	},
	cards: {
		icon: "M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1 -2 2h-14a2 2 0 0 1 -2 -2v-14a2 2 0 0 1 2 -2z M7 9a2 2 0 1 0 4 0a2 2 0 1 0 -4 0 M21 15l-3.086-3.086a2 2 0 0 0-2.828 0L6 21",
		kind: "工具",
		commands: ["/card 这周六见"],
		data: ["本站", "需要先配置浏览器"],
	},
};
