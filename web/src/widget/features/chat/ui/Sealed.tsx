import { type ComponentChild, render } from "preact";
import { useLayoutEffect, useRef } from "preact/hooks";

/** 自带的样式和主题，不含后台里写的 CSS */
const shared = (root: ShadowRoot) => [...root.children].filter((el) => el.matches("style:not([data-own])"));

/**
 * 自成一块的内容，后台里写的 CSS 选不中里面的元素，只有主题的颜色、圆角和字体跟进来。
 *
 * 确认卡片放在这里：主题可以从别处导入，不能让里面的样式改掉要确认的内容，或把“确认”画成“取消”。
 * 这里挡不住从外面藏起或盖住整块，所以真正的窗口在等待确认时还会停用那份 CSS，见 app/look.ts。
 */
export function Sealed({ children }: { children: ComponentChild }) {
	const host = useRef<HTMLDivElement>(null);
	const inside = useRef<HTMLDivElement>(null);
	useLayoutEffect(() => {
		if (!host.current) return;
		const outer = host.current.getRootNode() as ShadowRoot;
		const root = host.current.shadowRoot ?? host.current.attachShadow({ mode: "open" });
		inside.current = document.createElement("div");
		inside.current.style.display = "contents";
		root.replaceChildren(...shared(outer).map((style) => style.cloneNode(true)), inside.current);
		const mount = inside.current;
		return () => render(null, mount);
	}, []);
	// 每次都重新显示，状态变化才传得进去
	useLayoutEffect(() => {
		if (!host.current || !inside.current) return;
		const outer = host.current.getRootNode() as ShadowRoot;
		host.current.dataset.theme = (outer.host as HTMLElement).dataset.theme;
		for (const [i, { textContent }] of shared(outer).entries()) {
			const copy = host.current.shadowRoot?.children[i];
			if (copy && copy.textContent !== textContent) copy.textContent = textContent;
		}
		render(children, inside.current);
	});
	return <div ref={host} />;
}
