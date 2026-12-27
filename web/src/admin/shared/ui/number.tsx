import { useId, useState } from "react";
import { brief } from "#common/format.ts";
import { useField, type Value } from "./field.tsx";
import { Tip } from "./tip.tsx";

const compact = (value: number) => (value >= 10_000 && value % 1000 === 0 ? brief(value) : String(value));

/** 一行：左边名称，右边加减和直接填写。zero 是数值为 0 时显示的字 */
export function Count({
	label,
	help,
	value,
	onChange,
	step = 1,
	zero,
	unit = "",
	max = Number.MAX_SAFE_INTEGER,
}: Value<number> & { label: string; help?: string; step?: number; zero?: string; unit?: string; max?: number }) {
	const id = useId();
	const [typing, setTyping] = useState<string | null>(null);
	const set = (next: number) => onChange(Math.min(max, Math.max(0, next)));
	const shown = value === 0 && zero ? zero : `${compact(value)}${unit && ` ${unit}`}`;
	const key = "size-11 shrink-0 rounded-[17px] text-[22px] transition-[scale,background-color] hover:bg-lilac active:scale-80";
	return (
		<div className="flex min-h-13 items-center justify-between gap-3">
			<span className="flex min-w-0 items-center gap-1">
				<label htmlFor={id} className="min-w-0">
					{label}
				</label>
				{help && <Tip>{help}</Tip>}
			</span>
			<span className="field flex shrink-0 items-center">
				<button type="button" className={key} aria-label={`减少${label}`} onClick={() => set(value - step)}>
					−
				</button>
				<input
					id={id}
					inputMode="numeric"
					autoComplete="off"
					className="h-11 w-16 bg-transparent text-center font-cute text-lg"
					value={typing ?? shown}
					onFocus={() => setTyping(String(value))}
					onChange={(e) => {
						setTyping(e.currentTarget.value);
						set(Number.parseInt(e.currentTarget.value, 10) || 0);
					}}
					onBlur={() => setTyping(null)}
				/>
				<button type="button" className={key} aria-label={`增加${label}`} onClick={() => set(value + step)}>
					+
				</button>
			</span>
		</div>
	);
}

/** 小数输入，例如价格。留空表示 0 */
export const Decimal = ({ value, onChange, label }: Value<number> & { label: string }) => {
	const [text, setText] = useState<string | null>(null);
	return (
		<input
			{...useField()}
			aria-label={label}
			inputMode="decimal"
			autoComplete="off"
			placeholder="未知"
			className="field h-11 w-full min-w-0 px-2 text-center"
			value={text ?? (value ? String(value) : "")}
			onFocus={() => setText(value ? String(value) : "")}
			onChange={(e) => {
				setText(e.currentTarget.value);
				onChange(Math.max(0, Number.parseFloat(e.currentTarget.value) || 0));
			}}
			onBlur={() => setText(null)}
		/>
	);
};

/** 0 到 1 的概率，拖动条纹调整 */
export const Percent = ({ label, value, onChange, step = 0.05 }: Value<number> & { label: string; step?: number }) => (
	<label className="relative block rounded-2xl py-1 has-focus-visible:outline-2 has-focus-visible:outline-accent has-focus-visible:outline-offset-4">
		<span className="flex justify-between gap-2">
			{label}
			<span className="font-cute text-lg/6">{Math.round(value * 100)}%</span>
		</span>
		<span className="mt-2.5 block h-3.5 overflow-hidden rounded-full bg-pink">
			<span
				className="striped block h-full rounded-full transition-[width] duration-300 ease-out-soft"
				style={{ width: `${value * 100}%` }}
			/>
		</span>
		<input
			type="range"
			min={0}
			max={1}
			step={step}
			value={value}
			aria-valuetext={`${Math.round(value * 100)}%`}
			onChange={(e) => onChange(e.currentTarget.valueAsNumber)}
			className="absolute inset-0 m-0 size-full cursor-ew-resize opacity-0"
		/>
	</label>
);
