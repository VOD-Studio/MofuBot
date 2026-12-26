import type { ProviderKey } from "#admin/entities/model/model/types.ts";
import type { Voice } from "#admin/entities/persona/model/types.ts";

/** 自己做的音色 */
export interface OwnVoice {
	id: string;
	name: string;
	note: string;
	gender: "" | "female" | "male" | "neutral";
	language: string;
	/** 在每个账号里的情况 */
	copies: { account: string; source: string; key: ProviderKey; ready: boolean; error?: string }[];
}
/** 账号里已有、还没有收进来的音色 */
export interface StrayVoice extends Voice {
	source: string;
	key: ProviderKey;
}
