import { cn } from "#admin/shared/lib/utils.ts";
import type { Site } from "../model/types.ts";

/** 网站是否连着，连上时小脸会点头 */
export function Connected({ site }: { site: Site }) {
	const text = !site.enabled ? "已停用" : site.online ? "已连接" : site.hello.name ? "断开了" : "等它连过来";
	const on = site.enabled && site.online;
	return (
		<span
			className={cn(
				"inline-flex h-8 shrink-0 -rotate-2 items-center gap-1.5 rounded-[13px] pr-3 pl-2 font-cute text-base whitespace-nowrap shadow-[0_0_0_3px_#fff,0_4px_8px_1px_var(--shade)]",
				on ? "bg-mint-deep" : "bg-off-deep",
			)}
		>
			<svg
				aria-hidden="true"
				viewBox="0 0 24 24"
				className={cn("size-5", on && "animate-[nod_3.2s_ease-in-out_infinite]")}
				fill="none"
				stroke="currentColor"
				strokeWidth={2.2}
				strokeLinecap="round"
			>
				<path d={on ? "M5 10q2-3 4 0M15 10q2-3 4 0" : "M5 10h4M15 10h4"} />
				<path d="M9 15q1.500 2 3 0q1.500 2 3 0" />
			</svg>
			{text}
		</span>
	);
}
