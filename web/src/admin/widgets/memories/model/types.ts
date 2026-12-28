interface ReviewItem {
	id: string;
	room_id: string;
	room_name: string;
	content: string;
	status: "pending" | "approved" | "rejected";
}
export interface Lesson extends ReviewItem {
	kind: "lesson";
	source: "group_command";
	message_id: string;
	author?: string;
	scope: "room" | "persona";
	persona_id: string;
	persona_name: string;
}
export type Learned = Lesson | (ReviewItem & { kind: "expression" | "term"; subject: string; seen: number });
/** 聊天室里记住的一件事，person 为空表示大家共同的事。 */
export interface RoomMemory {
	id: string;
	room_id: string;
	room_name: string;
	person: string;
	person_name: string;
	persona_name?: string;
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
