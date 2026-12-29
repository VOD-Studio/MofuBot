import { useLayoutEffect, useRef } from "react";
import { cn } from "../lib/utils.ts";
import { Loading } from "../ui/display.tsx";
import { Fill, type Shell } from "./fill.ts";
import { Nav } from "./nav.tsx";
import { Nodes } from "./nodes.tsx";
import { keyOf } from "./route.ts";
import { type Screen, ScreenContext } from "./screen.ts";
import { Broken } from "./state.tsx";
import type { View } from "./types.ts";

/** 最外面是不是分栏。后面还有别的内容时，分栏按自己的高度排，不然中间会空一大块 */
export function inColumns(view?: View) {
	const last = view?.children.findLast((n) => n.type !== "dialog" && n.type !== "drawer");
	return last?.type === "split" || last?.type === "sidebar";
}

/**
 * 显示一个插件界面。fill 时外面给了固定的高度，最外层的分栏占满它、各滚各的；
 * 平时跟着外面一起滚动。换位置时先留着原来的内容，读到了再换。
 * fill 是 Shell 时这个应用有自己的网页，标题栏和几个部分由外面显示
 */
export function Tree({ screen, fill = false, compact }: { screen: Screen; fill?: boolean | Shell; compact?: boolean }) {
	const { view, failure, busy } = screen;
	const moving = busy && view !== undefined && keyOf(screen.at) !== keyOf(screen.route);
	const columns = fill && inColumns(view);
	const own = typeof fill === "object";
	const root = useRef<HTMLDivElement>(null);
	const atPath = useRef(screen.at.path);
	useLayoutEffect(() => {
		if (atPath.current === screen.at.path) return;
		atPath.current = screen.at.path;
		// 换了路径且新内容到了再回到顶部，只改参数或还在加载时不动
		if (own || compact) return;
		const box = root.current?.closest<HTMLElement>(".scroll-view");
		if (box && getComputedStyle(box).overflowY !== "visible") box.scrollTop = 0;
		else document.scrollingElement?.scrollTo(0, 0);
	}, [screen.at.path, own, compact]);
	if (failure) return <Broken title="没有读到" text={failure.message} onRetry={() => screen.reload().then(() => undefined)} />;
	if (!view) return compact ? <div className="skeleton h-24 rounded-3xl" /> : <Loading rows={3} />;
	return (
		<ScreenContext value={screen}>
			<div
				ref={root}
				className={cn(
					"flex min-w-0 flex-col",
					compact ? "gap-3" : "gap-5",
					columns && "min-h-0 grow basis-0",
					// 每栏自己留了底边，用掉页面的那一份
					columns && !own && "-mb-8",
				)}
			>
				{!own && !compact && (view.nav || view.tools) && (
					<div className="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-2.5">
						<Nav className="mr-auto" />
						{view.tools && (
							<div className="flex min-w-0 items-center gap-2 max-sm:w-full sm:max-w-sm [&_search]:min-w-56">
								<Nodes nodes={view.tools} />
							</div>
						)}
					</div>
				)}
				<div
					aria-busy={moving}
					className={cn(
						"flex min-w-0 flex-col transition-opacity duration-150",
						compact ? "gap-3" : "gap-5",
						columns && "min-h-0 grow basis-0 [&>*]:shrink-0",
						// 很快读完时不淡出，读完后立刻恢复清晰
						moving ? "opacity-55 delay-150" : "delay-0",
					)}
				>
					<Fill value={columns ? fill : false}>
						<Nodes nodes={view.children} />
					</Fill>
				</div>
			</div>
		</ScreenContext>
	);
}
