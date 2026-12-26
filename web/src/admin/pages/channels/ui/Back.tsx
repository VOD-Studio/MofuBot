import { Link } from "@tanstack/react-router";
import { Icon } from "#admin/shared/ui/icon.tsx";

export const Back = () => (
	<Link
		to="/channels"
		aria-label="全部渠道"
		className="-ml-3 grid size-11 shrink-0 place-items-center rounded-2xl transition-colors hover:bg-sky"
	>
		<Icon name="back" size={30} className="wiggle" />
	</Link>
);
