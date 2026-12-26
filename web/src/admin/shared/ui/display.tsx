import type { ReactNode } from "react";
import { served } from "../i18n/i18n.ts";
import { cn } from "../lib/utils.ts";
import { Face } from "./icon.tsx";
import { DEEP, type Tone } from "./tone.ts";

export const Hint = ({ children }: { children: ReactNode }) => <p className="wrap-anywhere text-mut text-sm">{children}</p>;
/** 失败的原因，服务端给的原因会翻译成界面的语言 */
export const Problem = ({ children }: { children: ReactNode }) => (
	<p className="wrap-anywhere text-bad text-sm">{typeof children === "string" ? served(children) : children}</p>
);

export function Empty({ title, children }: { title?: string; children: ReactNode }) {
	return (
		<div className="flex flex-col items-center gap-3 px-4 py-10 text-center">
			<Face name="" className="size-20 rotate-6" />
			{title && <h2 className="font-cute text-[22px]/7.5">{title}</h2>}
			<div className="max-w-md text-mut">{children}</div>
		</div>
	);
}

export const Skeleton = ({ className }: { className?: string }) => <span className={cn("skeleton block", className)} />;

/** 内容出现之前的占位，形状和页面大致相同：左边几行，右边一块 */
export const Loading = ({ rows = 3, tall }: { rows?: number; tall?: boolean }) => (
	<div
		role="status"
		aria-label="正在读取"
		className="grid grid-cols-1 items-start gap-x-8 gap-y-4 lg:grid-cols-[minmax(0,1fr)_22rem]"
	>
		<div className="flex flex-col gap-4">
			{Array.from({ length: rows }, (_, i) => (
				<Skeleton key={i} className={cn("w-full rounded-[28px]", tall ? "h-37" : "h-18")} />
			))}
		</div>
		<Skeleton className="h-96 rounded-4xl max-lg:hidden" />
	</div>
);

export const Tag = ({ tone, className, children }: { tone?: Tone | "paper"; className?: string; children: ReactNode }) => (
	<span
		className={cn(
			"inline-flex h-6.5 shrink-0 items-center rounded-[10px] px-2.5 font-normal text-[13px] whitespace-nowrap",
			tone === "paper" ? "bg-paper" : DEEP[tone ?? "off"],
			className,
		)}
	>
		{children}
	</span>
);
