/** 首页：她的一天。所有对话都是写好的演示，不连接模型。 */
import { $, el, picture, press, within } from "./dom.ts";

const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;
const says = (who: string, face: string, ...text: (Node | string)[]) =>
	el("div", "b", picture(face, 40), el("p", "", el("small", "", who), ...text));
const mine = (text: string) => el("div", "b me", el("p", "", text));
/** 一条一条出现，换到别的内容时停下。 */
const player = (box: HTMLElement) => {
	let timers: ReturnType<typeof setTimeout>[] = [];
	return (nodes: HTMLElement[], gap = 650, follow = true) => {
		for (const timer of timers) clearTimeout(timer);
		timers = [];
		box.replaceChildren();
		nodes.forEach((node, i) => {
			const add = () => {
				box.append(node);
				if (follow) box.scrollTop = box.scrollHeight;
			};
			if (calm || i === 0 || !gap) add();
			else timers.push(setTimeout(add, gap * i));
		});
	};
};
const tabs = <T extends { label: string }>(box: HTMLElement, items: T[], pick: (item: T) => void) => {
	items.forEach((item, i) => {
		const button = el("button", "", item.label);
		button.type = "button";
		button.addEventListener("click", () => {
			press(box.children, button);
			pick(item);
		});
		button.setAttribute("aria-pressed", String(i === 0));
		box.append(button);
	});
	if (items[0]) pick(items[0]);
};

// 10:00 回答问题
const ask = player($("ask-log"));
tabs(
	$("ask-tabs"),
	[
		{ label: "多久浇一次水？", face: "m-smile", text: "两三周一次。土干透了再浇，冬天还可以再少点。", source: "虎尾兰养护" },
		{
			label: "猫能不能碰？",
			face: "m-curious",
			text: "别让猫啃，它对猫有轻微毒性。想放低处就换一叶兰。",
			source: "宠物友好的植物",
		},
		{ label: "你们几点关门？", face: "m-sad", text: "站里没有写营业时间，我不能乱说。你可以问问店主。", source: "" },
	],
	({ label, face, text, source }) =>
		ask([mine(label), says("莫芙", face, text, ...(source ? [el("span", "src", `出处：${source}`)] : []))], 700),
);

// 14:00 替人办事
const order = $("order");
order.addEventListener("click", (event) => {
	const choice = within(event, "[data-order]")?.dataset.order;
	if (!choice) return;
	const again = el("button", "link", "再来一次");
	again.type = "button";
	again.addEventListener("click", () => {
		$("order-done").replaceChildren();
		order.hidden = false;
		order.querySelector("button")?.focus();
	});
	order.hidden = true;
	$("order-done").replaceChildren(
		el(
			"div",
			"slip done",
			picture(choice === "yes" ? "s-like" : "s-roll", 110),
			el(
				"p",
				"",
				el("b", "", choice === "yes" ? "收到，已经下单" : "好，这单不下了"),
				choice === "yes" ? "是你点了确认，网站才真的执行。" : "没有你的确认，什么都不会发生。",
				again,
			),
		),
	);
	again.focus({ preventScroll: true });
});

// 17:00 群里聊天。need 是她肯开口所需的话量，0 表示被点名，怎样都会回。
const ROOM: { who: string; face: string; text: string; need?: number }[] = [
	{ who: "小顾", face: "f-blue", text: "我那盆又黄了" },
	{ who: "老周", face: "f-yellow", text: "浇多了吧" },
	{ who: "莫芙", face: "m-think", text: "我也觉得", need: 2 },
	{ who: "小顾", face: "f-blue", text: "@莫芙 你看呢" },
	{ who: "莫芙", face: "m-curious", text: "先看盆底有没有积水。有就倒掉，别急着换盆", need: 0 },
	{ who: "阿禾", face: "f-pink", text: "周末谁去看灯会" },
	{ who: "莫芙", face: "m-laugh", text: "我来查路线，你们定几点", need: 1 },
	{ who: "老周", face: "f-yellow", text: "七点，东门" },
	{ who: "莫芙", face: "m-proud", text: "行，七点", need: 2 },
];
const room = player($("room-log"));
const talk = $<HTMLInputElement>("talk");
const chat = (first: boolean) => {
	const level = Number(talk.value);
	$("talk-name").textContent = ["安静", "刚刚好", "话多"][level] ?? "";
	const nodes = ROOM.map(({ who, face, text, need }) => {
		if (need === undefined) return says(who, face, text);
		if (need > level) return el("p", "quiet", "莫芙看着，没说话");
		const line = says(who, face, text);
		line.classList.add("her");
		return line;
	});
	room(nodes, first ? 0 : 260, !first);
};
talk.addEventListener("input", () => chat(false));
chat(true);

// 19:00 唱歌画画
const bars = () =>
	el(
		"span",
		"wave",
		...Array.from({ length: 22 }, (_, i) =>
			Object.assign(el("i"), { style: `height:${8 + ((i * 7) % 19)}px;animation-delay:${(i % 6) * 90}ms` }),
		),
	);
const show = player($("show-log"));
tabs(
	$("show-tabs"),
	[
		{ label: "说句晚安", answer: () => says("莫芙", "m-sleepy", bars(), "早点睡，明天的事明天说。") },
		{ label: "画一盆植物", answer: () => says("莫芙", "m-proud", picture("o-plant", 150), "叶子我画成了爱心。") },
		{ label: "写首歌", answer: () => says("莫芙", "m-laugh", el("b", "", "《周一别来》"), bars(), "我现编的，不是原曲。") },
	],
	({ label, answer }) => show([mine(label), answer()], 600),
);

// 22:00 写日记
tabs(
	$("mood-tabs"),
	[
		{
			label: "被夸了",
			face: "m-proud",
			mood: "得意",
			text: "今天回了四十多句话，有人说我找得快。我装作没什么，其实天线翘了一下午。店里新上了三盆龟背竹，养护说明我看了两遍。",
		},
		{
			label: "平平常常",
			face: "m-smile",
			mood: "平静",
			text: "没什么特别的事。把新文章读完了，讲的是怎么给多肉换盆。原来根要先晾两天，我记住了。",
		},
		{
			label: "没人理",
			face: "m-sad",
			mood: "低落",
			text: "说了三句话，都没人接。算了，去看书。旧文章里有一篇写雨天的，比我现在的心情好一点。",
		},
	],
	({ face, mood, text }) =>
		$("diary").replaceChildren(picture(face, 84), el("div", "", el("b", "", `今天的心情：${mood}`), el("p", "", text))),
);

// 右下角的钟跟着页面走，首屏的几层错开移动
const marks = [...document.querySelectorAll<HTMLElement>(".mark")];
const minutes = marks.map((m, i) => {
	const [h = 0, min = 0] = (m.dataset.time ?? "").split(":").map(Number);
	return (i === marks.length - 1 ? 24 : 0) * 60 + h * 60 + min;
});
const watch = $("watch");
const layers = [...document.querySelectorAll<HTMLElement>("[data-drift]")];
const drift = (layer: HTMLElement) => Number(layer.dataset.drift);
const day = $("day");
const update = () => {
	const y = scrollY;
	if (!calm && y < innerHeight * 1.2) for (const layer of layers) layer.style.setProperty("--y", `${(y * drift(layer)) / 100}px`);
	const box = day.getBoundingClientRect();
	watch.hidden = box.top > innerHeight * 0.4 || box.bottom < innerHeight * 0.5;
	if (watch.hidden) return;
	const tops = marks.map((m) => m.getBoundingClientRect().top);
	// 顶栏下沿：一幕完全到位时正好是它的整点
	const line = 68;
	let i = tops.findLastIndex((top) => top <= line + 2);
	if (i < 0) i = 0;
	const [top = 0, next] = tops.slice(i);
	const [from = 0, to = from] = minutes.slice(i);
	const part = next === undefined ? 0 : Math.min(1, Math.max(0, (line - top) / (next - top)));
	const now = Math.round(from + part * (to - from)) % 1440;
	$("watch-time").textContent = `${String(Math.floor(now / 60)).padStart(2, "0")}:${String(now % 60).padStart(2, "0")}`;
	[...watch.querySelectorAll("a")].forEach((a, k) => {
		if (k === i) a.setAttribute("aria-current", "true");
		else a.removeAttribute("aria-current");
	});
};
let waiting = false;
const later = () => {
	if (waiting) return;
	waiting = true;
	requestAnimationFrame(() => {
		waiting = false;
		update();
	});
};
addEventListener("scroll", later, { passive: true });
addEventListener("resize", later);
update();

if (!calm && matchMedia("(pointer: fine)").matches)
	document.querySelector<HTMLElement>(".hero")?.addEventListener("pointermove", (event) => {
		const x = event.clientX / innerWidth - 0.5;
		for (const layer of layers) layer.style.setProperty("--x", `${x * -0.7 * drift(layer)}px`);
	});
