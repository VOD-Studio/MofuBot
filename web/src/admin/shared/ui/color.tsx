import type { ReactNode } from "react";
import { cn } from "../lib/utils.ts";
import { Button } from "./button.tsx";

const COLORS = ["#ff9dbb", "#8fcdff", "#ffd968", "#8fe3c6", "#c9b5ff", "#c2703d"];

export function Colors({ value, onChange }: { value: string; onChange: (value: string) => void }) {
	const custom = !COLORS.includes(value);
	const swatch =
		"relative size-7 rounded-full shadow-[0_0_0_3px_var(--card),0_3px_7px_2px_var(--shade)] transition-transform duration-300 ease-spring hover:scale-115 aria-pressed:scale-125 data-[on=true]:scale-125";
	return (
		<div className="flex min-h-13 flex-wrap items-center justify-between gap-3">
			<span id="widget-color">主题色</span>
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

/** 一种颜色，留空时由主题色推算 */
export function Swatch({ label, value, onChange }: { label: string; value: string; onChange: (value: string) => void }) {
	return (
		<div className="flex min-h-12 items-center gap-3">
			<label className="flex min-w-0 flex-1 cursor-pointer items-center gap-3 rounded-2xl has-focus-visible:outline-2 has-focus-visible:outline-accent has-focus-visible:outline-offset-4">
				<span
					className="size-8 shrink-0 rounded-[11px] bg-field shadow-[0_0_0_3px_var(--card),0_3px_7px_2px_var(--shade)]"
					style={value ? { background: value } : undefined}
				/>
				<span className="min-w-0 truncate">{label}</span>
				<span className="ml-auto text-mut text-sm">{value || "自动"}</span>
				<input type="color" value={value || "#ffffff"} onChange={(e) => onChange(e.currentTarget.value)} className="sr-only" />
			</label>
			{/* 没有自己选颜色时也留着位置，出现时不挤动左边 */}
			<Button
				kind="plain"
				icon="refresh"
				label={`${label}改回自动`}
				className={cn(!value && "invisible")}
				onClick={() => onChange("")}
			/>
		</div>
	);
}

/** 一行设置：左边名称，右边控件，放不下时控件换到下一行 */
export const Row = ({ label, children }: { label: string; children: ReactNode }) => (
	<div className="flex min-h-14 flex-wrap items-center justify-between gap-x-3 gap-y-1.5">
		<span>{label}</span>
		{children}
	</div>
);
