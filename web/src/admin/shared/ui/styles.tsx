import { useRef } from "react";
import { Hint, Problem } from "./display.tsx";
import { Advanced, Area, Field } from "./field.tsx";

/** 自己写的 CSS，可以用 Tailwind。parts 是能选的部位和它们的说明 */
export function Styles({
	value,
	error,
	help,
	example,
	parts,
	onChange,
}: {
	value: string;
	error: string;
	help: string;
	example: string;
	parts: Record<string, string>;
	onChange: (value: string) => void;
}) {
	const box = useRef<HTMLDivElement>(null);
	const add = (part: string) => {
		const rule = `::part(${part}) {\n  \n}\n`;
		const before = value && !value.endsWith("\n") ? `${value}\n` : value;
		onChange(before + rule);
		// 等内容写进去之后把光标放进括号里
		requestAnimationFrame(() => {
			const area = box.current?.querySelector("textarea");
			area?.focus();
			area?.setSelectionRange(before.length + rule.length - 3, before.length + rule.length - 3);
		});
	};
	return (
		<div ref={box} className="flex flex-col gap-4">
			<Field label="样式" help={help}>
				<div className="font-mono text-[13px] [&_textarea]:font-mono [&_textarea]:text-[13px]/relaxed">
					<Area value={value} onChange={onChange} rows={8} placeholder={example} />
				</div>
			</Field>
			{/* 留出一行，报错出现时下面不动 */}
			<div role="status" className="min-h-5">
				{error && <Problem>{error}</Problem>}
			</div>
			<Advanced title="能改的部位">
				<Hint>点一下，加进上面的样式里。</Hint>
				<ul className="flex flex-wrap gap-2">
					{Object.entries(parts).map(([part, name]) => (
						<li key={part}>
							<button
								type="button"
								onClick={() => add(part)}
								className="flex min-h-11 flex-col items-start justify-center rounded-2xl bg-paper px-3.5 py-1.5 text-left transition-colors hover:bg-lilac"
							>
								<span className="text-sm">{name}</span>
								<code className="text-mut text-xs">{part}</code>
							</button>
						</li>
					))}
				</ul>
			</Advanced>
		</div>
	);
}
