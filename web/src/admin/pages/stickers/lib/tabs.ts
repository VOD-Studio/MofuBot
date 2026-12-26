import type { Sticker } from "#admin/entities/sticker/model/types.ts";

export const tabs = (): [Sticker["status"], string][] => [
	["pending", "待审核"],
	["approved", "使用中"],
	["rejected", "不用的"],
];

export const nameOf = (s: Sticker) => s.emotions.join("，") || s.description || "没写什么时候发";
