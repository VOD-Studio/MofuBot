/** 插件页：按分类和关键词筛选，点一张卡片看详情。手机上详情从底部升起。 */
import { $, press, within } from "./dom.ts";
import { onPage } from "./page.ts";
import { slide } from "./story.ts";

const MOVE = { duration: 460, easing: "cubic-bezier(.2,.8,.2,1)" };

onPage("#market", (market, signal) => {
	const grid = $("grid");
	const cards = [...grid.querySelectorAll<HTMLElement>("[data-id]")];
	const tabs = [...market.querySelectorAll<HTMLElement>(".seg button")];
	const find = $<HTMLInputElement>("find");
	const detail = $("detail");
	const calm = matchMedia("(prefers-reduced-motion: reduce)");
	const phone = matchMedia("(max-width: 860px)");

	const filter = () => {
		const kind = tabs.find((tab) => tab.getAttribute("aria-pressed") === "true")?.dataset.kind;
		const typed = find.value.trim().toLowerCase().split(/\s+/);
		const before = new Map(cards.filter((card) => !card.hidden).map((card) => [card, card.getBoundingClientRect()]));
		for (const card of cards)
			card.hidden = (!!kind && card.dataset.kind !== kind) || !typed.every((word) => (card.dataset.words ?? "").includes(word));
		$("none").hidden = cards.some((card) => !card.hidden);
		if (calm.matches) return;
		// 留下的卡片从原来的位置滑过去，新出现的淡入
		for (const card of cards) {
			if (card.hidden) continue;
			const from = before.get(card);
			const to = card.getBoundingClientRect();
			if (!from)
				card.animate(
					[
						{ opacity: 0, transform: "scale(.92)" },
						{ opacity: 1, transform: "none" },
					],
					MOVE,
				);
			else if (from.x !== to.x || from.y !== to.y)
				card.animate([{ transform: `translate(${from.x - to.x}px,${from.y - to.y}px)` }, { transform: "none" }], MOVE);
		}
	};
	const choose = (tab: HTMLElement) => {
		press(tabs, tab);
		slide(tab);
		filter();
	};
	for (const tab of tabs) tab.addEventListener("click", () => choose(tab));
	find.addEventListener("input", filter);
	$("clear").addEventListener("click", () => {
		find.value = "";
		if (tabs[0]) choose(tabs[0]);
		find.focus();
	});
	const resized = new ResizeObserver(() => {
		const tab = tabs.find((one) => one.getAttribute("aria-pressed") === "true");
		if (tab) slide(tab, true);
	});
	for (const tab of tabs) resized.observe(tab);
	signal.addEventListener("abort", () => resized.disconnect());

	let opened: HTMLElement | undefined;
	const close = () => {
		if (!opened) return;
		detail.removeAttribute("data-open");
		opened.focus({ preventScroll: true });
		opened = undefined;
	};
	grid.addEventListener("click", (event) => {
		const card = within(event, "[data-id]");
		if (!card) return;
		press(cards, card);
		for (const one of detail.querySelectorAll<HTMLElement>("[data-detail]")) one.hidden = one.dataset.detail !== card.dataset.id;
		detail.scrollTop = 0;
		if (!phone.matches) return;
		opened = card;
		detail.setAttribute("data-open", "");
		$("close").focus({ preventScroll: true });
	});
	$("close").addEventListener("click", close);
	document.addEventListener("click", (event) => within(event, "#detail, [data-id]") || close(), { signal });
	addEventListener("keydown", (event) => event.key === "Escape" && close(), { signal });
});
