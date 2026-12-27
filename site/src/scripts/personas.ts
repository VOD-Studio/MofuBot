/** 人设页：点一个头像，左边换成她的介绍。 */
import { $, el, within } from "./dom.ts";
import { onPage } from "./page.ts";

onPage(".who-list", (list) => {
	const buttons = [...list.querySelectorAll("button")];

	function pick(button: HTMLElement) {
		for (const other of buttons) other.setAttribute("aria-pressed", String(other === button));
		const { name = "", greeting = "", identity = "" } = button.dataset;
		const face = Object.assign(el("img"), { src: button.querySelector("img")?.src ?? "", alt: "", width: 260, height: 260 });
		$("who-main").replaceChildren(
			face,
			el("h2", "", name),
			el("p", "says", greeting),
			el("b", "", "人设卡上写着"),
			el("p", "card-text", identity),
		);
	}

	list.addEventListener("click", (event) => {
		const button = within(event, "button");
		if (button) pick(button);
	});
	if (buttons[0]) pick(buttons[0]);
});
