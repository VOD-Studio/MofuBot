import type { PARTS } from "#common/theme.ts";

export const EXAMPLE = `::part(bubble) {
  @apply rounded-lg shadow-md;
}
::part(bubble-user) {
  background: #dbeafe;
}`;

/** 部位的说明，显示在编辑框下面 */
export const NAMES: Record<(typeof PARTS)[number], string> = {
	launcher: "角落的按钮",
	window: "整个窗口",
	header: "标题栏",
	avatar: "头像",
	name: "名字",
	status: "名字下面的状态",
	"icon-button": "图标按钮",
	menu: "弹出的菜单",
	messages: "对话区",
	bubble: "所有气泡",
	"bubble-bot": "机器人的气泡",
	"bubble-user": "访客的气泡",
	suggestion: "开场的建议",
	process: "思考和查找的过程",
	source: "引用的内容",
	picture: "图片",
	sticker: "表情",
	file: "文件",
	composer: "底部的输入栏",
	input: "输入的文字",
	send: "发送按钮",
	notice: "提示",
	"list-item": "历史和记忆里的一行",
};
