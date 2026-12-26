export interface Learned {
	id: string;
	room_id: string;
	room_name: string;
	kind: "expression" | "term";
	subject: string;
	content: string;
	status: "pending" | "approved" | "rejected";
	seen: number;
}
/** 聊天室里最近的对话，以及它每次看过之后的决定 */
export interface Observation {
	messages: { id: string; name: string; self: boolean; automated: boolean; text: string; images: string; at: string }[];
	looks: { at: string; spoke: boolean; why: string }[];
	thinking: boolean;
	private: boolean;
}
/** 聊天室里记住的一件事，person 为空表示大家共同的事。 */
export interface RoomMemory {
	id: string;
	room_id: string;
	room_name: string;
	person: string;
	person_name: string;
	content: string;
	/** 内容里提到的人、事、物，提到同一样东西的记忆互相关联 */
	things: string[];
	importance: number;
	updated_at: string;
}
/** 一项记忆改动，id 为空是新增，content 为空是删除 */
export interface Revision extends RoomMemory {
	before: string;
}
