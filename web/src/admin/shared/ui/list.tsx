import type { ReactNode } from "react";
import { cn } from "../lib/utils.ts";
import { Thumb } from "./segment.tsx";
import { TONES, type Tone } from "./tone.ts";

/** 可以选中的一列，选中的底色会滑过去 */
export const List = ({ label, children, className }: { label: string; children: ReactNode; className?: string }) => (
	<ul aria-label={label} className={cn("relative flex min-w-0 flex-col gap-1", className)}>
		<Thumb className="rounded-3xl bg-lilac" />
		{children}
	</ul>
);
export function Item({
	media,
	title,
	hint,
	tag,
	end,
	selected,
	onClick,
}: {
	media?: ReactNode;
	title: ReactNode;
	hint?: ReactNode;
	/** 说明下面的标记，用于需要留意的情况 */
	tag?: ReactNode;
	end?: ReactNode;
	selected: boolean;
	onClick: () => void;
}) {
	return (
		<li>
			<button
				type="button"
				aria-pressed={selected}
				onClick={onClick}
				className="relative flex min-h-18 w-full items-center gap-3.5 rounded-3xl px-3.5 py-2.5 text-left transition-colors not-aria-pressed:hover:bg-off"
			>
				{media}
				<span className="min-w-0 flex-1">
					<span className="block truncate font-cute text-lg/6.5">{title}</span>
					{hint && <span className="block truncate text-mut text-sm">{hint}</span>}
					{tag && <span className="mt-1 block">{tag}</span>}
				</span>
				{end}
			</button>
		</li>
	);
}

/** 色块里的一行：图标、标题、说明和右侧的操作 */
export const Strip = ({
	media,
	title,
	hint,
	actions,
	tone,
	children,
}: {
	media?: ReactNode;
	title: ReactNode;
	hint?: ReactNode;
	actions?: ReactNode;
	tone: Tone | "paper";
	children?: ReactNode;
}) => (
	<li
		className={cn(
			"flex flex-wrap items-center gap-x-3.5 gap-y-2 rounded-[26px] px-4 py-3",
			tone === "paper" ? "bg-paper" : `${TONES[tone]} [--field:var(--paper)]`,
		)}
	>
		{media}
		<div className="min-w-0 flex-1 basis-32">
			<div className="wrap-anywhere font-cute text-lg/6.5">{title}</div>
			{hint && <div className="wrap-anywhere text-mut text-sm">{hint}</div>}
			{children}
		</div>
		{actions && <div className="flex flex-wrap items-center gap-1">{actions}</div>}
	</li>
);
