import { render } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import { APP, CLOSE, EXTERNAL, GAME, outlined, PLUGIN, TOOLBOX } from "#common/shapes.ts";
import appCss from "./app.css?inline";
import type { AppHost, OpenAppOptions } from "./app-host.ts";

const SHEET_ICONS = {
	app: outlined(APP),
	close: outlined(CLOSE),
	external: outlined(EXTERNAL),
	game: outlined(GAME),
	plugin: outlined(PLUGIN),
	toolbox: outlined(TOOLBOX),
};

const SheetIcon = ({ name }: { name: keyof typeof SHEET_ICONS }) => (
	<svg viewBox="-5 -5 74 74" aria-hidden="true" dangerouslySetInnerHTML={{ __html: SHEET_ICONS[name] }} />
);

interface SheetSession {
	id: number;
	path: string;
	title: string;
	iconUrl?: string;
	url?: string;
	error?: string;
	needsLogin?: boolean;
}

function SheetView({
	session,
	theme,
	onClose,
	onOpenTab,
	onRetry,
}: {
	session: SheetSession | null;
	theme: "light" | "dark";
	onClose: () => void;
	onOpenTab: () => void;
	onRetry: () => void;
}) {
	const dialogRef = useRef<HTMLDialogElement>(null);
	const frameRef = useRef<HTMLIFrameElement>(null);
	const themeRef = useRef(theme);
	themeRef.current = theme;
	const onCloseRef = useRef(onClose);
	onCloseRef.current = onClose;
	const [ready, setReady] = useState(false);
	const [liveTitle, setLiveTitle] = useState("");

	const pushTheme = (url?: string) => {
		if (!url || !frameRef.current?.contentWindow) return;
		try {
			const portalOrigin = new URL(url, location.href).origin;
			frameRef.current.contentWindow.postMessage({ type: "mofubot:portal:theme", theme: themeRef.current }, portalOrigin);
		} catch {
			// 忽略尚未就绪的跨源帧
		}
	};

	useEffect(() => {
		const dialog = dialogRef.current;
		if (!dialog) return;
		if (session) {
			if (!dialog.open) dialog.showModal();
		} else if (dialog.open) {
			dialog.close();
		}
	}, [session]);

	useEffect(() => {
		setReady(false);
		setLiveTitle("");
		if (!session?.url) return;
		const url = session.url;
		const portalOrigin = new URL(url, location.href).origin;
		const onMessage = (e: MessageEvent) => {
			if (e.source !== frameRef.current?.contentWindow || e.origin !== portalOrigin) return;
			const data = e.data;
			if (!data || typeof data !== "object") return;
			if (data.type === "mofubot:portal:ready" || data.method === "ready" || data.type === "ready") {
				setReady(true);
				pushTheme(url);
			} else if (data.type === "mofubot:portal:title" && typeof data.title === "string" && data.title.trim()) {
				setLiveTitle(data.title.trim());
			} else if (data.type === "mofubot:portal:close") {
				onCloseRef.current();
			}
		};
		addEventListener("message", onMessage);
		const fallback = setTimeout(() => setReady(true), 1200);
		return () => {
			removeEventListener("message", onMessage);
			clearTimeout(fallback);
		};
	}, [session?.id, session?.url]);

	useEffect(() => {
		pushTheme(session?.url);
	}, [theme, session?.url]);

	const title = liveTitle || session?.title || "应用";

	return (
		// biome-ignore lint/a11y/useKeyWithClickEvents: native <dialog> handles Escape via onCancel
		<dialog
			ref={dialogRef}
			class="sheet"
			aria-label={title}
			onCancel={(e) => {
				e.preventDefault();
				onClose();
			}}
			onClick={(e) => {
				if (e.target === dialogRef.current) onClose();
			}}
		>
			{session && (
				<>
					<header class="sheet-bar">
						<span class="sheet-icon" aria-hidden="true">
							{session.iconUrl ? <img src={session.iconUrl} alt="" /> : <SheetIcon name="app" />}
						</span>
						<h2 class="sheet-title">{title}</h2>
						{!session.needsLogin && (
							<button type="button" class="sheet-btn" aria-label="在新标签打开" title="在新标签打开" onClick={onOpenTab}>
								<SheetIcon name="external" />
							</button>
						)}
						<button type="button" class="sheet-btn" aria-label="关闭" title="关闭" onClick={onClose}>
							<SheetIcon name="close" />
						</button>
					</header>
					<div class="stage">
						{session.error ? (
							<div class="overlay" role="alert">
								<p>{session.error}</p>
								{!session.needsLogin && (
									<button type="button" class="primary" onClick={onRetry}>
										重试
									</button>
								)}
							</div>
						) : (
							<>
								{!ready && (
									<div class="overlay" role="status" aria-label="加载中">
										<span class="spinner" />
										<p>应用加载中...</p>
									</div>
								)}
								{session.url && (
									<iframe
										key={session.id}
										ref={frameRef}
										src={session.url}
										title={title}
										style={{ opacity: ready ? 1 : 0 }}
										onLoad={() => {
											setReady(true);
											pushTheme(session.url);
										}}
										allow="clipboard-write; fullscreen"
									/>
								)}
							</>
						)}
					</div>
				</>
			)}
		</dialog>
	);
}

/** 挂载在 document.body 顶层的统一 Mini-App 弹层宿主，独立于 <mofubot-widget> 可见性 */
export class AppSheetController {
	private readonly host: AppHost;
	private root?: HTMLDivElement;
	private mount?: HTMLDivElement;
	private session: SheetSession | null = null;
	private seq = 0;

	constructor(host: AppHost) {
		this.host = host;
	}

	async open(path: string, options?: OpenAppOptions) {
		if (options?.newTab) {
			// 在同步用户手势内先打开空白标签，避免 await 之后被浏览器弹窗拦截
			const tab = window.open("", "_blank");
			if (tab) tab.opener = null;
			try {
				const signedIn = await this.host.signedIn();
				if (!signedIn) {
					tab?.close();
					this.host.remember(path);
					await this.open(path, { title: options.title });
					return;
				}
				const url = await this.host.appUrl(path, { embed: false });
				if (tab) tab.location.href = url;
				else location.href = url;
			} catch (error) {
				tab?.close();
				throw error;
			}
			return;
		}
		const id = ++this.seq;
		this.ensureMount();
		this.session = { id, path, title: options?.title || "应用" };
		this.draw();

		// 并行拉取应用元信息以补全图标与标题，不阻塞打开
		void this.host
			.appInfo(path)
			.catch(() => null)
			.then((info) => {
				if (!info || this.session?.id !== id) return;
				this.session = {
					...this.session,
					title: options?.title || info.title || info.name || this.session.title,
					iconUrl: info.iconUrl,
				};
				this.draw();
			});

		try {
			const signedIn = await this.host.signedIn();
			if (this.session?.id !== id) return;
			if (!signedIn) {
				this.host.remember(path);
				this.session = {
					...this.session,
					needsLogin: true,
					error: "登录网站后即可打开这个应用。",
				};
				this.draw();
				return;
			}
			const url = await this.host.appUrl(path, { embed: true });
			if (this.session?.id !== id) return;
			this.session = { ...this.session, url };
			this.draw();
		} catch (error) {
			if (this.session?.id !== id) return;
			const message = error instanceof Error ? error.message : "暂时打不开这个应用";
			this.session = { ...this.session, error: message };
			this.draw();
		}
	}

	close() {
		this.seq++;
		this.session = null;
		this.draw();
	}

	syncTheme() {
		if (!this.root) return;
		this.root.dataset.theme = this.host.theme();
		this.draw();
	}

	dispose() {
		this.seq++;
		this.session = null;
		if (this.mount) render(null, this.mount);
		this.root?.remove();
		this.root = undefined;
		this.mount = undefined;
	}

	private ensureMount() {
		if (this.root) {
			this.root.dataset.theme = this.host.theme();
			return;
		}
		const hostEl = document.createElement("div");
		hostEl.dataset.mofubotSheet = "";
		hostEl.dataset.theme = this.host.theme();
		const shadow = hostEl.attachShadow({ mode: "open" });
		const style = document.createElement("style");
		style.textContent = appCss;
		const mount = document.createElement("div");
		shadow.append(style, mount);
		document.body.append(hostEl);
		this.root = hostEl;
		this.mount = mount;
	}

	private draw() {
		if (!this.mount) return;
		const current = this.session;
		render(
			<SheetView
				session={current}
				theme={this.host.theme()}
				onClose={() => this.close()}
				onOpenTab={() => {
					if (!current) return;
					void this.open(current.path, { newTab: true, title: current.title }).catch((error) => {
						if (this.session?.id !== current.id) return;
						const message = error instanceof Error ? error.message : "暂时打不开这个应用";
						this.session = { ...this.session, error: message };
						this.draw();
					});
				}}
				onRetry={() => {
					if (current) void this.open(current.path, { title: current.title });
				}}
			/>,
			this.mount,
		);
	}
}
