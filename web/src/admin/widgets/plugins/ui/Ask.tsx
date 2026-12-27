import type { ReactNode } from "react";
import { Dialog, DialogContent, DialogTitle } from "#admin/shared/ui/base/dialog.tsx";
import { Button } from "#admin/shared/ui/button.tsx";
import { Scroll } from "#admin/shared/ui/scroll.tsx";

/** 要看清楚再决定的事：上面说明，下面两个一样宽的按钮。yes 做完以后关掉 */
export function Ask({
	title,
	hint,
	no,
	yes,
	danger,
	onYes,
	onClose,
	children,
}: {
	title: string;
	hint?: ReactNode;
	/** 不做时的按钮，也可以是别的出路 */
	no: ReactNode;
	yes?: string;
	danger?: boolean;
	onYes?: () => Promise<unknown>;
	onClose: () => void;
	children?: ReactNode;
}) {
	return (
		<Dialog open onOpenChange={(open) => !open && onClose()}>
			<DialogContent aria-describedby={undefined} className="sm:max-w-lg">
				<DialogTitle className="wrap-anywhere px-6 pt-6 pr-18 pb-1">{title}</DialogTitle>
				<Scroll inner="flex flex-col gap-4 px-6 pt-1.5 pb-3">
					{hint && <p className="wrap-anywhere text-mut text-sm">{hint}</p>}
					{children}
				</Scroll>
				<footer className="grid auto-cols-fr grid-flow-col gap-2.5 px-6 pt-3 pb-[max(--spacing(6),env(safe-area-inset-bottom))] [&>*]:w-full">
					{typeof no === "string" ? <Button onClick={onClose}>{no}</Button> : no}
					{yes && (
						<Button
							kind={danger ? "danger" : "primary"}
							onClick={async () => {
								await onYes?.();
								onClose();
							}}
						>
							{yes}
						</Button>
					)}
				</footer>
			</DialogContent>
		</Dialog>
	);
}
