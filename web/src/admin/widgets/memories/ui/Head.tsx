import type { ReactNode } from "react";

/** 一栏固定在上面的标题和操作 */
export const Head = ({ title, children }: { title: string; children?: ReactNode }) => (
	<div className="flex min-h-13 flex-wrap items-center gap-x-3 gap-y-2">
		<h2 className="flex-1 whitespace-nowrap font-cute text-[22px]/7.5">{title}</h2>
		{children}
	</div>
);
