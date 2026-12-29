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
	/** 每次连接、登录切换或刷新时递增，用于通知内嵌应用重置会话与缓存 */
	revision(): number;
	/** 记住未登录时想要打开的应用路径，待登录后自动恢复 */
	remember(path: string): void;
}

const hosts: AppHost[] = [];
const listeners = new Set<() => void>();

function notifyAll() {
	for (const fn of listeners) fn();
}

export function registerHost(host: AppHost) {
	const index = hosts.indexOf(host);
	if (index >= 0) hosts.splice(index, 1);
	hosts.push(host);
	notifyAll();
}

export function unregisterHost(host: AppHost) {
	const index = hosts.indexOf(host);
	if (index < 0) return;
	hosts.splice(index, 1);
	notifyAll();
}

export function notifyHostChange(host: AppHost) {
	if (hosts[hosts.length - 1] !== host) return;
	notifyAll();
}

export function getHost(): AppHost | null {
	return hosts[hosts.length - 1] ?? null;
}

export function subscribeHost(fn: () => void) {
	listeners.add(fn);
	return () => listeners.delete(fn);
}
