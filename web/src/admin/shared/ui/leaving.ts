import { useState } from "react";

/** 先让一行滑走，同时执行操作，失败时滑回来 */
export function useLeaving() {
	const [gone, setGone] = useState<string[]>([]);
	const leave = async (id: string, action: () => Promise<unknown>) => {
		setGone((now) => [...now, id]);
		try {
			await action();
			// 重新读到的数据排在后面才交给页面，先放手会闪回原来的位置
			await new Promise((done) => setTimeout(done));
		} finally {
			setGone((now) => now.filter((v) => v !== id));
		}
	};
	return [gone, leave] as const;
}
/** 加在行上，配合 data-gone */
export const LEAVING =
	"transition-[opacity,translate,scale,background-color] duration-300 ease-out-soft data-[gone=true]:pointer-events-none data-[gone=true]:translate-x-10 data-[gone=true]:scale-[0.97] data-[gone=true]:opacity-0";
