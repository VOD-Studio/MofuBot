export interface Sticker {
	id: string;
	description: string;
	emotions: string[];
	status: "pending" | "approved" | "rejected";
	source: string;
	note?: string;
	uses: number;
	/** 所在的分组，有一个启用就能用 */
	groups: string[];
}
/** 一个在线套组和它的同步情况 */
export interface StickerKit {
	url: string;
	packs: { id: string; title: string }[];
	credit?: { title: string; url: string };
	total: number;
	done: number;
	syncing: boolean;
	error?: string;
}
/** 管理员上传的压缩包分组 */
export interface LocalStickerPack {
	id: string;
	title: string;
	count: number;
}
export interface StickerLibrary {
	stickers: Sticker[];
	/** off 是停用的分组 */
	settings: { collect: boolean; max_collected: number; kits: string[]; off: string[] };
	kits: StickerKit[];
	packs: LocalStickerPack[];
	can_analyze: boolean;
}
