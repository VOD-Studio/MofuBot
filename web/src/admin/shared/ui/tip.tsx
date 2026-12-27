import { type ReactNode, useRef, useState } from "react";
import { Popover, PopoverAnchor, PopoverContent } from "./base/popover.tsx";

/** 名称后面的“?”，指着或点一下才显示说明，浮在内容上面。id 给输入框当说明用 */
export function Tip({ id, children }: { id?: string; children: ReactNode }) {
	const button = useRef<HTMLButtonElement>(null);
	const [open, setOpen] = useState(false);
	// 点开的要再点一下、点别处或按 Esc 才收起，不随鼠标离开
	const [kept, setKept] = useState(false);
	const close = () => {
		setOpen(false);
		setKept(false);
	};
	return (
		<Popover open={open} onOpenChange={(next) => !next && close()}>
			{id && (
				<span id={id} hidden>
					{children}
				</span>
			)}
			<PopoverAnchor asChild>
				<button
					ref={button}
					type="button"
					aria-label="说明"
					aria-expanded={open}
					onClick={() => {
						if (kept) return close();
						setOpen(true);
						setKept(true);
					}}
					onPointerEnter={(e) => e.pointerType === "mouse" && setOpen(true)}
					onPointerLeave={() => !kept && setOpen(false)}
					onFocus={(e) => e.currentTarget.matches(":focus-visible") && setOpen(true)}
					onBlur={close}
					className="group/tip -my-2.5 -mr-2 -ml-1.5 grid size-11 shrink-0 place-items-center rounded-full outline-none"
				>
					<span
						aria-hidden="true"
						className="grid size-5 place-items-center rounded-full bg-paper text-[13px]/none text-mut shadow-[inset_0_0_0_2px_#a99bc9] transition-[background-color,rotate,scale] duration-300 ease-spring group-hover/tip:-rotate-10 group-hover/tip:scale-112 group-hover/tip:bg-sun group-hover/tip:text-plum group-focus-visible/tip:outline-2 group-focus-visible/tip:outline-accent group-focus-visible/tip:outline-offset-2"
					>
						?
					</span>
				</button>
			</PopoverAnchor>
			<PopoverContent
				role="tooltip"
				collisionPadding={12}
				onOpenAutoFocus={(e) => e.preventDefault()}
				onCloseAutoFocus={(e) => e.preventDefault()}
				onInteractOutside={(e) => button.current?.contains(e.target as Node) && e.preventDefault()}
				className="wrap-anywhere pointer-events-none w-max max-w-[min(19.25rem,calc(100vw-1.5rem))] rounded-[18px] bg-[light-dark(#43355f,#2b2140)] px-4 py-3 text-sm/5.5 text-white shadow-[0_12px_22px_-6px_rgb(67_53_95/0.5)] [&_b]:font-semibold [&_b]:text-[#ffe070] [&_p+p]:mt-1"
			>
				{children}
			</PopoverContent>
		</Popover>
	);
}

/** 说明里逐项解释几个选项 */
export const Terms = ({ items }: { items: [name: string, meaning: string][] }) =>
	items.map(([name, meaning]) => (
		<p key={name}>
			<b>{name}</b> {meaning}
		</p>
	));
