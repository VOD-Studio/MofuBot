/** 等着做、正在做或没有做成的翻唱，做好后进歌单 */
export interface Cover {
	id: string;
	title: string;
	version: string;
	persona: string;
	state: "waiting" | "working" | "failed";
	/** 没有做成的原因 */
	error?: string;
	stage?: "queue" | "download" | "separate" | "convert" | "mix";
	/** 这个阶段的进度，0 到 1 */
	progress?: number;
}
export interface Covers {
	covers: Cover[];
	/** 还缺什么才能做翻唱，什么都不缺时为空 */
	trouble: string;
}
/** 歌单里的一首歌 */
export interface Song {
	id: string;
	title: string;
	/** 例如“原版”“抖音版”，可以为空 */
	version: string;
	/** 歌名的别的叫法 */
	names: string[];
	/** 用哪个人设的声音唱的，为空时谁都能唱 */
	persona: string;
	enabled: boolean;
	uses: number;
	size: number;
}
