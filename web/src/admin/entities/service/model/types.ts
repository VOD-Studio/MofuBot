export interface ServiceStatus {
	version: string;
	/** 构建时的提交，本地构建时为空 */
	build: string;
	started_at: string;
	bytes: number;
	backup_at: string | null;
	latest_version?: string;
}
export interface ReleaseSection {
	title: string;
	changes: string[];
}
export interface AvailableRelease {
	version: string;
	date?: string;
	url?: string;
	image?: string;
	prerelease?: boolean;
	relation: "newer" | "current" | "older";
	sections?: ReleaseSection[];
	notices?: string[];
}
export interface UpdaterStatus {
	state: "idle" | "updating" | "succeeded" | "failed" | string;
	target_version?: string;
	stage?: "pulling" | "verifying" | "recreating" | "starting" | "cleaning" | "done" | string;
	progress?: number;
	current_bytes?: number;
	total_bytes?: number;
	layers_done?: number;
	layers_total?: number;
	started_at?: string;
	message?: string;
	url?: string;
	updated_at?: string;
}
export interface UpdaterInfo {
	configured: boolean;
	status?: UpdaterStatus;
	error?: string;
}
export interface PreMigrateBackup {
	name: string;
	schema_version: number;
	bytes: number;
	created_at: string;
}
export interface UpdateOverview {
	current: string;
	schema_version: number;
	check_enabled: boolean;
	checked_at?: string;
	check_error?: string;
	latest?: string;
	releases: AvailableRelease[];
	updater: UpdaterInfo;
	pre_migrate_backups?: PreMigrateBackup[];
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
