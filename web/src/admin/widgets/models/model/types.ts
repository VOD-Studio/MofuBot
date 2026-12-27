import type { ProviderKey, ThinkingLevel, Use } from "#admin/entities/model/model/types.ts";

/** 一个密钥的余额，没有查到时有 error */
export interface KeyBalance extends ProviderKey {
	balances: { amount: number; unit: string }[];
	error?: string;
}
/** 来源提供的一个模型 */
export interface CatalogModel {
	id: string;
	name?: string;
	use: Use;
	/** 价目表里的价格，查不到时为 0 */
	price_input: number;
	price_output: number;
	price_cached: number;
	/** 来源没有自己的标价，用的是其他服务的价格 */
	price_reference: boolean;
	vision: boolean;
	/** 服务商公布的下线日期，可能还没到 */
	retired?: string;
	/** 服务商拒绝使用它的说明 */
	refused?: string;
	/** 能选的思考档位，由浅到深，不清楚时没有 */
	levels?: ThinkingLevel[];
	/** 语音来源声明的支持语言 */
	languages?: string[];
}
/** 自动选择模型的结果 */
export interface Detected {
	models: number;
	chosen: Record<string, string>;
	missing: string[];
}
