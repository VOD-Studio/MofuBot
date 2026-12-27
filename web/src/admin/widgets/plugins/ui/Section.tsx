import type { ReactNode } from "react";
import { Tip } from "#admin/shared/ui/tip.tsx";

/** 详情里的一段：小标题、“?”里的说明、右边的数量 */
export const Section = ({
	title,
	help,
	end,
	children,
}: {
	title: string;
	help?: ReactNode;
	end?: ReactNode;
	children: ReactNode;
}) => (
	<section className="flex min-w-0 flex-col gap-2">
		<div className="flex items-center gap-1">
			<h3 className="font-cute text-lg/6.5">{title}</h3>
			{help && <Tip>{help}</Tip>}
			{end && <span className="ml-auto text-mut text-sm">{end}</span>}
		</div>
		{children}
	</section>
);
