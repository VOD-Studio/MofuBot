import { Link, type LinkProps } from "@tanstack/react-router";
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
	return (
		<nav
			aria-label={label}
			data-part="tabs"
			className="relative flex max-w-full overflow-x-auto whitespace-nowrap [scrollbar-width:none]"
		>
			<Thumb reveal className="rounded-[17px] bg-sun" />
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
