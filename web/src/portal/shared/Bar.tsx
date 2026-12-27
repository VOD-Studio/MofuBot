import type { ReactNode } from "react";
import { cn } from "#admin/shared/lib/utils.ts";
import { Die, Face } from "#admin/shared/ui/icon.tsx";
import type { Me } from "./me.ts";

const Arrow = () => (
	<svg aria-hidden="true" viewBox="0 0 24 24" className="size-6 shrink-0 fill-none stroke-current stroke-[3]">
		<path d="M15 5L8 12L15 19" strokeLinecap="round" strokeLinejoin="round" />
	</svg>
);

/** 从聊天窗口打开的新标签页关掉就回去了，别的情况去网站的页面 */
function leave({ back }: Me) {
	if (window.opener) window.close();
	// 没有关掉时还在这里
	setTimeout(() => {
		if (back) location.href = back;
	}, 150);
}

/** 离开应用，或者回到上一层。up 是回到上一层的做法，没有时离开。short 时只有箭头 */
export function Back({ me, up, short }: { me: Me; up?: () => void; short?: boolean }) {
	const name = me.room?.name || me.robot.name;
	const face = <Face src={me.robot.avatar} name={me.robot.name} className="size-10.5" />;
	const shown = short ? null : (
		<>
			{face}
			<span className="truncate text-base">{name}</span>
			{!me.room && <span className="truncate text-mut text-sm max-sm:hidden">{me.site.name}</span>}
		</>
	);
	const style = "flex h-13 min-w-11 max-w-full items-center gap-2.5 rounded-[20px]";
	if (!up && !me.back && !window.opener) return shown && <div className={cn(style, "px-3")}>{shown}</div>;
	return (
		<button
			type="button"
			aria-label={up ? "返回" : `回到和 ${me.robot.name} 的对话`}
			onClick={up ?? (() => leave(me))}
			className={cn(
				style,
				"transition-colors hover:bg-[color-mix(in_oklab,var(--ink)_7%,transparent)]",
				short ? "justify-center" : "pr-4 pl-2",
			)}
		>
			<Arrow />
			{shown}
		</button>
	);
}

/** 正在用的人 */
export const Self = ({ me }: { me: Me }) => (
	<span role="img" aria-label={me.user.name} className="shrink-0">
		<Die name={me.user.name} size={42} round className="border-3 border-white" />
	</span>
);

/** 只有一句话的页面，例如没有登录 */
export const Notice = ({ title, children, name }: { title: string; children: ReactNode; name?: string }) => (
	<main className="grid min-h-dvh place-items-center p-4">
		<div className="flex w-full max-w-md flex-col items-center gap-4 rounded-[38px] bg-card px-7 py-10 text-center shadow-[0_14px_30px_-14px_var(--shade)]">
			<Face name={name ?? ""} className="size-20 rotate-6" />
			<h1 className="font-cute text-[26px]/8.5">{title}</h1>
			{children}
		</div>
	</main>
);
