export interface ServiceStatus {
	version: string;
	/** 构建时的提交，本地构建时为空 */
	build: string;
	started_at: string;
	bytes: number;
	backup_at: string | null;
}
