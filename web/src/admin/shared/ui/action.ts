import { useEffect, useRef, useState } from "react";
import { announce, report } from "./feedback.tsx";

export type State = "" | "busy" | "done" | "failed";

/** 执行一次操作并给出按钮的状态：转圈、打勾，失败时晃一下并显示原因 */
export function useAction() {
	const [state, setState] = useState<State>("");
	const timer = useRef(0);
	useEffect(() => () => clearTimeout(timer.current), []);
	const settle = (next: State) => {
		setState(next);
		clearTimeout(timer.current);
		timer.current = window.setTimeout(() => setState(""), 900);
	};
	const run = async (action: () => unknown) => {
		if (state === "busy") return;
		try {
			const running = action();
			// 只是打开对话框之类的操作立即结束，不显示进度
			if (!(running instanceof Promise)) return;
			clearTimeout(timer.current);
			setState("busy");
			await running;
			settle("done");
			announce("完成");
		} catch (error) {
			settle("failed");
			report(error);
		}
	};
	return [state, run] as const;
}

/**
 * 先显示新的值再保存。onChange 返回 Promise 时，结束之前 busy 为真、再改不起作用；
 * 失败时显示原因并退回原来的值
 */
export function useAhead<T>(value: T, onChange: (value: T) => unknown) {
	const [ahead, setAhead] = useState<{ value: T } | null>(null);
	const set = async (next: T) => {
		if (ahead) return;
		const running = onChange(next);
		if (!(running instanceof Promise)) return;
		setAhead({ value: next });
		try {
			await running;
			announce("完成");
			// 重新读到的数据排在后面才交给页面，先放手会闪回原来的值
			await new Promise((done) => setTimeout(done));
		} catch (error) {
			report(error);
		} finally {
			setAhead(null);
		}
	};
	return [ahead ? ahead.value : value, ahead !== null, set] as const;
}

/** 停下来一会儿再保存，拖动时不会每动一下都提交 */
export function useSettled<T>(save: (value: T) => Promise<unknown>) {
	const [draft, setDraft] = useState<T | null>(null);
	const latest = useRef(save);
	latest.current = save;
	useEffect(() => {
		if (draft === null) return;
		const timer = setTimeout(() => {
			latest.current(draft).then(
				() => setDraft((now) => (now === draft ? null : now)),
				(error) => {
					report(error);
					setDraft(null);
				},
			);
		}, 500);
		return () => clearTimeout(timer);
	}, [draft]);
	return [draft, setDraft] as const;
}
