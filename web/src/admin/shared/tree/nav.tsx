import { cn } from "../lib/utils.ts";
import { Thumb } from "../ui/segment.tsx";
import { Glyph } from "./glyph.tsx";
import { follow, partOf } from "./route.ts";
import { useTree } from "./screen.ts";

/**
 * 应用的几个部分。float 是手机上浮在底部的一条，其余是一排胶囊。
 * 正在换位置时先选中要去的一项
 */
export function Nav({ float, className }: { float?: boolean; className?: string }) {
	const tree = useTree();
	const nav = tree.view?.nav ?? [];
	if (nav.length === 0) return null;
	const now = partOf(nav, tree.route.path);
	return (
		<nav
			aria-label="应用里的几个部分"
			className={cn(
				"relative",
				float
					? "grid auto-cols-fr grid-flow-col gap-1 rounded-[28px] bg-card p-1.5 shadow-[0_12px_26px_-8px_var(--shade)]"
					: "flex max-w-full gap-1.5 overflow-x-auto [scrollbar-width:none]",
				className,
			)}
		>
			<Thumb className={float ? "rounded-[22px] bg-pick" : "rounded-[20px] bg-pick"} />
			{nav.map((n) => (
				<button
					key={n.to}
					type="button"
					aria-current={n === now ? "page" : undefined}
					onClick={() => {
						tree.step();
						tree.move(follow(n.to));
					}}
					className={cn(
						"relative font-cute whitespace-nowrap transition-colors aria-[current=page]:text-pick-ink",
						float
							? "flex h-13 min-w-0 flex-col items-center justify-center rounded-[22px] px-1.5 text-base/5"
							: "flex h-11 shrink-0 items-center gap-2 rounded-[20px] px-4.5 text-[17px]",
						!float && "not-aria-[current=page]:hover:bg-[color-mix(in_oklab,var(--ink)_7%,transparent)]",
					)}
				>
					{n.icon && !float && <Glyph name={n.icon} size={22} />}
					<span className="max-w-full truncate">{n.label}</span>
				</button>
			))}
		</nav>
	);
}
