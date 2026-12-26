/** 每个页面都有的交互：菜单、复制和分页。 */
import { within } from "./dom.ts";

const menu = document.querySelector(".menu");
menu?.addEventListener("click", () => menu.setAttribute("aria-expanded", String(menu.getAttribute("aria-expanded") !== "true")));
addEventListener("keydown", (event) => {
	if (event.key === "Escape") menu?.setAttribute("aria-expanded", "false");
});

document.addEventListener("click", async (event) => {
	const copy = within(event, ".copy");
	if (copy) {
		try {
			await navigator.clipboard.writeText(copy.closest(".code")?.querySelector("pre")?.textContent ?? "");
			copy.textContent = "已复制";
		} catch {
			copy.textContent = "请手动选中";
		}
		setTimeout(() => {
			copy.textContent = "复制";
		}, 1600);
		return;
	}
	const tab = within(event, "[data-tab]");
	const box = tab?.parentElement;
	if (tab && box) {
		for (const button of box.children) button.setAttribute("aria-pressed", String(button === tab));
		for (const pane of box.parentElement?.querySelectorAll<HTMLElement>("[data-pane]") ?? [])
			pane.hidden = pane.dataset.pane !== tab.dataset.tab;
	}
});

const side = document.querySelector<HTMLDetailsElement>(".doc-side");
if (side && matchMedia("(max-width: 899px)").matches) side.open = false;
