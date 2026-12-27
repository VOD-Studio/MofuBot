/** 文档正文：右侧标出正在读的一节。 */
import { onPage } from "./page.ts";

onPage(".toc", (toc, signal) => {
	const links = [...toc.querySelectorAll<HTMLAnchorElement>('a[href^="#"]')];
	const heads = links.flatMap((a) => document.getElementById(decodeURIComponent(a.hash.slice(1))) ?? []);

	const mark = () => {
		// 顶栏下面一点的地方算正在读
		const at = Math.max(
			0,
			heads.findLastIndex((h) => h.getBoundingClientRect().top < 140),
		);
		links.forEach((a, i) => {
			if (i === at) a.setAttribute("aria-current", "true");
			else a.removeAttribute("aria-current");
		});
	};
	addEventListener("scroll", mark, { passive: true, signal });
	mark();
});
