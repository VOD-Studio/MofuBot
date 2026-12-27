/** 试聊中的一次回复 */
export interface Rehearsal {
	texts: string[];
	sticker?: string;
	pictures?: string[];
	files?: { name: string; data: string }[];
	voice?: string;
	/** 语音说的内容 */
	voice_text?: string;
	/** 在聊天室里试聊时，它决定不接话 */
	silent?: boolean;
	why?: string;
}
