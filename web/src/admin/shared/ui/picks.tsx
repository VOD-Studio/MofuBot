import { useState } from "react";
import { useAhead } from "./action.ts";

/** 可以选多项的一排按钮。onChange 返回 Promise 时，点的那个转圈到保存结束 */
export function Picks({
	label,
	options,
	value,
	onChange,
}: {
	label: string;
	options: [id: string, name: string][];
	value: string[];
	onChange: (value: string[]) => unknown;
}) {
	const [picked, busy, set] = useAhead(value, onChange);
	const [last, setLast] = useState("");
	return (
		// biome-ignore lint/a11y/useSemanticElements: 一组按钮，不需要 fieldset 的样式
		<div role="group" aria-label={label} aria-busy={busy} className="flex flex-wrap gap-2">
			{options.map(([id, name]) => {
				const on = picked.includes(id);
				return (
					<button
						key={id}
						type="button"
						aria-pressed={on}
						data-state={busy && id === last ? "busy" : ""}
						onClick={() => {
							if (busy) return;
							setLast(id);
							void set(on ? picked.filter((v) => v !== id) : [...picked, id]);
						}}
						className="acting grid h-11 max-w-full rounded-2xl bg-field px-4 font-cute transition-colors not-aria-pressed:hover:bg-lilac aria-pressed:bg-sun aria-pressed:text-plum"
					>
						<span className="label max-w-full truncate">{name}</span>
						<span className="spinner" aria-hidden="true" />
					</button>
				);
			})}
		</div>
	);
}
