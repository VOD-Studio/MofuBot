import type { Settings } from "#admin/entities/site/model/types.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Face } from "#admin/shared/ui/icon.tsx";

const COLORS = ["#ff9dbb", "#8fcdff", "#ffd968", "#8fe3c6", "#c9b5ff", "#c2703d"];

export function Colors({ value, onChange }: { value: string; onChange: (value: string) => void }) {
	const custom = !COLORS.includes(value);
	const swatch =
		"relative size-7 rounded-full shadow-[0_0_0_3px_var(--card),0_3px_7px_2px_var(--shade)] transition-transform duration-300 ease-spring hover:scale-115 aria-pressed:scale-125 data-[on=true]:scale-125";
	return (
		<div className="flex min-h-13 flex-wrap items-center justify-between gap-3">
			<span id="widget-color">颜色</span>
			{/* biome-ignore lint/a11y/useSemanticElements: 一排色块，不需要 fieldset 的样式 */}
			<div role="group" aria-labelledby="widget-color" className="flex items-center gap-3.5 pr-1">
				{COLORS.map((color) => (
					<button
						key={color}
						type="button"
						aria-label={color}
						aria-pressed={color === value}
						onClick={() => onChange(color)}
						className={cn(swatch, "outline-offset-4! grid place-items-center text-white")}
						style={{ background: color }}
					>
						{color === value && "♥"}
					</button>
				))}
				<label
					data-on={custom}
					className={cn(swatch, "cursor-pointer has-focus-visible:outline-2 has-focus-visible:outline-accent outline-offset-4")}
					style={{ background: custom ? value : "conic-gradient(#ff9dbb,#ffd968,#8fe3c6,#8fcdff,#c9b5ff,#ff9dbb)" }}
				>
					<span className="sr-only">自己选颜色</span>
					<input
						type="color"
						value={value}
						onChange={(e) => onChange(e.currentTarget.value)}
						className="absolute inset-0 size-full cursor-pointer opacity-0"
					/>
				</label>
			</div>
		</div>
	);
}

/** 聊天窗口在网页里大概的样子 */
export const Preview = ({ widget, name, avatar }: { widget: Settings["widget"]; name: string; avatar?: string }) => (
	<div aria-hidden="true" className="relative h-52 overflow-hidden rounded-[26px] bg-sky p-4">
		<div className="flex gap-1.5">
			{["#ff9dbb", "#ffd968", "#8fe3c6"].map((c) => (
				<i key={c} className="size-2 rounded-full" style={{ background: c }} />
			))}
		</div>
		<div className="mt-4 h-4 w-1/2 rounded-full bg-paper" />
		<div className="mt-3 h-2.5 rounded-full bg-paper" />
		<div className="mt-2 h-2.5 w-10/12 rounded-full bg-paper" />
		<div
			className={cn(
				"absolute bottom-4.5 w-34 rounded-[22px] p-3 pt-2 text-plum shadow-[0_0_0_4px_#fff,0_8px_18px_-4px_var(--shade)] transition-[left,opacity,scale] duration-500 ease-spring",
				widget.position === "left" ? "left-4.5" : "left-[calc(100%-9.625rem)]",
				!widget.enabled && "scale-75 opacity-0",
			)}
			style={{ background: `color-mix(in srgb, ${widget.color} 20%, #fff)` }}
		>
			<Face name={name} src={avatar} className="absolute -top-4 left-2 size-10 border-3" />
			<p className="truncate pl-10 font-cute leading-6">{name}</p>
			<div className="mt-2 h-5 w-18 rounded-[3px_10px_10px_10px] bg-white" />
			<div
				className="mt-1.5 ml-auto h-5 w-20 rounded-[10px_10px_3px_10px]"
				style={{ background: `color-mix(in srgb, ${widget.color} 60%, #fff)` }}
			/>
			<div className="mt-2 h-6 rounded-[10px] bg-white" />
		</div>
	</div>
);
