export interface SiteFunction {
	name: string;
	title: string;
	description: string;
	group?: string;
	risk: "read" | "write" | "confirm";
	target?: string;
	public?: boolean;
	admin?: boolean;
}
