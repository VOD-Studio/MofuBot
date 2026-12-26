export interface Persona {
	id: string;
	name: string;
	aliases?: string[];
	avatar?: string;
	identity: string;
	style: string;
	/** 声音和语气的描述 */
	voice?: string;
	/** 没有选过音色时建议的音色，靠前的优先 */
	voice_hints?: { kind: string; voice: string; name?: string }[];
	/** 选好的音色，键为模型编号，只在这台服务上有意义 */
	voice_ids?: Record<string, string>;
	states?: string[];
	state_chance?: number;
	sticker_chance?: number;
	/** 没有设置过时用 VOICE_CHANCE */
	voice_chance?: number;
	/** 默认优先使用的表情包分组或在线套组地址 */
	sticker_groups?: string[];
	boundaries?: string;
	group?: string;
	private?: string;
	greeting: string;
	suggestions?: string[];
}
/** 语音模型可以使用的音色 */
export interface Voice {
	id: string;
	name?: string;
	note?: string;
	group?: string;
	/** 不知道时没有 */
	gender?: "female" | "male" | "neutral";
}
export interface PersonaLibrary {
	personas: Persona[];
	default: Persona;
	presets: Persona[];
	/** 每个网站现在由谁当值，键是网站编号 */
	on_duty: Record<string, { persona: string; mood: { text: string; at: string } }>;
}
