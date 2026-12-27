/** 各种框架里放上聊天窗口的写法 */
export const FRAMES = [
	{ name: "HTML", code: `<script src="https://bot.example.com/widget.js"\n  data-site="<站点 ID>" defer></script>` },
	{
		name: "React",
		lang: "tsx" as const,
		code: `<mofubot-widget site="<站点 ID>" mode="inline"\n  identity={identity} confirm={confirm} />`,
	},
	{
		name: "Vue",
		lang: "vue-html" as const,
		code: `<mofubot-widget site="<站点 ID>" mode="inline"\n  :identity.prop="identity" :confirm.prop="confirm" />`,
	},
	{
		name: "Svelte",
		lang: "svelte" as const,
		code: `<mofubot-widget site="<站点 ID>" mode="inline"\n  {identity} {confirm}></mofubot-widget>`,
	},
	{
		name: "Angular",
		lang: "angular-html" as const,
		code: `<mofubot-widget site="<站点 ID>" mode="inline"\n  [identity]="identity" [confirm]="confirm">\n</mofubot-widget>`,
	},
];
