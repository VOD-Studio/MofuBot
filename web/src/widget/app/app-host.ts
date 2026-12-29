export interface OpenAppOptions {
	title?: string;
	newTab?: boolean;
}

export interface ResolvedAppInfo {
	plugin: string;
	id: string;
	name: string;
	title: string;
	description: string;
	icon: string;
	iconUrl: string;
	audience: "user" | "site" | "room";
	view?: string;
}

export interface AppHost {
	openApp(path: string, options?: OpenAppOptions): Promise<void>;
	closeApp(): void;
	appUrl(path: string, options?: { embed?: boolean }): Promise<string>;
	appInfo(path: string): Promise<ResolvedAppInfo | null>;
	signedIn(): Promise<boolean>;
	theme(): "light" | "dark";
}

let current: AppHost | null = null;
const listeners = new Set<() => void>();

export function registerHost(host: AppHost) {
	current = host;
	for (const fn of listeners) fn();
}

export function unregisterHost(host: AppHost) {
	if (current !== host) return;
	current = null;
	for (const fn of listeners) fn();
}

export function notifyHostChange(host: AppHost) {
	if (current !== host) return;
	for (const fn of listeners) fn();
}

export function getHost(): AppHost | null {
	return current;
}

export function subscribeHost(fn: () => void) {
	listeners.add(fn);
	return () => listeners.delete(fn);
}
