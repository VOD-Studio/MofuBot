/**
 * 首页的镜头。滚动推着镜头穿过窗户，后面几幕依次盖上来，画面只由写在元素上的几个数决定，样式见 home.css：
 * --k 推进窗户，--e 这一幕升上来多少，--p 文字出现到哪里，--o 被下一幕盖住多少，--v 后台和结尾的入场。
 * 没有动画时（系统减弱动效、窗口太矮）样式把各幕依次排开，这里只管底部的时间条。
 */
import { within } from "./dom.ts";
import { onPage } from "./page.ts";
import { slide } from "./story.ts";

/** 与 home.css 里放动画的条件一致 */
const LIVE = "(prefers-reduced-motion: no-preference) and (min-height: 560px)";
/** 镜头推进窗户要滚多少屏，文字从第几屏开始出现 */
const PUSH = 1.15;
const clamp = (value: number) => Math.min(1, Math.max(0, value));
const ease = (t: number) => (t < 0.5 ? 4 * t ** 3 : 1 - (2 - 2 * t) ** 3 / 2);

onPage("#story", (story, signal) => {
	const live = matchMedia(LIVE);
	const scenes = [...story.querySelectorAll<HTMLElement>("[data-scene]")];
	const pins = scenes.map((scene) => scene.querySelector<HTMLElement>(".pin"));
	const rising = [...document.querySelectorAll<HTMLElement>("[data-rise]")];
	const rail = story.querySelector<HTMLElement>(".rail");
	const stops = [...(rail?.querySelectorAll<HTMLElement>("button") ?? [])];
	const [hero] = scenes;
	const frame = hero?.querySelector<HTMLElement>(".frame");
	if (!hero || !frame || !rail) return;

	/** 一幕占的高度。手机收起地址栏时屏幕会变高，按最高的算，滚动途中不会跳 */
	let screen = innerHeight;
	let places: { top: number; height: number }[] = [];
	const place = (el: HTMLElement) => ({ top: el.getBoundingClientRect().top + scrollY, height: el.offsetHeight });
	const measure = () => {
		places = scenes.map(place);
		screen = pins[0]?.offsetHeight ?? innerHeight;
		if (!live.matches) {
			for (const pin of pins) if (pin) pin.style.visibility = "";
			return;
		}
		// 放大到窗框里的房间正好铺满画面，手机上只铺上面六成，下面留给文字
		const width = frame.offsetWidth * 0.916;
		const height = frame.offsetHeight * 0.736;
		const phone = innerWidth <= 860;
		const view = phone ? screen * 0.6 : screen;
		const scale = Math.max(innerWidth / width, view / height) * 1.06;
		// 手机放不下整个房间，镜头偏向她在的右边
		const aside = phone ? Math.min((width * scale - innerWidth) / 2, 0.22 * width * scale) : 0;
		hero.style.setProperty("--zoom", scale.toFixed(4));
		hero.style.setProperty("--tx", `${(innerWidth / 2 - frame.offsetLeft - frame.offsetWidth / 2 - aside).toFixed(1)}px`);
		hero.style.setProperty("--ty", `${(view / 2 - frame.offsetTop - frame.offsetHeight * 0.51).toFixed(1)}px`);
	};

	const now = new Map<string, number>();
	let moving = false;
	let request = 0;
	let last = 0;
	/** 数值追着滚动走，慢半拍，镜头就有了惯性。返回现在的值。 */
	const follow = (el: HTMLElement, name: string, i: number, to: number, keep: number) => {
		const key = name + i;
		const from = now.get(key) ?? to;
		const value = Math.abs(to - from) < 0.0008 ? to : to + (from - to) * keep;
		if (value !== to) moving = true;
		if (now.get(key) !== value) {
			now.set(key, value);
			el.style.setProperty(name, value.toFixed(4));
		}
		return value;
	};

	const tick = (time: number) => {
		request = 0;
		moving = false;
		// 每秒的快慢与刷新率无关；停过一阵再动，按一帧算
		const keep = 0.84 ** (Math.min(time - last || 16.7, 50) / 16.7);
		last = time;
		let day = -1;
		scenes.forEach((scene, i) => {
			const spot = places[i];
			const pin = pins[i];
			if (!spot || !pin) return;
			const top = spot.top - scrollY;
			if (top < screen * 0.5) day = i;
			if (!live.matches || top > screen * 1.2 || top + spot.height < screen * -0.2) return;
			const past = -top;
			const hold = spot.height - 2 * screen;
			if (i === 0) {
				const push = PUSH * screen;
				const k = follow(scene, "--k0", i, clamp(past / push), keep);
				scene.style.setProperty("--k", ease(k).toFixed(4));
				follow(scene, "--p", i, clamp((past - push * 0.76) / (0.62 * screen)), keep);
				scene.toggleAttribute("data-in", past > push * 0.76);
			} else {
				scene.style.setProperty("--e", clamp(1 - top / screen).toFixed(4));
				follow(scene, "--p", i, clamp((past + screen * 0.42) / (hold + screen * 0.42)), keep);
			}
			const over = follow(scene, "--o", i, clamp((past - hold) / screen), keep);
			pin.style.visibility = over >= 1 ? "hidden" : "";
		});
		if (day === 0 && live.matches && scrollY - (places[0]?.top ?? 0) < screen * 0.8) day = -1;
		if (day === 0 && !live.matches && scrollY < innerHeight * 0.5) day = -1;
		const end = places.at(-1);
		if (end && scrollY + innerHeight * 0.5 > end.top + end.height - (live.matches ? screen : 0)) day = -1;
		if (live.matches)
			rising.forEach((el, i) => {
				const { top } = el.getBoundingClientRect();
				if (top < innerHeight * 1.2) follow(el, "--v", i, clamp((innerHeight - top) / (innerHeight * 0.75)), keep);
			});

		rail.toggleAttribute("data-on", day >= 0);
		stops.forEach((stop, i) => {
			if (i !== day) stop.removeAttribute("aria-current");
			else if (!stop.hasAttribute("aria-current")) {
				stop.setAttribute("aria-current", "step");
				slide(stop);
			}
		});
		if (moving) wake();
	};
	const wake = () => {
		request ||= requestAnimationFrame(tick);
	};
	const again = () => {
		measure();
		wake();
	};

	/** 这一幕的文字都出来时，页面滚到哪里 */
	const settled = (i: number) => {
		const top = places[i]?.top ?? 0;
		if (!live.matches) return i ? top : top + innerHeight;
		return top + (i ? 0.45 : 1.75) * screen;
	};
	rail.addEventListener("click", (event) => {
		const i = stops.indexOf(within(event, "button") ?? rail);
		if (i >= 0) scrollTo({ top: settled(i), behavior: live.matches ? "smooth" : "instant" });
	});
	// 用键盘走到还没出现的按钮时，把那一幕带出来
	story.addEventListener("focusin", (event) => {
		const target = event.target;
		if (!live.matches || !(target instanceof HTMLElement) || !target.matches(":focus-visible")) return;
		const i = scenes.findIndex((scene) => scene.contains(target));
		if (i < 0) return;
		const spot = places[i];
		const start = target.closest(".intro") ? 0 : settled(i);
		const finish = (spot?.top ?? 0) + (target.closest(".intro") ? 0 : (spot?.height ?? 0) - 2 * screen);
		if (scrollY < start - 1 || scrollY > finish + screen * 0.2) scrollTo({ top: start, behavior: "instant" });
	});

	const picture = document.querySelector<HTMLElement>("#console .screen img");
	document.getElementById("console")?.addEventListener("click", (event) => {
		const to = within(event, "[data-view]")?.dataset.view;
		if (to && picture) picture.style.cssText = to;
	});

	addEventListener("scroll", wake, { passive: true, signal });
	addEventListener("resize", again, { signal });
	live.addEventListener("change", again, { signal });
	if (matchMedia("(pointer: fine)").matches)
		hero.addEventListener("pointermove", (event) => {
			hero.style.setProperty("--mx", ((event.clientX / innerWidth - 0.5) * 2).toFixed(3));
			hero.style.setProperty("--my", ((event.clientY / innerHeight - 0.5) * 2).toFixed(3));
		});
	const resized = new ResizeObserver(again);
	resized.observe(story);
	signal.addEventListener("abort", () => {
		cancelAnimationFrame(request);
		resized.disconnect();
	});
	measure();
	tick(performance.now());
});
