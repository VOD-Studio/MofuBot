import type { ReactNode } from "react";
import { Button } from "./button.tsx";

/** 只读的代码或日志，内容可以滚动 */
export const Code = ({ children }: { children: ReactNode }) => (
	<pre
		tabIndex={0}
		className="wrap-anywhere max-h-80 overflow-auto whitespace-pre-wrap rounded-3xl bg-field p-4 font-mono text-[13px]/relaxed"
	>
		{children}
	</pre>
);

/** 可以复制的内容，例如密钥和嵌入代码 */
export const Copyable = ({ text, label = "复制" }: { text: string; label?: string }) => (
	<div className="flex flex-col gap-2.5">
		<code className="wrap-anywhere select-all rounded-2xl bg-field px-4 py-3 font-mono text-[13px]/relaxed">{text}</code>
		<Button onClick={() => navigator.clipboard.writeText(text)}>{label}</Button>
	</div>
);
