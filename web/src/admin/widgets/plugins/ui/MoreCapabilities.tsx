import { useId, useRef, useState } from "react";
import { Popover, PopoverAnchor, PopoverContent } from "#admin/shared/ui/base/popover.tsx";
import { Tag } from "#admin/shared/ui/display.tsx";
import type { CapabilityGroup } from "../lib/gives.ts";
import { CapabilityDescriptions } from "./CapabilityDescriptions.tsx";

export function MoreCapabilities({ groups }: { groups: CapabilityGroup[] }) {
	const id = useId();
	const trigger = useRef<HTMLButtonElement>(null);
	const panel = useRef<HTMLDivElement>(null);
	const [mode, setMode] = useState<"preview" | "kept" | "keyboard" | null>(null);
	const preview = () => setMode((current) => current ?? "preview");
	const close = () => setMode(null);
	return (
		<span
			className="inline-flex"
			onPointerLeave={(event) => {
				if (event.pointerType === "mouse" && mode === "preview" && !trigger.current?.matches(":focus-visible")) close();
			}}
		>
			<Popover open={mode !== null} onOpenChange={(open) => !open && close()}>
				<PopoverAnchor asChild>
					<button
						ref={trigger}
						type="button"
						aria-label={`查看另外 ${groups.length} 项能力`}
						aria-haspopup="dialog"
						aria-expanded={mode !== null}
						aria-controls={mode ? id : undefined}
						onPointerEnter={(event) => event.pointerType === "mouse" && preview()}
						onFocus={(event) => event.currentTarget.matches(":focus-visible") && preview()}
						onClick={(event) => {
							if (mode === "kept" || mode === "keyboard") return close();
							setMode(event.detail === 0 ? "keyboard" : "kept");
							if (event.detail === 0) panel.current?.focus();
						}}
						className="group rounded-[10px] outline-offset-2 focus-visible:outline-2 focus-visible:outline-accent"
					>
						<Tag tone="paper" className="group-hover:bg-lilac group-aria-expanded:bg-lilac">
							+{groups.length}
						</Tag>
					</button>
				</PopoverAnchor>
				<PopoverContent
					ref={panel}
					id={id}
					aria-labelledby={`${id}-title`}
					sideOffset={0}
					collisionPadding={12}
					hideWhenDetached
					onOpenAutoFocus={(event) => {
						event.preventDefault();
						if (mode === "keyboard") panel.current?.focus();
					}}
					onCloseAutoFocus={(event) => event.preventDefault()}
					onInteractOutside={(event) => trigger.current?.contains(event.target as Node) && event.preventDefault()}
					onEscapeKeyDown={() => {
						if (panel.current?.contains(document.activeElement)) trigger.current?.focus();
					}}
					onKeyDown={(event) => {
						if (event.key !== "Tab") return;
						// 浮层只有可阅读内容，从原按钮继续 Tab，不把焦点留在 Portal 里。
						trigger.current?.focus();
						close();
					}}
					className="max-h-(--radix-popover-content-available-height) w-80 max-w-(--radix-popover-content-available-width) overflow-y-auto overscroll-contain px-4 py-3"
				>
					<h2 id={`${id}-title`} className="mb-2 font-cute text-lg/6">
						更多能力
					</h2>
					<CapabilityDescriptions groups={groups} />
				</PopoverContent>
			</Popover>
		</span>
	);
}
