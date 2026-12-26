/** 按编号取元素。页面里没有就是写错了，直接报出来。 */
export function $<T extends HTMLElement = HTMLElement>(id: string): T {
	const node = document.getElementById(id);
	if (!node) throw new Error(`页面里没有 #${id}`);
	return node as T;
}

export function el<K extends keyof HTMLElementTagNameMap>(
	tag: K,
	className = "",
	...children: (Node | string)[]
): HTMLElementTagNameMap[K] {
	const node = document.createElement(tag);
	if (className) node.className = className;
	node.append(...children);
	return node;
}

/** 站内地址，自动带上部署的子路径。 */
export const url = (path: string) => (document.documentElement.dataset.base ?? "/") + path;

export const picture = (name: string, width: number, height = width) =>
	Object.assign(el("img"), { src: url(`img/${name}.webp`), alt: "", width, height });

/** 事件落在哪个匹配的元素里。 */
export const within = (event: Event, selector: string) =>
	event.target instanceof Element ? event.target.closest<HTMLElement>(selector) : null;

/** 一组按钮里只有一个是按下的。 */
export function press(group: Iterable<Element>, chosen: Element) {
	for (const button of group) button.setAttribute("aria-pressed", String(button === chosen));
}
