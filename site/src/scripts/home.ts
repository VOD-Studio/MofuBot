/** 首页首屏的几层随滚动和鼠标错开移动，data-drift 越大动得越多。 */
const layers = [...document.querySelectorAll<HTMLElement>("[data-drift]")];
const drift = (layer: HTMLElement) => Number(layer.dataset.drift);

if (!matchMedia("(prefers-reduced-motion: reduce)").matches) {
	addEventListener(
		"scroll",
		() => {
			if (scrollY < innerHeight * 1.2)
				for (const layer of layers) layer.style.setProperty("--y", `${(scrollY * drift(layer)) / 100}px`);
		},
		{ passive: true },
	);
	if (matchMedia("(pointer: fine)").matches)
		document.querySelector<HTMLElement>(".hero")?.addEventListener("pointermove", (event) => {
			const x = event.clientX / innerWidth - 0.5;
			for (const layer of layers) layer.style.setProperty("--x", `${x * -0.7 * drift(layer)}px`);
		});
}
