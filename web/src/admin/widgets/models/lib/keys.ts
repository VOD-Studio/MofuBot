import type { ClipboardEvent } from "react";

export const splitKeys = (text: string) => text.split(/\s+/).filter(Boolean);

/** 单行输入框会直接去掉换行，把几个密钥连在一起，粘贴时改用空格隔开 */
export function pasteKeys(e: ClipboardEvent<HTMLInputElement>, value: string, onChange: (value: string) => void) {
	const pasted = splitKeys(e.clipboardData.getData("text"));
	if (pasted.length < 2) return;
	e.preventDefault();
	onChange([...splitKeys(value), ...pasted].join(" "));
}
