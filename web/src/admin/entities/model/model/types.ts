export interface Kind {
	id: string;
	label: string;
	default_base_url?: string;
	help?: string;
	/** 只提供语音合成 */
	speech_only?: boolean;
	/** 能创建和复刻音色 */
	makes_voices?: boolean;
}
/** 常见的模型服务，选好后只需填写密钥 */
export interface Vendor {
	id: string;
	label: string;
	kind: string;
	base_url: string;
	key_url?: string;
	/** 查看余额和用量的页面 */
	billing_url?: string;
	/** 添加之前应当知道的限制 */
	note?: string;
}
export interface Provider {
	id: string;
	kind: string;
	name: string;
	base_url: string;
	headers?: Record<string, string>;
	options?: Record<string, unknown>;
	enabled: boolean;
	has_key: boolean;
	keys?: ProviderKey[];
	/** 只用于新增来源，多个用空白隔开 */
	api_key?: string;
	/** 要增加的密钥，多个用空白隔开 */
	add_keys?: string;
	/** 要移除的密钥编号 */
	drop_keys?: string[];
	/** 已有密钥的新顺序，写密钥编号 */
	key_order?: string[];
	/** 除了密钥和名称之外一样的来源数量 */
	twins?: number;
}
export interface ProviderKey {
	id: string;
	/** 末尾几位，密钥太短时没有 */
	tail?: string;
	/** 暂时停用的原因 */
	trouble?: "limited" | "broke" | "refused";
}
export type ThinkingLevel = "off" | "minimal" | "low" | "medium" | "high" | "xhigh" | "max";
export interface SpeechCapabilities {
	instructions?: boolean;
	audio_tags?: boolean;
	tag_dialect?: string;
	expressiveness?: "steady" | "vivid" | "";
	languages?: string[];
}
export interface Model {
	id: string;
	provider_id: string;
	name: string;
	model: string;
	max_tokens: number;
	vision: boolean;
	/** 空字符串由模型决定 */
	thinking: "" | ThinkingLevel;
	/** 能选的思考档位，由浅到深，不清楚时没有 */
	levels?: ThinkingLevel[];
	speech?: SpeechCapabilities;
	extra?: Record<string, unknown>;
	price_input: number;
	price_output: number;
	/** 命中缓存的输入价格 */
	price_cached: number;
	/** 价格来自公开价目表，每天更新 */
	price_listed: boolean;
	/** 从标识和公开价目表推断的用途 */
	use: Use;
	/** 服务商公布的下线日期，可能还没到 */
	retired?: string;
}
export interface Task {
	id: string;
	label: string;
	help: string;
	fallback?: string;
}
export interface ModelConfig {
	kinds: Kind[];
	vendors: Vendor[];
	tasks: Task[];
	providers: Provider[];
	models: Model[];
	routes: Record<string, string[]>;
	/** 每个来源最近 30 天的估算费用，单位是元 */
	spend: Record<string, number>;
	/** 每项任务最近 30 天的平均耗时，单位是毫秒 */
	speed: Record<string, number>;
	/** 各项任务里最近一次调用失败、之后还没有成功过的模型，键依次为任务 ID 和模型 ID */
	faults: Record<string, Record<string, { at: string; error: string }>>;
}

export interface Tested {
	reply: string;
	/** shown 看得到内容，hidden 想过但服务商没有给出内容，none 没有思考。不是对话时没有 */
	thinking?: "shown" | "hidden" | "none";
}

/** voice 既能说又能听 */
export type Use = "chat" | "embedding" | "image" | "speech" | "song" | "cover" | "hearing" | "voice" | "other";
