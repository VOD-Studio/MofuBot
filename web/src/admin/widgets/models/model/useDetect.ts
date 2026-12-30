import { useState } from "react";
import { api } from "#admin/shared/api/client.ts";
import { refresh } from "#admin/shared/api/query.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { toast } from "#admin/shared/ui/feedback.tsx";
import type { Detected } from "./types.ts";

/** 逐个试用这些来源的模型，给每项任务配好 */
export function useDetect() {
	const [detecting, setDetecting] = useState(false);
	const detect = async (ids: string[]) => {
		setDetecting(true);
		try {
			let left: string[] = [];
			for (const id of ids) {
				left = (await api<Detected>("POST", `providers/${id}/detect`)).missing.map(served);
				if (left.length === 0) break;
			}
			toast(left.length === 0 ? "每一项都有模型了" : `还缺${left.join("、")}，可以再加一个提供它们的来源`);
		} finally {
			setDetecting(false);
			await refresh("models", "providers", "overview");
		}
	};
	return [detecting, detect] as const;
}
