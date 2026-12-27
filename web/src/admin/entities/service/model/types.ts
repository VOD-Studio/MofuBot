export interface ServiceStatus {
	version: string;
	/** 构建时的提交，本地构建时为空 */
	build: string;
	started_at: string;
	bytes: number;
	backup_at: string | null;
}
export interface LogEntry {
	at: string;
	level: "info" | "warn" | "error";
	/** 写下它的部分，是服务端的包名 */
	source: string;
	text: string;
	/** 有关的对象，例如 site、plugin、model */
	about?: Record<string, string>;
}
