export type Doc = { group: string; file: string; slug: string; title: string; icon: string; description: string };

const doc = (group: string, file: string, slug: string, title: string, icon: string, description: string): Doc => ({
	group,
	file,
	slug,
	title,
	icon,
	description,
});

/** 出现在文档站里的文件，顺序就是目录的顺序。路径从仓库根目录算起。 */
export const DOCS = [
	doc("开始", "docs/operations.md", "operations", "部署与维护", "server", "用容器运行、配置、备份和排查"),
	doc("开始", "docs/integration.md", "integration", "接入网站", "plug", "用 SDK 连接网站，放上聊天窗口"),
	doc("使用", "docs/models.md", "models", "模型", "ask", "选模型、控制费用、看图画图和语音"),
	doc("使用", "docs/personas.md", "personas", "人设、记忆与表情包", "heart", "性格、心情、声线和长期记忆"),
	doc("使用", "docs/rooms.md", "rooms", "聊天室、日记与提醒", "group", "在群里聊天、写日记、按时提醒"),
	doc("使用", "docs/platforms.md", "platforms", "其他聊天平台", "chat", "接入 Telegram、QQ 和微信"),
	doc("使用", "docs/extensions.md", "extensions", "联网、文件与 MCP", "search", "联网检索、MCP 服务和外部智能体"),
	doc("开发", "protocol/README.md", "protocol", "接入协议", "lock", "用任何语言直接发 HTTP 请求"),
	doc("开发", "sdk/plugin/README.md", "plugins", "编写插件", "puzzle", "增加工具、命令和模型来源"),
];

export const GROUPS = [...new Set(DOCS.map((d) => d.group))].map((name) => ({
	name,
	docs: DOCS.filter((d) => d.group === name),
}));
