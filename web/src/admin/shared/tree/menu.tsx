import type { ReactNode } from "react";
import { cn } from "../lib/utils.ts";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "../ui/base/dropdown-menu.tsx";
import { Glyph } from "./glyph.tsx";
import { useAct } from "./screen.ts";
import type { MenuItem } from "./types.ts";

/** 点开的一列操作。extra 是控件自己加上的参数 */
export function Actions({ items, children, extra }: { items: MenuItem[]; children: ReactNode; extra?: Record<string, unknown> }) {
	const [state, act] = useAct();
	return (
		<DropdownMenu>
			<DropdownMenuTrigger asChild aria-busy={state === "busy"}>
				{children}
			</DropdownMenuTrigger>
			{/* 选了打开弹窗的一项时，焦点交给弹窗 */}
			<DropdownMenuContent>
				{items.map((item, i) => (
					<DropdownMenuItem
						key={i}
						className={cn(item.danger && "text-bad data-highlighted:bg-pink")}
						onSelect={() => setTimeout(() => void act(item.action, extra))}
					>
						<Glyph name={item.icon} size={22} />
						<span className="wrap-anywhere min-w-0">{item.label}</span>
					</DropdownMenuItem>
				))}
			</DropdownMenuContent>
		</DropdownMenu>
	);
}

/** 一行后面的“更多”，没有操作时不显示 */
export const More = ({ items, name }: { items?: MenuItem[]; name: string }) =>
	items && items.length > 0 ? (
		<Actions items={items}>
			<button
				type="button"
				aria-label={`${name} 的更多操作`}
				className="grid size-11 shrink-0 place-items-center rounded-2xl text-mut transition-colors hover:bg-paper hover:text-ink data-[state=open]:bg-paper"
			>
				<svg aria-hidden="true" width="20" height="6" viewBox="0 0 20 6" fill="currentColor">
					<circle cx="3" cy="3" r="2.4" />
					<circle cx="10" cy="3" r="2.4" />
					<circle cx="17" cy="3" r="2.4" />
				</svg>
			</button>
		</Actions>
	) : null;
