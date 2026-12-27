import type { ReactNode } from "react";
import { cn } from "#admin/shared/lib/utils.ts";
import { Glyph } from "#admin/shared/tree/glyph.tsx";
import { TONES } from "#admin/shared/ui/tone.ts";
import type { Power } from "../lib/powers.ts";

/** 逐条说明插件要做的事，end 放在一行的最后 */
export const Powers = ({ list, end }: { list: Power[]; end?: (power: Power) => ReactNode }) => (
	<ul className="flex min-w-0 flex-col">
		{list.map((p) => (
			<li key={p.id} className="flex min-h-16 items-center gap-3.5 border-sky py-2.5 [&:not(:first-child)]:border-t-2">
				<span className={cn("grid size-10.5 shrink-0 place-items-center rounded-[14px]", TONES[p.tone])}>
					<Glyph name={p.icon} size={24} />
				</span>
				<span className="min-w-0 flex-1">
					<span className="wrap-anywhere block font-semibold">{p.title}</span>
					{p.note && <span className="wrap-anywhere block text-mut text-sm">{p.note}</span>}
				</span>
				{end?.(p)}
			</li>
		))}
	</ul>
);
