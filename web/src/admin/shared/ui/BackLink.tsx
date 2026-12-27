import { createLink } from "@tanstack/react-router";
import type { ComponentProps } from "react";
import { Icon } from "./icon.tsx";

/** 标题前面的返回，aria-label 写清回到哪里 */
export const BackLink = createLink((props: ComponentProps<"a"> & { "aria-label": string }) => (
	<a {...props} className="-ml-3 grid size-11 shrink-0 place-items-center rounded-2xl transition-colors hover:bg-sky">
		<Icon name="back" size={30} className="wiggle" />
	</a>
));
