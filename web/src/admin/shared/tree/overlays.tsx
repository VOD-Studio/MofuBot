import { useState } from "react";
import { cn } from "../lib/utils.ts";
import { Dialog, DialogContent, DialogTitle } from "../ui/base/dialog.tsx";
import { Popover, PopoverAnchor, PopoverContent } from "../ui/base/popover.tsx";
import { Sheet, SheetContent, SheetTitle } from "../ui/base/sheet.tsx";
import { Button } from "../ui/button.tsx";
import { Scroll, useWide } from "../ui/scroll.tsx";
import { Glyph } from "./glyph.tsx";
import { Nodes } from "./nodes.tsx";
import { useTree } from "./screen.ts";
import type { Dialog as DialogOf, Drawer, Node, Popover as PopoverOf } from "./types.ts";

const Footer = ({ nodes }: { nodes?: Node[] }) =>
	nodes && nodes.length > 0 ? (
		<footer className="flex flex-wrap justify-end gap-2.5 px-6 pt-3 pb-[max(--spacing(6),env(safe-area-inset-bottom))]">
			<Nodes nodes={nodes} />
		</footer>
	) : (
		<span className="pb-3" />
	);

const WIDTHS = { s: "sm:max-w-md", m: "sm:max-w-xl", l: "sm:max-w-3xl" };
/** 在界面里填过东西时，点外面不关 */
const keep = (e: { preventDefault(): void }, dirty: boolean) => dirty && e.preventDefault();

/** 里面的表单有没有改过 */
function useDirty(nodes: Node[]) {
	const { draft } = useTree();
	return nodes.some((n) => n.type === "form" && Object.keys(draft(n.id)).length > 0);
}

export function DialogNode({ id, title, width = "m", children, footer }: DialogOf) {
	const { opened, dismiss } = useTree();
	const dirty = useDirty(children);
	return (
		<Dialog open={opened.includes(id)} onOpenChange={(open) => !open && dismiss(id)}>
			<DialogContent aria-describedby={undefined} className={WIDTHS[width]} onInteractOutside={(e) => keep(e, dirty)}>
				<DialogTitle className="wrap-anywhere px-6 pt-6 pr-18 pb-3">{title}</DialogTitle>
				<Scroll inner="flex flex-col gap-4.5 px-6 pt-1.5 pb-3">
					<Nodes nodes={children} />
				</Scroll>
				<Footer nodes={footer} />
			</DialogContent>
		</Dialog>
	);
}

export function DrawerNode({ id, title, children, footer }: Drawer) {
	const { opened, dismiss } = useTree();
	const wide = useWide();
	const dirty = useDirty(children);
	return (
		<Sheet open={opened.includes(id)} onOpenChange={(open) => !open && dismiss(id)}>
			<SheetContent
				side={wide ? "right" : "bottom"}
				aria-describedby={undefined}
				onInteractOutside={(e) => keep(e, dirty)}
				className={cn("gap-0", wide ? "w-112 rounded-l-4xl sm:max-w-none" : "max-h-[94dvh]")}
			>
				<SheetTitle className="wrap-anywhere px-6 pt-6 pr-18 pb-3">{title}</SheetTitle>
				<Scroll className="grow" inner="flex flex-col gap-4.5 px-6 pt-1.5 pb-3">
					<Nodes nodes={children} />
				</Scroll>
				<Footer nodes={footer} />
			</SheetContent>
		</Sheet>
	);
}

export function PopoverNode({ label, icon, children }: PopoverOf) {
	const [open, setOpen] = useState(false);
	return (
		<Popover open={open} onOpenChange={setOpen}>
			<PopoverAnchor asChild>
				<span className="shrink-0">
					<Button onClick={() => setOpen(!open)}>
						<Glyph name={icon} size={24} />
						{label}
					</Button>
				</span>
			</PopoverAnchor>
			<PopoverContent
				collisionPadding={12}
				className="flex max-h-[70dvh] w-80 max-w-[calc(100vw-1.5rem)] flex-col gap-4 overflow-y-auto p-5"
			>
				<Nodes nodes={children} />
			</PopoverContent>
		</Popover>
	);
}
