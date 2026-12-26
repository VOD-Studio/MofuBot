import { useState } from "react";
import { Problem } from "./display.tsx";
import { useField } from "./field.tsx";

/** 编辑 JSON 对象，格式不正确时不提交 */
export function JsonArea({
	value,
	onChange,
}: {
	value?: Record<string, unknown>;
	onChange: (value: Record<string, unknown>) => void;
}) {
	const [text, setText] = useState(() => (value && Object.keys(value).length > 0 ? JSON.stringify(value, null, 2) : ""));
	const [error, setError] = useState("");
	return (
		<>
			<textarea
				{...useField()}
				rows={3}
				value={text}
				placeholder="{}"
				className="field field-sizing-content block min-h-24 w-full resize-none px-4.5 py-3 font-mono text-sm"
				aria-invalid={Boolean(error)}
				onChange={(e) => {
					const next = e.currentTarget.value;
					setText(next);
					try {
						const parsed = next.trim() ? JSON.parse(next) : {};
						if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) throw new Error();
						setError("");
						onChange(parsed);
					} catch {
						setError("不是合法的 JSON 对象，暂未采用");
					}
				}}
			/>
			{error && <Problem>{error}</Problem>}
		</>
	);
}
