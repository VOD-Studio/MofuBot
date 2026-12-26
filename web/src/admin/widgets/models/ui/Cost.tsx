import { cn } from "#admin/shared/lib/utils.ts";
import { Tag } from "#admin/shared/ui/display.tsx";
import { yuan } from "#common/format.ts";
import type { Price } from "../lib/price.ts";
import { UNITS, type Unit } from "./Prices.tsx";

const SOON = 90 * 24 * 60 * 60 * 1000;
export const gone = ({ retired }: { retired?: string }) => Boolean(retired && Date.parse(retired) <= Date.now());

/** 用不了或快要下线的模型的标记 */
export function Fate({ of: model }: { of: { retired?: string; refused?: string } }) {
	if (model.refused) return <Tag tone="pink">用不了</Tag>;
	if (gone(model)) return <Tag tone="pink">已下线</Tag>;
	if (!model.retired || Date.parse(model.retired) - Date.now() > SOON) return null;
	return <Tag tone="lemon">{model.retired.slice(5)} 下线</Tag>;
}

/** 选模型时显示的能力和价格 */
export function Cost({
	of: model,
	unit,
	pending,
}: {
	of: Price & { vision?: boolean; retired?: string; refused?: string };
	unit?: Unit;
	pending?: boolean;
}) {
	const known = model.price_input + model.price_output > 0;
	return (
		<span className="flex shrink-0 flex-row-reverse flex-wrap items-center justify-end gap-2 text-sm tabular-nums @md:flex-row">
			<Fate of={model} />
			{model.vision && <Tag tone="sky">看图</Tag>}
			<span className={cn(!known && "text-mut")}>
				{known
					? unit
						? unit === UNITS.song
							? `每首 ${yuan(model.price_input / unit.per)}`
							: yuan(model.price_input / unit.per)
						: `输入 ${yuan(model.price_input)}，输出 ${yuan(model.price_output)}`
					: pending
						? "…"
						: "没有标价"}
			</span>
		</span>
	);
}
