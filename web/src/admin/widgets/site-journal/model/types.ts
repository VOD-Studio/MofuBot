export interface JournalEntry {
	slot: string;
	kind: "diary" | "moment";
	status: "running" | "done" | "skipped" | "failed" | "unknown";
	content: string;
	message: string;
	updated_at: string;
}
