import { cn } from "../lib/utils.ts";
import { Loading } from "../ui/display.tsx";
import { Fill, type Shell } from "./fill.ts";
import { Nav } from "./nav.tsx";
import { Nodes } from "./nodes.tsx";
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
	const moving = busy && view !== undefined && screen.at !== screen.route;
	const columns = fill && inColumns(view);
	const own = typeof fill === "object";
	if (failure) return <Broken title="没有读到" text={failure.message} onRetry={() => screen.reload().then(() => undefined)} />;
	if (!view) return compact ? <div className="skeleton h-24 rounded-3xl" /> : <Loading rows={3} />;
	return (
		<ScreenContext value={screen}>
			<div
				aria-busy={moving}
				className={cn(
					"flex min-w-0 flex-col transition-opacity delay-150",
					compact ? "gap-3" : "gap-5",
					columns && "min-h-0 grow basis-0 [&>*]:shrink-0",
					// 每栏自己留了底边，用掉页面的那一份
					columns && !own && "-mb-8",
					moving && "opacity-55",
				)}
			>
				{!own && !compact && (view.nav || view.tools) && (
					<div className="flex flex-wrap items-center gap-x-4 gap-y-2.5">
						<Nav className="mr-auto" />
						{view.tools && (
							<div className="flex min-w-0 items-center gap-2 max-sm:w-full sm:max-w-sm [&_search]:min-w-56">
								<Nodes nodes={view.tools} />
							</div>
						)}
					</div>
				)}
				<Fill value={columns ? fill : false}>
					<Nodes nodes={view.children} />
				</Fill>
			</div>
		</ScreenContext>
	);
}
