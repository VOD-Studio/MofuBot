import { type ReactNode, useLayoutEffect, useRef } from "react";
import { cn } from "../lib/utils.ts";

const ON = ':is([aria-pressed="true"], [aria-current="page"], [data-on="true"])';

/**
 * 垫在选中项下面的滑块，切换时滑过去。放在列表里的第一位，列表要有 relative，
 * 选中项是列表的直接子元素（或 li 的子元素），用 aria-pressed、aria-current 或 data-on 标出
 */
export function Thumb({ className, reveal }: { className: string; reveal?: boolean }) {
	const ref = useRef<HTMLSpanElement>(null);
	useLayoutEffect(() => {
		const thumb = ref.current;
		const list = thumb?.parentElement;
		if (!thumb || !list) return;
		const place = () => {
			const on = list.querySelector<HTMLElement>(`:scope > ${ON}, :scope > li > ${ON}`);
			thumb.style.opacity = on ? "1" : "0";
			if (!on) return;
			const left = on.offsetLeft;
			const width = on.offsetWidth;
			// 字体加载或窗口变窄时也要让当前栏目完整可见，只滚动这一行。
			if (reveal) {
				if (left < list.scrollLeft) list.scrollLeft = left;
				else if (left + width > list.scrollLeft + list.clientWidth) list.scrollLeft = left + width - list.clientWidth;
			}
			thumb.style.width = `${width}px`;
			thumb.style.height = `${on.offsetHeight}px`;
			thumb.style.transform = `translate(${left}px, ${on.offsetTop}px)`;
			// 第一次直接放好，之后才有滑动
			requestAnimationFrame(() => thumb.toggleAttribute("data-placed", true));
		};
		place();
		const resized = new ResizeObserver(place);
		resized.observe(list);
		for (const child of list.children) resized.observe(child);
		const changed = new MutationObserver(place);
		changed.observe(list, {
			subtree: true,
			childList: true,
			attributes: true,
			attributeFilter: ["aria-pressed", "aria-current", "data-on"],
		});
		return () => {
			resized.disconnect();
			changed.disconnect();
		};
	}, [reveal]);
	return (
		<span
			ref={ref}
			aria-hidden="true"
			className={cn(
				"pointer-events-none absolute top-0 left-0 opacity-0 data-placed:transition-[transform,width,height,opacity] data-placed:duration-400 data-placed:ease-[var(--slide)]",
				className,
			)}
		/>
	);
}

/** 几个选项里选一个，选中的滑块会滑过去 */
export function Seg<T extends string>({
	value,
	items,
	onChange,
	label,
	className,
}: {
	value: T;
	items: [T, ReactNode][];
	onChange: (value: T) => void;
	label: string;
	className?: string;
}) {
	return (
		// biome-ignore lint/a11y/useSemanticElements: fieldset 不能当作网格容器使用
		<div
			role="group"
			data-part="segment"
			aria-label={label}
			className={cn(
				"relative grid max-w-full auto-cols-[minmax(max-content,1fr)] grid-flow-col gap-1 overflow-x-auto rounded-[20px] bg-field p-1 [scrollbar-width:none]",
				className,
			)}
		>
			<Thumb className="rounded-2xl bg-sun" />
			{items.map(([id, text]) => (
				<button
					key={id}
					type="button"
					aria-pressed={id === value}
					onClick={() => onChange(id)}
					className="relative h-11 rounded-2xl px-3.5 font-cute text-base whitespace-nowrap transition-colors not-aria-pressed:hover:bg-lilac aria-pressed:text-plum"
				>
					{text}
				</button>
			))}
		</div>
	);
}
