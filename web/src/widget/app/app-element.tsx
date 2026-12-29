import { render } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import { APP, GAME, outlined, PLUGIN, TOOLBOX } from "#common/shapes.ts";
import { parseAppLink } from "#widget/shared/app-link.ts";
import appCss from "./app.css?inline";
import { type AppHost, getHost, type ResolvedAppInfo, subscribeHost } from "./app-host.ts";

export const APP_TAG = "mofubot-app";

const FALLBACK_ICONS = {
	app: outlined(APP),
	game: outlined(GAME),
	plugin: outlined(PLUGIN),
	toolbox: outlined(TOOLBOX),
};

const AUDIENCE_LABEL: Record<string, string> = {
	room: "群聊应用",
	site: "站内应用",
	user: "个人应用",
};

function fallbackIcon(icon: string, type: string): keyof typeof FALLBACK_ICONS {
	if (icon in FALLBACK_ICONS) return icon as keyof typeof FALLBACK_ICONS;
	if (type === "game") return "game";
	if (type === "tool") return "toolbox";
	return "app";
}

interface AppElementProps {
	path: string;
	title: string;
	summary: string;
	icon: string;
	type: string;
	action: string;
	mode: "entry" | "inline";
	theme: "light" | "dark";
	revision: number;
	host: AppHost | null;
}

const infoCache = new WeakMap<AppHost, Map<string, Promise<ResolvedAppInfo | null>>>();

function loadInfo(host: AppHost, revision: number, path: string) {
	let cache = infoCache.get(host);
	if (!cache) {
		cache = new Map();
		infoCache.set(host, cache);
	}
	const key = `${revision}:${path}`;
	let pending = cache.get(key);
	if (!pending) {
		const hostCache = cache;
		pending = host
			.appInfo(path)
			.then((info) => {
				if (!info) hostCache.delete(key);
				return info;
			})
			.catch(() => {
				hostCache.delete(key);
				return null;
			});
		hostCache.set(key, pending);
	}
	return pending;
}

function AppEntryView({ path, title, summary, icon, type, action, revision, host }: AppElementProps) {
	const [info, setInfo] = useState<ResolvedAppInfo | null>(null);
	const [opening, setOpening] = useState(false);

	useEffect(() => {
		setInfo(null);
		if (!host || !path) return;
		let alive = true;
		void loadInfo(host, revision, path).then((data) => {
			if (alive) setInfo(data);
		});
		return () => {
			alive = false;
		};
	}, [host, revision, path]);

	const resolvedTitle = title || info?.title || info?.name || "";
	const displayTitle = resolvedTitle || "互动应用";
	const displaySummary = summary || info?.description || "";
	const audience = info?.audience ? AUDIENCE_LABEL[info.audience] : "";
	const iconUrl = !icon && info?.iconUrl ? info.iconUrl : "";

	const launch = async () => {
		if (!path) return;
		if (!host) {
			location.hash = `mofubot-app=${encodeURIComponent(path)}`;
			return;
		}
		setOpening(true);
		try {
			await host.openApp(path, resolvedTitle ? { title: resolvedTitle } : undefined);
		} finally {
			setOpening(false);
		}
	};

	return (
		<section class="entry">
			<div class="entry-head">
				<div class="entry-icon" aria-hidden="true">
					{iconUrl ? (
						<img src={iconUrl} alt="" />
					) : (
						<svg viewBox="-5 -5 74 74" dangerouslySetInnerHTML={{ __html: FALLBACK_ICONS[fallbackIcon(icon, type)] }} />
					)}
				</div>
				<div class="entry-meta">
					<div class="entry-row">
						<h4 class="entry-title">{displayTitle}</h4>
						{audience && <span class="entry-tag">{audience}</span>}
					</div>
					{displaySummary && <p class="entry-summary">{displaySummary}</p>}
				</div>
			</div>
			<button type="button" class="entry-btn" disabled={!path || opening} onClick={launch}>
				{opening ? <span class="spinner" /> : action || "打开应用"}
			</button>
		</section>
	);
}

function AppInlineView({ path, title, theme, revision, host }: AppElementProps) {
	const frameRef = useRef<HTMLIFrameElement>(null);
	const themeRef = useRef(theme);
	themeRef.current = theme;
	const [url, setUrl] = useState("");
	const [ready, setReady] = useState(false);
	const [error, setError] = useState("");
	const [turn, setTurn] = useState(0);

	const pushTheme = (targetUrl: string) => {
		if (!targetUrl || !frameRef.current?.contentWindow) return;
		try {
			const portalOrigin = new URL(targetUrl, location.href).origin;
			frameRef.current.contentWindow.postMessage({ type: "mofubot:portal:theme", theme: themeRef.current }, portalOrigin);
		} catch {
			// 忽略尚未就绪的跨源帧
		}
	};

	useEffect(() => {
		void [turn, revision];
		setReady(false);
		setError("");
		setUrl("");
		if (!host || !path) return;
		let alive = true;
		(async () => {
			try {
				if (!(await host.signedIn())) {
					if (alive) setError("登录网站后即可使用这个应用。");
					return;
				}
				const next = await host.appUrl(path, { embed: true });
				if (alive) setUrl(next);
			} catch (err) {
				if (alive) setError(err instanceof Error ? err.message : "暂时打不开这个应用");
			}
		})();
		return () => {
			alive = false;
		};
	}, [host, path, revision, turn]);

	useEffect(() => {
		if (!url) return;
		const portalOrigin = new URL(url, location.href).origin;
		const onMessage = (e: MessageEvent) => {
			if (e.source !== frameRef.current?.contentWindow || e.origin !== portalOrigin) return;
			const data = e.data;
			if (data && typeof data === "object" && (data.type === "mofubot:portal:ready" || data.method === "ready")) {
				setReady(true);
				pushTheme(url);
			}
		};
		addEventListener("message", onMessage);
		const fallback = setTimeout(() => setReady(true), 1200);
		return () => {
			removeEventListener("message", onMessage);
			clearTimeout(fallback);
		};
	}, [url]);

	useEffect(() => {
		pushTheme(url);
	}, [theme, url]);

	return (
		<div class="inline-frame">
			<div class="stage">
				{!path ? (
					<div class="overlay" role="alert">
						<p>应用地址无效。</p>
					</div>
				) : !host ? (
					<div class="overlay" role="status">
						<span class="spinner" />
						<p>正在连接 MofuBot...</p>
					</div>
				) : error ? (
					<div class="overlay" role="alert">
						<p>{error}</p>
						<button type="button" class="primary" onClick={() => setTurn((n) => n + 1)}>
							重试
						</button>
					</div>
				) : (
					<>
						{!ready && (
							<div class="overlay" role="status" aria-label="加载中">
								<span class="spinner" />
								<p>应用加载中...</p>
							</div>
						)}
						{url && (
							<iframe
								key={`${revision}:${turn}`}
								ref={frameRef}
								src={url}
								title={title || "互动应用"}
								style={{ opacity: ready ? 1 : 0 }}
								onLoad={() => {
									setReady(true);
									pushTheme(url);
								}}
								allow="clipboard-write; fullscreen"
							/>
						)}
					</>
				)}
			</div>
		</div>
	);
}

/**
 * 可选的内置应用标签 `<mofubot-app path="/plugin/ui[~room]">`。
 * 默认渲染内置应用入口，点击呼出 MofuBot 统一弹出层；设置 `mode="inline"` 时直接在原地展开运行。
 * 宿主站点也可以不使用它，自行绘制界面后调用 `window.MofuBot.openApp(path)`。
 */
export class MofuBotAppElement extends HTMLElement {
	static readonly observedAttributes = ["path", "title", "summary", "icon", "type", "action", "mode", "theme"];

	private readonly mount = document.createElement("div");
	private unsubscribe?: () => void;

	constructor() {
		super();
		const root = this.attachShadow({ mode: "open" });
		const style = document.createElement("style");
		style.textContent = appCss;
		root.append(style, this.mount);
	}

	connectedCallback() {
		this.classList.add("mofubot-app-host");
		this.unsubscribe = subscribeHost(() => this.draw());
		this.draw();
	}

	disconnectedCallback() {
		this.unsubscribe?.();
		this.unsubscribe = undefined;
		render(null, this.mount);
	}

	attributeChangedCallback() {
		if (!this.isConnected) return;
		this.draw();
	}

	private resolveTheme(host: AppHost | null): "light" | "dark" {
		const attr = this.getAttribute("theme");
		if (attr === "light" || attr === "dark") return attr;
		if (host) return host.theme();
		return matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
	}

	private draw() {
		const host = getHost();
		const theme = this.resolveTheme(host);
		this.dataset.theme = theme;
		const rawPath = this.getAttribute("path") ?? "";
		const path = parseAppLink(rawPath) ?? "";
		const props: AppElementProps = {
			path,
			title: this.getAttribute("title") ?? "",
			summary: this.getAttribute("summary") ?? "",
			icon: this.getAttribute("icon") ?? "",
			type: this.getAttribute("type") ?? "",
			action: this.getAttribute("action") ?? "",
			mode: this.getAttribute("mode") === "inline" ? "inline" : "entry",
			theme,
			revision: host?.revision() ?? 0,
			host,
		};
		render(props.mode === "inline" ? <AppInlineView {...props} /> : <AppEntryView {...props} />, this.mount);
	}
}
