/** 接入页的窗口是产品里的原件，这里只把它的请求换成写好的回答，不会发出网络请求。 */
import widgetScript from "../../../web/dist/widget.js?url";
import { $, press, url, within } from "./dom.ts";
import { onPage } from "./page.ts";

const BASE = "https://demo.invalid";
const real = window.fetch.bind(window);
const json = (value: unknown) => new Response(JSON.stringify(value), { headers: { "content-type": "application/json" } });
const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));
let decide: ((yes: boolean) => void) | undefined;
let turn = 0;

const reply = (text: string, signal?: AbortSignal | null) => {
	const encoder = new TextEncoder();
	let id = 0;
	return new Response(
		new ReadableStream({
			async start(controller) {
				const send = (event: object) => controller.enqueue(encoder.encode(`id: ${id++}\ndata: ${JSON.stringify(event)}\n\n`));
				const type = async (answer: string) => {
					for (const part of answer.match(/.{1,3}/gu) ?? []) {
						if (signal?.aborted) return;
						send({ type: "delta", text: part });
						await wait(45);
					}
				};
				try {
					send({ type: "start", conversation_id: `demo-${++turn}` });
					await wait(350);
					if (/买|下单|订/.test(text)) {
						await type("单子填好了，看一眼对不对：");
						const call = `call-${turn}`;
						send({ type: "step", step: { id: call, kind: "tool", title: "下单", status: "running" } });
						send({
							type: "confirm",
							call_id: call,
							confirmation: {
								id: call,
								title: "确认下单",
								summary: "这是演示，不会真的下单。",
								details: [
									{ label: "商品", value: "一叶兰" },
									{ label: "数量", value: "1" },
									{ label: "合计", value: "¥45" },
								],
								expires_at: new Date(Date.now() + 6e5).toISOString(),
							},
						});
						const yes = await new Promise<boolean>((resolve) => {
							decide = resolve;
							signal?.addEventListener("abort", () => resolve(false));
						});
						send({ type: "step", step: { id: call, kind: "tool", title: "下单", status: yes ? "succeeded" : "rejected" } });
						await type(yes ? "\n\n好，下单了。" : "\n\n行，那先不买。");
						send({ type: "done", data: {} });
					} else if (/猫|宠物/.test(text)) {
						await type("养**一叶兰**吧，耐阴，对猫也没有毒性。绿萝和虎尾兰要放高一点，别让猫啃。");
						send({ type: "done", data: {} });
					} else {
						await type("我在这个页面里只会答几句写好的话。可以问我“家里有猫养什么”，或者说“下单一盆”。");
						send({ type: "done", data: {} });
					}
					controller.close();
				} catch {
					// 窗口关掉或换了设置，后面的话不用再说
				}
			},
		}),
		{ headers: { "content-type": "text/event-stream" } },
	);
};

window.fetch = async (input, init) => {
	const target = new URL(input instanceof Request ? input.url : input, document.baseURI);
	if (target.origin !== BASE) return real(input, init);
	const path = target.pathname.replace(/^\/v1\/widget\/[^/]+/, "");
	if (path === "/config")
		return json({
			ready: true,
			guests_allowed: true,
			widget: { enabled: true, color: "#7cc6ff", position: "right" },
			persona: {
				name: "莫芙",
				avatar: new URL(url("img/m-smile.webp"), document.baseURI).href,
				greeting: "你好呀，我在这儿试营业。",
				suggestions: ["家里有猫，养什么好？", "下单一盆一叶兰"],
			},
			site: "演示",
			max_length: 500,
			pictures: 0,
		});
	if (path === "/messages") return reply(JSON.parse(String(init?.body)).text ?? "", init?.signal);
	if (path === "/conversations") return json({ conversations: [] });
	return json({});
};

type Widget = HTMLElement & { endpoint: string; theme: string; confirm: (id: string, approve: boolean) => void };

onPage("#play", (box) => {
	// 窗口一接进页面就会连接，所以先写好地址再放进去
	const widget = Object.assign(document.createElement("mofubot-widget") as Widget, {
		endpoint: BASE,
		confirm: (_id: string, approve: boolean) => decide?.(approve),
	});
	widget.setAttribute("site", "demo");
	widget.setAttribute("mode", "inline");
	box.append(widget);
	/** 代码按颜色拆成了许多小段，只改写着这个值的那一段，其余的颜色才不会丢。 */
	const rewrite = (pattern: RegExp, value: string) => {
		const texts = document.createTreeWalker($("play-code"), NodeFilter.SHOW_TEXT);
		while (texts.nextNode()) {
			const node = texts.currentNode as Text;
			if (pattern.test(node.data)) node.data = node.data.replace(pattern, value);
		}
	};
	const paint = (color: string) => {
		widget.style.setProperty("--mofubot-accent", color);
		rewrite(/#[0-9a-f]{6}/i, color);
		$<HTMLInputElement>("color").value = color;
		for (const b of document.querySelectorAll<HTMLElement>("[data-color]"))
			b.setAttribute("aria-pressed", String(b.dataset.color === color));
	};
	$("colors").addEventListener("click", (event) => {
		const button = within(event, "[data-color]");
		if (button?.dataset.color) paint(button.dataset.color);
	});
	$("color").addEventListener("input", () => paint($<HTMLInputElement>("color").value));
	$("themes").addEventListener("click", (event) => {
		const button = within(event, "button");
		if (!button) return;
		press($("themes").children, button);
		widget.theme = button.dataset.themeIs ?? "auto";
		rewrite(/"inline"( theme="\w+")?/, `"inline"${widget.theme === "auto" ? "" : ` theme="${widget.theme}"`}`);
	});
});

// 先把请求换掉，再加载窗口
document.head.append(Object.assign(document.createElement("script"), { src: widgetScript }));
