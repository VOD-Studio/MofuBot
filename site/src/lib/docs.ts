import { REPO } from "./project.ts";

export type Doc = { part: string; group: string; file: string; slug: string; title: string; description: string };

const doc = (file: string, slug: string, title: string, description: string) => ({ file, slug, title, description });

/** 文档站的目录，顺序就是上一篇、下一篇的顺序。路径从仓库根目录算起。 */
export const PARTS = [
	{
		name: "手册",
		description: "部署、配置和日常使用",
		groups: [
			{
				name: "开始",
				docs: [
					doc("docs/operations.md", "operations", "部署", "一条命令运行，配置项都在这里"),
					doc("docs/admin/getting-started.md", "getting-started", "第一次打开后台", "接上模型、选机器人、选去哪里"),
					doc("docs/admin/maintenance.md", "maintenance", "备份、升级与搬家", "数据在哪里，怎么换服务器"),
				],
			},
			{
				name: "渠道",
				docs: [
					doc("docs/channels/platforms.md", "platforms", "接入聊天平台", "账号设置、绑定和断线重连"),
					doc("docs/channels/qq.md", "qq", "QQ", "创建官方机器人，填两个编号"),
					doc("docs/channels/telegram.md", "telegram", "Telegram", "加机器人、资料和命令菜单"),
					doc("docs/channels/wechat.md", "wechat", "微信", "扫一次码，只支持私聊"),
				],
			},
			{
				name: "机器人",
				docs: [
					doc("docs/bot/personas.md", "personas", "性格与心情", "资料、换人和情绪起伏"),
					doc("docs/bot/voice.md", "voice", "声音", "选音色，或者自己做一个"),
					doc("docs/bot/songs.md", "songs", "唱歌与翻唱", "歌单、点歌和现编的歌"),
					doc("docs/bot/stickers.md", "stickers", "表情包", "分组、在线套组和自己上传"),
					doc("docs/bot/memory.md", "memory", "记忆、日记与提醒", "它记得什么，怎么让它忘掉"),
				],
			},
			{
				name: "对话",
				docs: [doc("docs/bot/rooms.md", "rooms", "聊天室", "什么时候开口，说多少，记住什么")],
			},
			{
				name: "能力",
				docs: [
					doc("docs/capabilities/models.md", "models", "选模型", "分配用途、备用模型和多个密钥"),
					doc("docs/capabilities/costs.md", "costs", "价格与余额", "钱花在哪里，还剩多少"),
					doc("docs/capabilities/images.md", "images", "看图与画图", "发图提问，让它画一张"),
					doc("docs/capabilities/extensions.md", "extensions", "联网、文件与智能体", "检索、MCP 服务和外部智能体"),
					doc("docs/plugins.md", "plugins", "插件", "从市场安装，自带的怎么用"),
				],
			},
			{
				name: "出问题时",
				docs: [doc("docs/admin/troubleshooting.md", "troubleshooting", "常见问题", "不回话、连不上、花费突然变多")],
			},
		],
	},
	{
		name: "开发",
		description: "把网站接进来，或者扩展它",
		groups: [
			{
				name: "接入网站",
				docs: [
					doc("docs/development/integration.md", "integration", "接入网站", "用 Go 或 TypeScript SDK 推送内容、登记功能"),
					doc("docs/widget.md", "widget", "放上聊天窗口", "HTML、React、Vue、Svelte 与 Angular"),
					doc("protocol/README.md", "protocol", "接入协议", "用任何语言直接发 HTTP 请求"),
				],
			},
			{
				name: "扩展",
				docs: [
					doc("sdk/plugin/README.md", "plugin-sdk", "写插件", "工具、命令、钩子和模型来源"),
					doc("docs/development/platform-api.md", "platform-api", "对外接口", "接自己的程序或其他平台"),
				],
			},
		],
	},
];

/** 只在 GitHub 上看的 */
export const CONTRIBUTING = {
	href: `${REPO}/blob/main/CONTRIBUTING.md`,
	title: "参与开发",
	description: "准备环境、运行测试、提交改动",
};

export const DOCS: Doc[] = PARTS.flatMap((part) =>
	part.groups.flatMap((group) => group.docs.map((d) => ({ ...d, part: part.name, group: group.name }))),
);
