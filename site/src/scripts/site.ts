/** 每个页面都有的交互：菜单、复制和分页。 */
import { within } from "./dom.ts";
import { onPage } from "./page.ts";

onPage(".menu", (menu, signal) => {
	const open = (yes: boolean) => menu.setAttribute("aria-expanded", String(yes));
	menu.addEventListener("click", () => open(menu.getAttribute("aria-expanded") !== "true"));
	addEventListener(
		"keydown",
		(event) => {
			if (event.key === "Escape") open(false);
		},
		{ signal },
	);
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

onPage(".doc-side", (side) => {
	if (matchMedia("(max-width: 899px)").matches) (side as HTMLDetailsElement).open = false;
});
