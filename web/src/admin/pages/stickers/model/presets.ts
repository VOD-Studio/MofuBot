interface KitPreset {
	label: string;
	note: string;
	url: string;
}

/** 社区常见套组，均为非商业二创，不默认启用 */
export const PRESET_GROUPS: { title: string; items: KitPreset[] }[] = [
	{
		title: "大肥鱼（DeepSeek）",
		items: [
			{
				label: "大肥鱼原版",
				note: "动态表情 · 含 GPT 娘",
				url: "https://kiriyuki.com/meme/kit/nekowhale.json",
			},
			{
				label: "蓝色大肥鱼档案馆",
				note: "395 张 · 含多模型角色",
				url: "https://fisharchive.cc/stickers/index.json",
			},
			{
				label: "DeepSeek 酱语录",
				note: "128 张 · 带台词梗图",
				url: "https://raw.githubusercontent.com/yyh-001/dsh-meme-packs/main/manifests/deepseek-chan.json",
			},
			{
				label: "蓝色大肥鱼动图",
				note: "157 张 · 动态 GIF",
				url: "https://github.com/anka-afk/blue-fat-fish-meme-pack",
			},
		],
	},
	{
		title: "克劳德（Claude）",
		items: [
			{
				label: "克劳德大小姐 Q 版",
				note: "115 张 · 透明底 PNG",
				url: "https://github.com/opsCar/claude-daxiaojie-assets/tree/main/chibi-reply-480",
			},
			{
				label: "Claude 像素风",
				note: "18 张 · Q 版像素",
				url: "https://github.com/xeabie/claude-pixel-fanart",
			},
			{
				label: "Clawd 小螃蟹",
				note: "像素动态 GIF",
				url: "https://github.com/afspies/ClawdMoji/tree/main/emoji",
			},
		],
	},
	{
		title: "其他模型",
		items: [
			{
				label: "Gemini 猫猫娘",
				note: "166 张 · 动态 GIF",
				url: "https://github.com/YuAiXi0914/gemini-catgirl-stickers",
			},
			{
				label: "小 Gemini",
				note: "100 张 · 透明底 PNG",
				url: "https://github.com/2112323w/little-gemini-stickers/tree/main/stickers",
			},
			{
				label: "双子星娘 Q 版",
				note: "25 张 · 压缩包",
				url: "https://github.com/yyh-001/dsh-meme-packs/releases/download/gemini-chibi-v1.0.0/gemini-chibi-v1.0.0.zip",
			},
			{
				label: "AI 娘化合集",
				note: "27 张 · GPT / Claude / DeepSeek",
				url: "https://github.com/yyh-001/dsh-meme-packs/releases/download/pack-mwlrubqa-v1.0.1/pack-mwlrubqa-v1.0.1.zip",
			},
			{
				label: "四 AI 日常 · ChatGPT",
				note: "高清透明 PNG 分包",
				url: "https://github.com/aa0398627ms-boop/ai-chibi-stickers/releases/download/v1.0.0/chatgpt-01.zip",
			},
			{
				label: "四 AI 日常 · Claude",
				note: "高清透明 PNG 分包",
				url: "https://github.com/aa0398627ms-boop/ai-chibi-stickers/releases/download/v1.0.0/claude-01.zip",
			},
			{
				label: "四 AI 日常 · DeepSeek",
				note: "高清透明 PNG 分包",
				url: "https://github.com/aa0398627ms-boop/ai-chibi-stickers/releases/download/v1.0.0/deepseek-01.zip",
			},
			{
				label: "四 AI 日常 · Gemini",
				note: "高清透明 PNG 分包",
				url: "https://github.com/aa0398627ms-boop/ai-chibi-stickers/releases/download/v1.0.0/gemini-01.zip",
			},
		],
	},
];
