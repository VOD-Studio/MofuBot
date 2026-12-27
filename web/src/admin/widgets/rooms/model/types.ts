/** 聊天室里最近的对话，以及它每次看过之后的决定 */
export interface Observation {
	messages: {
		id: string;
		name: string;
		self: boolean;
		automated: boolean;
		text: string;
		images: string;
		files?: string;
		at: string;
	}[];
	looks: {
		at: string;
		spoke: boolean;
		why: string;
		source?: string;
		reasons?: { plugin: string; summary?: string; effect?: string }[];
	}[];
	thinking: boolean;
	private: boolean;
}
