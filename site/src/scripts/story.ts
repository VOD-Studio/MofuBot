/** 首页和插件页共用的交互：顶栏跟着画面换深浅，切换演示，复制命令。 */
import { within } from "./dom.ts";
import { onPage } from "./page.ts";

/** 选中的底色滑到这一项下面。第一次出现，或 still 为真时，直接放到位。 */
export function slide(item: HTMLElement, still = false) {
	const group = item.parentElement;
	if (!group) return;
	group.toggleAttribute("data-still", still || !group.style.getPropertyValue("--w"));
	group.style.setProperty("--x", `${item.offsetLeft}px`);
	group.style.setProperty("--y", `${item.offsetTop}px`);
	group.style.setProperty("--w", `${item.offsetWidth}px`);
	group.style.setProperty("--h", `${item.offsetHeight}px`);
}

/** 显示 data-pane 是 key 的内容。收起再显示会让里面的动画重新播放，所以只动有变化的。 */
function show(box: HTMLElement, key: string) {
	const had = box.contains(document.activeElement);
	let first: HTMLElement | undefined;
	for (const pane of box.querySelectorAll<HTMLElement>("[data-pane]")) {
		const hidden = pane.dataset.pane !== key;
		if (pane.hidden !== hidden) pane.hidden = hidden;
		if (!hidden) first ??= pane;
	}
	for (const button of box.querySelectorAll<HTMLElement>("[data-to][aria-pressed]")) {
		const on = button.dataset.to === key;
		button.setAttribute("aria-pressed", String(on));
		if (!on) continue;
		slide(button);
		// 一排放不下时，把选中的一项露出来
		const row = button.parentElement;
		if (row && row.scrollWidth > row.clientWidth)
			row.scrollTo({ left: button.offsetLeft - (row.clientWidth - button.offsetWidth) / 2, behavior: "smooth" });
	}
	// 按下的按钮跟着内容收起时，焦点交给换上来的内容
	if (had && !box.querySelector(":focus")?.checkVisibility()) first?.querySelector("button")?.focus({ preventScroll: true });
}

onPage("[data-switch]", (_, signal) => {
	// 字体换好或窗口变宽后，按钮的位置会变
	const resized = new ResizeObserver((entries) => {
		for (const { target } of entries)
			if (target instanceof HTMLElement && target.getAttribute("aria-pressed") === "true") slide(target, true);
	});
	signal.addEventListener("abort", () => resized.disconnect());
	for (const box of document.querySelectorAll<HTMLElement>("[data-switch]")) {
		const pick = (event: Event) => {
			const key = within(event, "button[data-to]")?.dataset.to;
			if (key !== undefined) show(box, key);
		};
		box.addEventListener("click", pick);
		if ("hover" in box.dataset) box.addEventListener("mouseover", pick);
		box.addEventListener("input", (event) => {
			if (event.target instanceof HTMLInputElement && "to" in event.target.dataset) show(box, event.target.value);
		});
		for (const button of box.querySelectorAll<HTMLElement>("[data-to][aria-pressed]")) {
			resized.observe(button);
			if (button.getAttribute("aria-pressed") === "true") slide(button);
		}
	}
});

onPage(".nav", (nav, signal) => {
	const parts = [...document.querySelectorAll<HTMLElement>("[data-tone]:not(.nav)")];
	const paint = () => {
		const under = parts.findLast((part) => part.getBoundingClientRect().top <= 40) ?? parts[0];
		nav.dataset.tone = under?.dataset.tone ?? "light";
		nav.toggleAttribute("data-solid", scrollY > 30 && !(under && "clear" in under.dataset));
	};
	addEventListener("scroll", paint, { passive: true, signal });
	addEventListener("resize", paint, { signal });
	paint();

	const menu = nav.querySelector<HTMLDetailsElement>(".menu");
	const close = () => {
		if (menu) menu.open = false;
	};
	document.addEventListener("click", (event) => within(event, ".menu") || close(), { signal });
	addEventListener(
		"keydown",
		(event) => {
			if (event.key !== "Escape" || !menu?.open) return;
			close();
			menu.querySelector("summary")?.focus();
		},
		{ signal },
	);
});

document.addEventListener("click", async (event) => {
	const button = within(event, "[data-copy]");
	if (!button || "busy" in button.dataset) return;
	const label = button.querySelector("small") ?? button;
	const name = label.textContent;
	button.dataset.busy = "";
	try {
		await navigator.clipboard.writeText(button.dataset.copy ?? "");
		label.textContent = "已复制";
	} catch {
		label.textContent = "请手动选中";
	}
	setTimeout(() => {
		label.textContent = name;
		delete button.dataset.busy;
	}, 1500);
});
