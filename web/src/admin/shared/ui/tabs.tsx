import { Link, type LinkProps } from "@tanstack/react-router";
import { useEffect, useRef } from "react";
import { Thumb } from "./segment.tsx";

/** 页面标题右边的栏目，每个栏目有自己的地址 */
export function Tabs<T extends string>({
	label,
	value,
	items,
	link,
}: {
	label: string;
	value: T;
	items: Record<T, { label: string }>;
	link: (id: T) => Pick<LinkProps, "to" | "params" | "search">;
}) {
	const tabs = useRef<HTMLElement>(null);
	// 手机上栏目排不下，让选中的一项露出来
	useEffect(() => {
		const show = () =>
			tabs.current?.querySelector(`[data-tab="${value}"]`)?.scrollIntoView({ block: "nearest", inline: "center" });
		// 路由恢复滚动位置在这之后
		const frame = requestAnimationFrame(show);
		return () => cancelAnimationFrame(frame);
	}, [value]);
	return (
		<nav
			ref={tabs}
			aria-label={label}
			data-part="tabs"
			className="relative flex max-w-full overflow-x-auto [scrollbar-width:none]"
		>
			<Thumb className="rounded-[17px] bg-sun" />
			{(Object.keys(items) as T[]).map((id) => (
				<Link
					key={id}
					{...link(id)}
					replace
					resetScroll={false}
					data-tab={id}
					aria-current={id === value ? "page" : undefined}
					activeProps={{}}
					className="relative h-11 shrink-0 rounded-[17px] px-3.5 font-cute text-[17px]/11 transition-colors not-aria-[current=page]:hover:bg-off aria-[current=page]:text-plum"
				>
					{items[id].label}
				</Link>
			))}
		</nav>
	);
}
