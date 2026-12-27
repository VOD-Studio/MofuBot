/**
 * 换页时不重新加载，脚本只运行一次，页面里的元素却是新的。每打开一个有 selector 的页面就运行一次 start。
 * signal 在离开时中止，挂在 window 和 document 上的监听、还没走完的动画都要跟着它停下。
 */
export function onPage(selector: string, start: (root: HTMLElement, signal: AbortSignal) => void) {
	const open = () => {
		const root = document.querySelector<HTMLElement>(selector);
		if (!root) return;
		const leave = new AbortController();
		document.addEventListener("astro:before-swap", () => leave.abort(), { once: true });
		start(root, leave.signal);
	};
	open();
	document.addEventListener("astro:after-swap", open);
}
