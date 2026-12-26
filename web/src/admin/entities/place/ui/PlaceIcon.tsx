import { cn } from "#admin/shared/lib/utils.ts";
import { Icon } from "#admin/shared/ui/icon.tsx";
import type { Place } from "../model/usePlaces.ts";

/** 放在白底方块里的图标 */
export const PlaceIcon = ({ place, className }: { place: Pick<Place, "icon">; className?: string }) => (
	<span
		className={cn(
			"grid size-13 shrink-0 place-items-center rounded-[19px] bg-paper shadow-[0_5px_9px_1px_var(--shade)]",
			className,
		)}
	>
		<Icon name={place.icon} size={36} className="wiggle" />
	</span>
);
