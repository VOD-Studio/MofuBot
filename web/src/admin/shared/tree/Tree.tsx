import { cn } from "../lib/utils.ts";
import { Loading } from "../ui/display.tsx";
import { Fill, Nodes } from "./nodes.tsx";
import { type Screen, ScreenContext } from "./screen.ts";
import { Broken } from "./state.tsx";

/**
 * 显示一个插件界面。fill 时外面给了固定的高度，最外层的分栏占满它、各滚各的；
 * 平时跟着外面一起滚动。换位置时先留着原来的内容，读到了再换
 */
export function Tree({ screen, fill = false, compact }: { screen: Screen; fill?: boolean; compact?: boolean }) {
	const { view, failure, busy } = screen;
	const moving = busy && view !== undefined && screen.at !== screen.route;
	// 后面还有别的内容时，分栏按自己的高度排，不然中间会空一大块
	const last = view?.children.findLast((n) => n.type !== "dialog" && n.type !== "drawer");
	const columns = fill && (last?.type === "split" || last?.type === "sidebar");
	if (failure) return <Broken title="没有读到" text={failure.message} onRetry={() => screen.reload().then(() => undefined)} />;
	if (!view) return compact ? <div className="skeleton h-24 rounded-3xl" /> : <Loading rows={3} />;
	return (
		<ScreenContext value={screen}>
			<div
				aria-busy={moving}
				className={cn(
					"flex min-w-0 flex-col transition-opacity delay-150",
					compact ? "gap-3" : "gap-5",
					// 每栏自己留了底边，用掉页面的那一份
					columns && "-mb-8 min-h-0 grow basis-0 [&>*]:shrink-0",
					moving && "opacity-55",
				)}
			>
				<Fill value={Boolean(columns)}>
					<Nodes nodes={view.children} />
				</Fill>
			</div>
		</ScreenContext>
	);
}
