import { useEffect, useState } from "react";
import { expand, type Place } from "./stylesheet.ts";

/**
 * 正在编辑的 CSS 展开后的样子。停下来不打字之后才展开，写到一半的内容不急着报错；
 * 没改过时用保存的，不必下载 Tailwind
 */
export function useExpanded(css: string, saved: { css: string; style: string }, place: Place) {
	const [state, setState] = useState({ style: saved.style, error: "" });
	const kept = css === saved.css;
	useEffect(() => {
		if (kept) return setState({ style: saved.style, error: "" });
		let gone = false;
		const timer = setTimeout(async () => {
			try {
				const style = await expand(css, place);
				if (!gone) setState({ style, error: "" });
			} catch (error) {
				// 预览留着上一次写对的样子
				if (!gone) setState((now) => ({ ...now, error: error instanceof Error ? error.message : String(error) }));
			}
		}, 400);
		return () => {
			gone = true;
			clearTimeout(timer);
		};
	}, [css, kept, saved.style, place]);
	return state;
}
