import { render } from "preact";
import type { Showing } from "#common/theme.ts";
import type { Api, Config, TurnEvent } from "#widget/features/chat/api/client.ts";
import { Chat, type Message } from "#widget/features/chat/model/chat.ts";
import { Widget } from "#widget/features/chat/ui/Widget.tsx";
import { Look } from "./look.ts";

/**
 * 后台“外观”里的预览：和网站上同一个窗口，对话是写好的，不连服务端。
 * 单独构建成 preview.js，在后台页面的框里运行，外观由后台用 postMessage 发来。
 */

const message = (role: Message["role"], text: string, rest: Partial<Message> = {}): Message => ({
	key: text,
	role,
	text,
	steps: [],
	confirmations: [],
	extra: {},
	...rest,
});

const SAMPLE: Message[] = [
	message("user", "绿萝多久浇一次水？"),
	message("assistant", "**看土，不看日子。** 手指插进土里两厘米，干了再浇透：\n\n- 夏天大约 3 天\n- 冬天 `7–10` 天", {
		steps: [{ id: "1", kind: "tool", title: "查了养护手册", status: "ok", icon: "read" }],
		extra: { sources: [{ title: "绿萝养护手册", url: "#" }] },
	}),
	message("user", "那提醒我周五浇水"),
	message("assistant", "好，确认一下就记上。", {
		confirmations: [
			{
				id: "1",
				callId: "1",
				local: false,
				state: "waiting",
				title: "添加浇水提醒",
				details: [{ label: "时间", value: "周五 09:00" }],
				expires_at: "",
			},
		],
	}),
];

const answers: Record<string, unknown> = {
	"/conversations": { conversations: [{ id: "1", title: "绿萝多久浇一次水", updated_at: new Date().toISOString() }] },
	"/memories": {
		available: true,
		enabled: true,
		shared: false,
		rooms: false,
		profile: "",
		memories: [{ id: "1", content: "家里养了一盆绿萝", updated_at: "" }],
	},
	"/commands": { commands: [{ name: "help", description: "看看能做什么" }] },
};
const api = {
	json: async (_: string, path: string) => answers[path] ?? { messages: [], active: false },
	image: (path: string) => path,
	icon: () => "",
	signedIn: async () => false,
	stream: async (_: string, __: string, ___: unknown, ____: AbortSignal, on: (event: TurnEvent, id: number) => void) => {
		on({ type: "start", conversation_id: "" }, 0);
		on({ type: "done", text: "这里是预览，不会真的回答。" }, 1);
		return true;
	},
} as unknown as Api;

const host = document.createElement("div");
const root = host.attachShadow({ mode: "open" });
const look = new Look(root);
const mount = root.appendChild(document.createElement("div"));

let showing: Showing | undefined;
const chat = new Chat(api, { functions: new Map(), confirm: () => undefined }, "preview", () => draw());
chat.state = { ...chat.state, messages: SAMPLE };

function draw() {
	if (!showing) return;
	const { color, position, theme, open, name, avatar } = showing;
	const config: Config = {
		ready: true,
		guests_allowed: true,
		widget: { enabled: true, color, position, theme },
		persona: { name, avatar, greeting: "你好呀，想聊点什么？", suggestions: [] },
		site: "你的网站",
		max_length: 4000,
		pictures: 0,
	};
	render(
		<Widget
			config={config}
			chat={chat}
			open={open}
			inline={false}
			launcher
			setOpen={(value) => {
				if (showing) showing = { ...showing, open: value };
				draw();
			}}
		/>,
		mount,
	);
}

addEventListener("message", ({ source, data }: MessageEvent<Showing>) => {
	if (source !== parent) return;
	showing = data;
	// 这里的确认卡片是样例，点了也没有作用，所以一直带着后台里写的 CSS
	look.set(data.color, data.theme);
	host.dataset.theme = data.dark ? "dark" : "light";
	document.documentElement.dataset.dark = String(data.dark);
	draw();
});

const page = document.createElement("style");
page.textContent =
	"html{height:100%;background:#fff}html[data-dark=true]{background:#17151c}" +
	"body{margin:0;padding:28px;display:grid;gap:14px;font:15px system-ui}" +
	"i{height:14px;border-radius:7px;background:#8884}i:first-child{width:45%;height:26px}i:last-of-type{width:70%}";
document.head.append(page);
document.body.append(...Array.from({ length: 6 }, () => document.createElement("i")), host);
parent.postMessage("mofubot:preview", "*");
