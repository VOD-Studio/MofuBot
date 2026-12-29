import { useCallback, useEffect, useRef, useState } from "react";
import { served } from "../i18n/i18n.ts";
import { cn } from "../lib/utils.ts";
import { type Host, newKey, Refused } from "../tree/host.ts";
import { follow, keyOf } from "../tree/route.ts";
import { away } from "../tree/screen.ts";
import { Broken } from "../tree/state.tsx";
import type { Route } from "../tree/types.ts";
import { Loading } from "../ui/display.tsx";
import { ask, toast } from "../ui/feedback.tsx";
import { HELLO, type Message, type State, serve, WELCOME } from "./bridge.ts";

/** MofuBot 在浏览器里的地址。后台和应用都在它下面一层 */
const base = () => new URL("..", location.href.replace(/[?#].*$/, "")).href;
const DARK = "(prefers-color-scheme: dark)";
const HEIGHTS = { least: 160, most: 4000 };

interface Props {
	host: Host;
	plugin: string;
	ui: string;
	lang: string;
	title: string;
	route: Route;
	go: (route: Route, replace: boolean) => void;
	/** 界面所在的地方，例如哪个机器人 */
	context?: Record<string, string>;
	/** 占满外面给的高度，否则跟着内容走 */
	fill?: boolean;
	/** 左上角留给外面的地方 */
	lead?: State["lead"];
	className?: string;
}

const NONE = { width: 0, height: 0 };

/**
 * 插件的独立前端。它在隔离的框里，读不到这个页面、登录凭据和存储，只能经过端口用 bridge.ts 里的几个方法。
 * 网页是谁都可能写的，谁在看由服务端按登录的人判断
 */
export function Frame({ host, plugin, ui, lang, title, route, go, context, fill, lead = NONE, className }: Props) {
	const [src, setSrc] = useState<string>();
	const [failure, setFailure] = useState<Error>();
	const [ready, setReady] = useState(false);
	const [height, setHeight] = useState(480);
	const frame = useRef<HTMLIFrameElement>(null);
	const send = useRef<(message: Message) => void>(undefined);
	const instance = useRef<string>(undefined);
	const isDark = () => {
		const scheme = document.documentElement.style.colorScheme;
		if (scheme === "dark") return true;
		if (scheme === "light") return false;
		return matchMedia(DARK).matches;
	};
	const state = (): State => ({ lang, dark: isDark(), route, lead });
	const now = useRef({ state, route, go, context });
	now.current = { state, route, go, context };
	const fallbackTimer = useRef<number | undefined>(undefined);
	const loadTimer = useRef<number | undefined>(undefined);

	const open = useCallback(
		async (signal: AbortSignal) => {
			const out = await host.open(
				plugin,
				ui,
				{ lang, route: now.current.route, context: now.current.context, base: base() },
				signal,
			);
			if (!out.app) throw new Error("这个界面不是独立前端");
			instance.current = out.instance;
			return out;
		},
		[host, plugin, ui, lang],
	);
	/** 很久没动，服务端已经收起来了，重新打开后再试一次 */
	const again = useCallback(
		async <T,>(run: (instance: string) => Promise<T>) => {
			if (instance.current)
				try {
					return await run(instance.current);
				} catch (error) {
					if (!(error instanceof Refused && error.code === "not_found")) throw error;
				}
			return run((await open(AbortSignal.timeout(30_000))).instance);
		},
		[open],
	);

	const [turn, setTurn] = useState(0);
	// turn 变了是重新打开
	useEffect(() => {
		void turn;
		const stop = new AbortController();
		const listen = async () => {
			for (let wait = 1000; !stop.signal.aborted; wait = Math.min(wait * 2, 30_000)) {
				try {
					await again((id) =>
						host.watch(id, stop.signal, (push) => {
							wait = 1000;
							if (push.closed) setFailure(new Error("插件已停用，或者正在更新"));
							if (push.event) send.current?.({ event: push.event, data: push.data });
							if (push.reload) send.current?.({ event: "reload", data: null });
						}),
					);
				} catch (error) {
					if (error instanceof Refused && error.status < 500) return;
				}
				await new Promise((done) => setTimeout(done, wait));
				// 断开的时候可能错过了消息
				if (!stop.signal.aborted) send.current?.({ event: "reload", data: null });
			}
		};
		open(stop.signal).then(
			(out) => {
				setFailure(undefined);
				setSrc(out.app?.src);
				void listen();
			},
			(error) => {
				if (!stop.signal.aborted) setFailure(error instanceof Error ? error : new Error(String(error)));
			},
		);
		return () => {
			stop.abort();
			if (instance.current) host.close(instance.current);
			instance.current = undefined;
			setSrc(undefined);
			setReady(false);
		};
	}, [host, open, again, turn]);

	useEffect(() => {
		let port: MessagePort | undefined;
		const greet = (e: MessageEvent) => {
			// 框里的来源是空的，只能认窗口
			if (!frame.current || e.source !== frame.current.contentWindow || e.data?.type !== HELLO) return;
			port?.close();
			const channel = new MessageChannel();
			port = channel.port1;
			send.current = serve(port, {
				call: (method, params) => {
					const key = newKey();
					return again((id) => host.call(id, { lang, method, params, key }));
				},
				go: (to, replace) => {
					const next = follow(to);
					if (keyOf(next) !== keyOf(now.current.route)) now.current.go(next, replace);
				},
				open: away,
				upload: (file) => again((id) => host.upload(id, file)),
				toast: (text, danger) => toast(text, danger),
				ask: ({ danger, ...question }) => ask(question, danger),
				resize: (to) => setHeight(Math.min(HEIGHTS.most, Math.max(HEIGHTS.least, Math.ceil(to)))),
				ready: () => setReady(true),
			});
			frame.current.contentWindow?.postMessage({ type: WELCOME, state: now.current.state() }, "*", [channel.port2]);
			// 兜底延时：旧插件没有调用 host.ready() 时也能平滑展示
			clearTimeout(fallbackTimer.current);
			fallbackTimer.current = window.setTimeout(() => setReady(true), 250);
		};
		addEventListener("message", greet);
		return () => {
			removeEventListener("message", greet);
			clearTimeout(fallbackTimer.current);
			port?.close();
			send.current = undefined;
		};
	}, [host, again, lang]);

	useEffect(() => {
		return () => {
			clearTimeout(fallbackTimer.current);
			clearTimeout(loadTimer.current);
		};
	}, [src, turn]);

	const where = keyOf(route);
	useEffect(() => {
		void [where, lang, lead.width, lead.height];
		send.current?.({ state: now.current.state() });
	}, [where, lang, lead.width, lead.height]);
	useEffect(() => {
		const media = matchMedia(DARK);
		const changed = () => send.current?.({ state: now.current.state() });
		media.addEventListener("change", changed);
		addEventListener("mofubot:theme", changed);
		return () => {
			media.removeEventListener("change", changed);
			removeEventListener("mofubot:theme", changed);
		};
	}, []);

	return (
		<div
			className={cn("relative flex min-w-0 flex-col", fill && "min-h-0 grow basis-0", className)}
			style={fill ? undefined : { height }}
		>
			{failure ? (
				<div style={{ paddingTop: lead.height }}>
					<Broken
						title="没有打开"
						text={served(failure.message)}
						onRetry={() => {
							setFailure(undefined);
							setTurn((n) => n + 1);
						}}
					/>
				</div>
			) : (
				<div
					aria-hidden={ready}
					className={cn(
						"absolute inset-0 p-4 transition-opacity duration-300",
						ready ? "pointer-events-none opacity-0" : "opacity-100",
					)}
					style={{ paddingTop: lead.height + 16 }}
				>
					<Loading rows={3} />
				</div>
			)}
			{src && !failure && (
				<iframe
					ref={frame}
					src={src}
					title={title}
					sandbox="allow-scripts allow-forms allow-downloads"
					referrerPolicy="no-referrer"
					// 没有接通也显示出来，里面可能写着原因
					onLoad={() => {
						clearTimeout(loadTimer.current);
						loadTimer.current = window.setTimeout(() => setReady(true), 1500);
					}}
					className={cn("size-full grow border-0 transition-opacity duration-300", !ready && "opacity-0")}
				/>
			)}
		</div>
	);
}
