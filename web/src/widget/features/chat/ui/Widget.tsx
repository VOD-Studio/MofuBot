import type { ComponentChildren } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { Avatar } from "#common/Avatar.tsx";
import { when } from "#common/format.ts";
import { Markdown } from "#common/Markdown.tsx";
import {
	ADD,
	APP,
	BACK,
	CLOCK,
	CLOSE,
	COPY,
	DOC,
	EXTERNAL,
	GAME,
	HEART,
	MORE,
	outlined,
	PICTURE,
	PLUGIN,
	SEND,
	TOOLBOX,
	TRASH,
} from "#common/shapes.ts";
import type { Attachment, CardData, Command, Config, Conversation, Entry, Memories, UploadFile } from "../api/client.ts";
import { formatSize, readFile } from "../lib/file.ts";
import { shrink } from "../lib/picture.ts";
import { type ActiveApp, type Chat, type Message, type PendingConfirmation, unanswered } from "../model/chat.ts";
import { Sealed } from "./Sealed.tsx";
import { Process, SourceStack } from "./Steps.tsx";

const ICONS = {
	add: outlined(ADD),
	app: outlined(APP),
	back: outlined(BACK),
	clock: outlined(CLOCK),
	close: outlined(CLOSE),
	copy: outlined(COPY),
	doc: outlined(DOC),
	external: outlined(EXTERNAL),
	game: outlined(GAME),
	heart: outlined(HEART),
	more: outlined(MORE),
	picture: outlined(PICTURE),
	plugin: outlined(PLUGIN),
	send: outlined(SEND),
	toolbox: outlined(TOOLBOX),
	trash: outlined(TRASH),
};
const Icon = ({ name }: { name: keyof typeof ICONS }) => (
	<svg class="ico" viewBox="-5 -5 74 74" aria-hidden="true" dangerouslySetInnerHTML={{ __html: ICONS[name] }} />
);
const Dots = () => (
	<span class="dots" aria-hidden="true">
		<i />
		<i />
		<i />
	</span>
);

export interface WidgetProps {
	config: Config;
	chat: Chat;
	open: boolean;
	/** 嵌在页面里：一直展开，不能关闭，也不抢焦点 */
	inline: boolean;
	launcher: boolean;
	setOpen: (open: boolean) => void;
	navigate?: (url: string) => boolean | undefined;
	/** 想打开应用却没有登录 */
	locked?: boolean;
}

const titleOf = (entry: Entry) => entry.locales?.zh ?? entry.title;

type Guard = (action: Promise<unknown>) => void;

function ConfirmCard({ value, chat }: { value: PendingConfirmation; chat: Chat }) {
	const [answer, setAnswer] = useState<boolean>();
	const sending = value.state === "sending";
	const decide = (approve: boolean) => {
		setAnswer(approve);
		void chat.decide(value.id, approve);
	};
	return (
		<section class={`confirm ${value.danger ? "danger" : ""}`} aria-label={value.title}>
			<span class="tape" aria-hidden="true" />
			<h3>{value.title}</h3>
			{value.summary && <p>{value.summary}</p>}
			{value.details && value.details.length > 0 && (
				<dl>{value.details.map((d) => [<dt key={`${d.label}-t`}>{d.label}</dt>, <dd key={`${d.label}-d`}>{d.value}</dd>])}</dl>
			)}
			{value.error && (
				<p class="error-text" role="alert">
					{value.error}
				</p>
			)}
			<div class="buttons">
				<button type="button" class="button main" disabled={sending} onClick={() => decide(true)}>
					{sending && answer ? <span class="spinner" /> : "确认"}
				</button>
				<button type="button" class="button" disabled={sending} onClick={() => decide(false)}>
					{sending && answer === false ? <span class="spinner" /> : "取消"}
				</button>
			</div>
		</section>
	);
}

function cardIcon(card: CardData): keyof typeof ICONS {
	if (card.icon && card.icon in ICONS) return card.icon as keyof typeof ICONS;
	if (card.type === "game") return "game";
	if (card.type === "tool") return "toolbox";
	return "app";
}

/** 聊天流中可交互的应用或游戏卡片 */
function AppCard({ card, chat }: { card: CardData; chat: Chat }) {
	const [opening, setOpening] = useState(false);
	const appPath = card.path || (card.type === "app" ? `/${card.id}` : "");
	const click = async () => {
		if (!appPath) return;
		setOpening(true);
		try {
			await chat.openApp(appPath, { title: card.title });
		} finally {
			setOpening(false);
		}
	};
	return (
		<section class="app-card">
			<div class="head">
				<div class="icon-box" aria-hidden="true">
					<Icon name={cardIcon(card)} />
				</div>
				<div class="info">
					<h4>{card.title || "互动应用"}</h4>
					{card.summary && <p>{card.summary}</p>}
				</div>
			</div>
			{appPath && (
				<button type="button" class="btn" disabled={opening} onClick={click}>
					{opening ? <span class="spinner" /> : card.action || "进入应用"}
				</button>
			)}
		</section>
	);
}

/** 在窗口内部内嵌展示 Mini-App / 游戏微应用 */
function AppPane({ app }: { app: ActiveApp }) {
	const [ready, setReady] = useState(false);
	const frameRef = useRef<HTMLIFrameElement>(null);

	useEffect(() => {
		setReady(false);
		const appOrigin = new URL(app.url, location.href).origin;
		const onMessage = (e: MessageEvent) => {
			if (e.source === frameRef.current?.contentWindow && e.origin === appOrigin) {
				const data = e.data;
				if (
					data &&
					typeof data === "object" &&
					(data.type === "mofubot:portal:ready" || data.method === "ready" || data.type === "ready")
				) {
					setReady(true);
				}
			}
		};
		window.addEventListener("message", onMessage);
		const timer = setTimeout(() => setReady(true), 250);
		return () => {
			window.removeEventListener("message", onMessage);
			clearTimeout(timer);
		};
	}, [app.url]);

	return (
		<div class="app-pane">
			{!ready && (
				<div class="app-skeleton" role="status" aria-label="加载中">
					<span class="spinner" />
					<p class="status">应用加载中...</p>
				</div>
			)}
			<iframe
				ref={frameRef}
				src={app.url}
				title={app.title || "应用"}
				style={{ opacity: ready ? 1 : 0 }}
				onLoad={() => setReady(true)}
				allow="clipboard-write; fullscreen"
			/>
		</div>
	);
}

/** 对话里的图片要带身份读取。刚发出的还是 data URL，浏览器不允许直接打开，只显示 */
function Picture({ path, alt, chat }: { path: string; alt: string; chat: Chat }) {
	const local = path.startsWith("data:");
	const [url, setUrl] = useState("");
	const [failed, setFailed] = useState(false);
	useEffect(() => {
		if (local) return;
		let made = "";
		let gone = false;
		chat.picture(path).then(
			(blob) => {
				if (gone) return;
				made = URL.createObjectURL(blob);
				setUrl(made);
			},
			() => !gone && setFailed(true),
		);
		return () => {
			gone = true;
			if (made) URL.revokeObjectURL(made);
		};
	}, [path, local, chat]);
	if (local)
		return (
			<span class="picture">
				<img part="picture" src={path} alt={alt} />
			</span>
		);
	if (!url)
		return (
			<span class="picture waiting" part="picture" role="status">
				{failed ? "图片打不开" : <span class="spinner" />}
				{!failed && <span class="sr">正在读取图片</span>}
			</span>
		);
	return (
		<a class="picture" href={url} target="_blank" rel="noopener noreferrer">
			<img part="picture" src={url} alt={alt} />
		</a>
	);
}

/** 对话里的文件附件。服务端保存过的带身份下载，刚发出时仅显示名称与大小 */
function FileCard({ file, chat, onError }: { file: Attachment; chat: Chat; onError: (msg: string) => void }) {
	const [busy, setBusy] = useState(false);
	const download = () => {
		if (!file.path || busy) return;
		setBusy(true);
		chat
			.file(file.path)
			.then((blob) => {
				const url = URL.createObjectURL(blob);
				const a = document.createElement("a");
				a.href = url;
				a.download = file.name || "file";
				a.click();
				setTimeout(() => URL.revokeObjectURL(url), 10_000);
			})
			.catch((error) => onError(error instanceof Error ? error.message : "下载文件失败"))
			.finally(() => setBusy(false));
	};
	const body = (
		<>
			<span class="file-icon" aria-hidden="true">
				{busy ? <span class="spinner" /> : <Icon name="doc" />}
			</span>
			<span class="file-meta">
				<b>{file.name}</b>
				{file.size > 0 && <small>{formatSize(file.size)}</small>}
			</span>
		</>
	);
	if (!file.path)
		return (
			<span class="file-card" part="file">
				{body}
			</span>
		);
	return (
		<button type="button" class="file-card" part="file" disabled={busy} aria-label={`下载 ${file.name}`} onClick={download}>
			{body}
		</button>
	);
}

/** 点开一句话出现的菜单：复制，和插件放进来的操作 */
function Options({
	message,
	chat,
	run,
	close,
}: {
	message: Message;
	chat: Chat;
	run: (entry: Entry) => void;
	close: () => void;
}) {
	const box = useRef<HTMLDivElement>(null);
	useEffect(() => {
		box.current?.scrollIntoView({ block: "nearest" });
		box.current?.querySelector("button")?.focus({ preventScroll: true });
	}, []);
	const items = message.id ? chat.state.plugins.filter((p) => p.at === "message.menu") : [];
	return (
		<div ref={box} class="options" part="menu">
			<button
				type="button"
				onClick={() => {
					void navigator.clipboard?.writeText(message.text);
					close();
				}}
			>
				<Icon name="copy" />
				复制
			</button>
			{items.map((entry) => (
				<button
					key={`${entry.plugin}/${entry.id}`}
					type="button"
					onClick={() => {
						close();
						run(entry);
					}}
				>
					<img src={chat.icon(entry.icon)} alt="" />
					{titleOf(entry)}
				</button>
			))}
		</div>
	);
}

function MessageView({
	message,
	live,
	chat,
	onLink,
	onError,
	picked,
	pick,
	run,
}: {
	message: Message;
	live: boolean;
	chat: Chat;
	onLink: (e: MouseEvent, href: string) => void;
	onError: (msg: string) => void;
	/** 菜单开着 */
	picked: boolean;
	pick: (open: boolean) => void;
	run: (entry: Entry) => void;
}) {
	const opener = useRef<HTMLButtonElement>(null);
	const { sources, pictures, files, sticker, sticker_credit: credit } = message.extra;
	if (message.role === "user")
		return (
			<div class="mine">
				{pictures && pictures.length > 0 && (
					<div class="shots">
						{pictures.map((path) => (
							<Picture key={path} path={path} alt="我发的图片" chat={chat} />
						))}
					</div>
				)}
				{files && files.length > 0 && (
					<div class="file-list">
						{files.map((f, i) => (
							<FileCard key={f.path || `${f.name}-${i}`} file={f} chat={chat} onError={onError} />
						))}
					</div>
				)}
				{message.text && (
					<div class="bubble user" part="bubble bubble-user">
						{message.text}
					</div>
				)}
			</div>
		);
	const running = message.steps.some((s) => s.status === "running");
	const image = (path: string) => chat.image(path);
	return (
		<div class="assistant">
			{message.steps.length > 0 && <Process steps={message.steps} live={live} image={image} />}
			{message.text && (
				<div class="said">
					{/* biome-ignore lint/a11y/noStaticElementInteractions lint/a11y/useKeyWithClickEvents: 旁边有同样作用的按钮给键盘和读屏用 */}
					<div
						class="bubble"
						part="bubble bubble-bot"
						onClick={(event) => {
							// 点的是链接，或正在选文字时不打扰
							const root = event.currentTarget.getRootNode() as Document;
							const chosen = root.getSelection?.() ?? getSelection();
							if (!live && !(event.target as Element).closest("a") && !chosen?.toString()) pick(!picked);
						}}
					>
						<Markdown text={message.text} onLink={onLink} />
					</div>
					{!live && (
						<button
							ref={opener}
							type="button"
							class="icon opener"
							aria-label="这句话的操作"
							aria-expanded={picked}
							onClick={() => pick(!picked)}
						>
							<Icon name="more" />
						</button>
					)}
					{picked && (
						<Options
							message={message}
							chat={chat}
							run={run}
							close={() => {
								pick(false);
								opener.current?.focus({ preventScroll: true });
							}}
						/>
					)}
				</div>
			)}
			{live && !message.text && !running && (
				<div class="bubble typing" part="bubble bubble-bot" role="status">
					<Dots />
					<span class="sr">正在回答</span>
				</div>
			)}
			{unanswered(message).map((c) => (
				<Sealed key={c.id}>
					<ConfirmCard value={c} chat={chat} />
				</Sealed>
			))}
			{message.extra.card && <AppCard card={message.extra.card} chat={chat} />}
			{pictures?.map((path) => (
				<Picture key={path} path={path} alt="生成的图片" chat={chat} />
			))}
			{files && files.length > 0 && (
				<div class="file-list">
					{files.map((f, i) => (
						<FileCard key={f.path || `${f.name}-${i}`} file={f} chat={chat} onError={onError} />
					))}
				</div>
			)}
			{!live && message.text && <SourceStack steps={message.steps} image={image} />}
			{sources && sources.length > 0 && (
				<nav class="sources" aria-label="引用内容">
					{sources.map((s) => (
						<a key={s.url} part="source" href={s.url} onClick={(event) => onLink(event, s.url)}>
							<Icon name="doc" />
							<span>{s.title}</span>
						</a>
					))}
				</nav>
			)}
			{sticker && <img class="sticker" part="sticker" src={chat.image(sticker)} alt="表情" />}
			{sticker && credit && (
				<a class="credit" href={credit.url} target="_blank" rel="noopener noreferrer">
					表情作者：{credit.title}
				</a>
			)}
			{message.error && (
				<p class="bubble error-text" part="bubble bubble-bot">
					{message.error}
				</p>
			)}
		</div>
	);
}

/** 一页内容。收起时保留原来的内容，滑出去之后再清掉 */
function Pane({ shown, children }: { shown: boolean; children: ComponentChildren }) {
	const kept = useRef<ComponentChildren>(null);
	const [, redraw] = useState(0);
	if (shown) kept.current = children;
	return (
		<div
			class="pane"
			data-shown={shown}
			inert={!shown}
			onTransitionEnd={(event) => {
				if (shown || event.target !== event.currentTarget) return;
				kept.current = null;
				redraw((n) => n + 1);
			}}
		>
			{kept.current}
		</div>
	);
}

function HistoryList({ value, chat, guard }: { value: Conversation[]; chat: Chat; guard: Guard }) {
	if (value.length === 0) return <p class="empty">还没有聊过</p>;
	return (
		<ul class="list">
			{value.map((c) => (
				<li key={c.id} part="list-item">
					<button type="button" class="open" onClick={() => guard(chat.open(c.id))}>
						<span>{c.title || "未命名对话"}</span>
						<small>{when(c.updated_at)}</small>
					</button>
					<button type="button" class="icon" aria-label={`删除“${c.title}”`} onClick={() => guard(chat.remove(c.id))}>
						<Icon name="trash" />
					</button>
				</li>
			))}
		</ul>
	);
}

function MemoryList({ value, chat, guard }: { value: Memories; chat: Chat; guard: Guard }) {
	const [sure, setSure] = useState(false);
	if (!value.available) return <p class="empty">登录后，我会记住你说过的重要的事。你可以在这里查看和删除。</p>;
	return (
		<>
			<button
				type="button"
				class="switch"
				part="list-item"
				role="switch"
				aria-checked={value.enabled}
				onClick={() => guard(chat.setMemories({ enabled: !value.enabled }))}
			>
				记住我说过的重要的事
				<i>
					<b />
				</i>
			</button>
			{value.enabled && value.rooms && (
				<>
					<button
						type="button"
						class="switch"
						part="list-item"
						role="switch"
						aria-checked={value.shared}
						aria-describedby="shared-hint"
						onClick={() => guard(chat.setMemories({ shared: !value.shared }))}
					>
						在聊天室里也记得我
						<i>
							<b />
						</i>
					</button>
					<p class="hint" id="shared-hint">
						打开后，我在聊天室里回你时会想起这里记住的事，群里的人可能看到；在这里也会想起你在聊天室说过的事。
					</p>
				</>
			)}
			<ul class="list">
				{value.memories.map((m) => (
					<li key={m.id} part="list-item">
						<span class="text">{m.content}</span>
						<button type="button" class="icon" aria-label={`忘记“${m.content}”`} onClick={() => guard(chat.forget(m.id))}>
							<Icon name="trash" />
						</button>
					</li>
				))}
			</ul>
			{value.memories.length === 0 ? (
				<p class="hint">{value.enabled ? "还没有记住什么。" : "关掉了，不会再记，也不会用到以前记住的。"}</p>
			) : sure ? (
				<div class="buttons">
					<button
						type="button"
						class="button main bad"
						onClick={() => {
							setSure(false);
							guard(chat.forget());
						}}
					>
						全部忘记
					</button>
					<button type="button" class="button" onClick={() => setSure(false)}>
						先留着
					</button>
				</div>
			) : (
				<button type="button" class="button" onClick={() => setSure(true)}>
					全部忘记…
				</button>
			)}
		</>
	);
}

export function Widget({ config, chat, open, inline, launcher, setOpen, navigate, locked }: WidgetProps) {
	const { state } = chat;
	const side = state.app ? state.app.title || "应用" : state.history ? "聊过的" : state.memories ? "记住的事" : "";
	const { persona, widget } = config;
	const last = state.messages.at(-1);
	const asking = last?.confirmations.some((c) => c.state === "waiting");
	const doing = !state.busy ? config.site : asking ? "等你确认" : last?.text ? "正在说" : "在想怎么说";
	const [draft, setDraft] = useState("");
	const [chosen, setImages] = useState<string[]>([]);
	const [chosenFiles, setFiles] = useState<UploadFile[]>([]);
	const limit = state.signedIn ? config.pictures : 0;
	const fileLimit = state.signedIn ? (config.files ?? 0) : 0;
	const maxFileSize = config.max_file_size ?? 10 << 20;
	const images = chosen.slice(0, limit);
	const pendingFiles = chosenFiles.slice(0, fileLimit);
	const [notice, setNotice] = useState("");
	const [menu, setMenu] = useState(false);
	/** 打开着菜单的那句话 */
	const [picked, setPicked] = useState("");
	const [dock, setDock] = useState(false);
	const docked = state.plugins.filter((p) => p.at !== "message.menu");
	useEffect(() => {
		if (locked) setNotice("登录以后就能打开应用了");
	}, [locked]);
	// 说明结果的话看过就收起来，出错的留着
	const [said, setSaid] = useState("");
	useEffect(() => {
		if (!said) return;
		const timer = setTimeout(() => setSaid(""), 5000);
		return () => clearTimeout(timer);
	}, [said]);
	const [commands, setCommands] = useState<Command[]>([]);
	const typingCommand = /^\/\S*$/.test(draft);
	const matches = typingCommand
		? commands.filter((c) => [c.name, ...(c.aliases ?? [])].some((name) => `/${name}`.startsWith(draft)))
		: [];

	// 登录状态和插件都可能变化，因此每次开始输入命令时重新读取。
	useEffect(() => {
		if (!typingCommand) return;
		chat.loadCommands().then(setCommands, () => setCommands([]));
	}, [typingCommand, chat]);
	const panel = useRef<HTMLElement>(null);
	const scroll = useRef<HTMLDivElement>(null);
	const input = useRef<HTMLTextAreaElement>(null);
	const imagePicker = useRef<HTMLInputElement>(null);
	const filePicker = useRef<HTMLInputElement>(null);
	const attach = useRef<HTMLButtonElement>(null);
	const attachFile = useRef<HTMLButtonElement>(null);
	const button = useRef<HTMLButtonElement>(null);
	const plug = useRef<HTMLButtonElement>(null);
	const more = useRef<HTMLButtonElement>(null);
	const pinned = useRef(true);
	const wasOpen = useRef(false);

	useEffect(() => {
		if (inline) return;
		// 不聚焦输入框：键盘弹出会挡住半个窗口，也会顶动正在打开的窗口
		if (open && !wasOpen.current) panel.current?.focus();
		else if (!open && wasOpen.current) button.current?.focus();
		wasOpen.current = open;
	}, [open, inline]);

	// 只有用户停在底部时才跟随新内容，往上翻看时不打断。
	const follow = () => {
		if (pinned.current && scroll.current) scroll.current.scrollTop = scroll.current.scrollHeight;
	};
	useLayoutEffect(follow, [state.messages, open]);

	const guard: Guard = (action) => {
		setNotice("");
		action.catch((error) => setNotice(error instanceof Error ? error.message : "操作失败"));
	};
	const run = (entry: Entry, message?: number) => {
		setSaid("");
		if (entry.at === "app") {
			guard(chat.openApp(`/${entry.plugin}/${entry.id}`, { title: titleOf(entry) }));
			return;
		}
		guard(
			chat.run(entry, message).then(({ text, open }) => {
				setSaid(text);
				if (open) return chat.openApp(open, { title: titleOf(entry) });
			}),
		);
	};
	const send = (text: string, pictures: string[] = [], docs: UploadFile[] = []) => {
		if (state.busy || (!text.trim() && pictures.length === 0 && docs.length === 0)) return;
		pinned.current = true;
		setDraft("");
		if (pictures.length > 0) setImages([]);
		if (docs.length > 0) setFiles([]);
		guard(chat.send(text, pictures, docs));
	};
	const addImages = (list: File[]) => {
		const room = limit - images.length;
		guard(
			Promise.all(list.slice(0, room).map(shrink)).then((added) => {
				setImages((old) => [...new Set([...old, ...added])].slice(0, limit));
				if (list.length > room) throw new Error(`一次最多发 ${limit} 张图片`);
			}),
		);
	};
	const addFiles = (list: File[]) => {
		const room = fileLimit - pendingFiles.length;
		if (room <= 0) {
			setNotice(`一次最多发 ${fileLimit} 个文件`);
			return;
		}
		guard(
			Promise.all(list.slice(0, room).map((f) => readFile(f, maxFileSize))).then((added) => {
				setFiles((old) => [...old, ...added].slice(0, fileLimit));
				if (list.length > room) throw new Error(`一次最多发 ${fileLimit} 个文件`);
			}),
		);
	};
	/** 粘贴和拖入的内容里有图片或文件时接下来，其余交给浏览器 */
	const take = (event: Event, data: DataTransfer | null) => {
		const all = [...(data?.files ?? [])];
		if (side || all.length === 0) return;
		const imgFiles = limit > 0 ? all.filter((f) => f.type.startsWith("image/")) : [];
		const docFiles = fileLimit > 0 ? all.filter((f) => !(limit > 0 && f.type.startsWith("image/"))) : [];
		if (imgFiles.length === 0 && docFiles.length === 0) return;
		event.preventDefault();
		if (imgFiles.length > 0) addImages(imgFiles);
		if (docFiles.length > 0) addFiles(docFiles);
	};
	const pick = (action: () => void) => () => {
		setMenu(false);
		more.current?.focus();
		action();
	};
	const close = () => {
		setMenu(false);
		setOpen(false);
	};
	const onLink = (event: MouseEvent, href: string) => {
		if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
		try {
			const url = new URL(href, location.href);
			const appHash = new URLSearchParams(url.hash.slice(1)).get("mofubot-app");
			if (appHash) {
				event.preventDefault();
				guard(chat.openApp(appHash));
				return;
			}
		} catch {
			// 忽略无效链接
		}
		if (navigate?.(new URL(href, location.href).href)) event.preventDefault();
	};

	return (
		<>
			{launcher && (
				<button
					ref={button}
					type="button"
					class={`launcher ${widget.position}`}
					part="launcher"
					data-shown={!open}
					inert={open}
					aria-label={state.unread ? `${persona.name}有新的提醒` : `和${persona.name}聊聊`}
					onClick={() => setOpen(true)}
				>
					<Avatar src={persona.avatar} name="" part="avatar" />
					{state.busy ? (
						<span class="speaking">
							<Dots />
						</span>
					) : (
						state.unread && (
							<span class="unread">
								<Icon name="heart" />
							</span>
						)
					)}
				</button>
			)}
			<section
				ref={panel}
				tabIndex={-1}
				class={`panel ${inline ? "inline" : widget.position}`}
				part="window"
				role={inline ? "region" : "dialog"}
				aria-label={persona.name}
				data-shown={open}
				inert={!open}
				onKeyDown={(event) => {
					event.stopPropagation();
					if (event.key !== "Escape") return;
					if (menu) pick(() => undefined)();
					else if (picked) setPicked("");
					else if (dock) {
						setDock(false);
						plug.current?.focus();
					} else if (!inline) close();
				}}
				onDragOver={(event) => {
					if ((limit > 0 || fileLimit > 0) && event.dataTransfer?.types.includes("Files")) event.preventDefault();
				}}
				onDrop={(event) => take(event, event.dataTransfer)}
				onPointerDown={(event) => {
					const on = event.target as Element;
					if (menu && !on.closest(".menu, .more")) setMenu(false);
					if (picked && !on.closest(".said")) setPicked("");
					if (dock && !on.closest(".dock, .plug")) setDock(false);
				}}
			>
				<div class="face" data-busy={state.busy && !asking} data-hidden={Boolean(side)}>
					<Avatar src={persona.avatar} name="" part="avatar" />
				</div>
				<header class={side ? "side" : ""} part="header">
					{side && (
						<button type="button" class="icon" part="icon-button" aria-label="返回对话" onClick={() => chat.closeHistory()}>
							<Icon name="back" />
						</button>
					)}
					<div class="title">
						<h2 part="name">{side || persona.name}</h2>
						<p part="status">
							{state.app ? "运行中 · 点击返回聊天" : state.history ? "点开可以接着聊" : side ? "只有你能看到" : doing}
						</p>
					</div>
					{state.app && (
						<button
							type="button"
							class="icon"
							part="icon-button"
							aria-label="在新标签打开"
							onClick={() => state.app && void chat.openApp(state.app.path, { newTab: true }).catch(() => undefined)}
						>
							<Icon name="external" />
						</button>
					)}
					{!side && (
						<button
							ref={more}
							type="button"
							class="icon more"
							part="icon-button"
							aria-label="更多"
							aria-expanded={menu}
							onClick={() => setMenu(!menu)}
						>
							<Icon name="more" />
						</button>
					)}
					{!inline && (
						<button type="button" class="icon" part="icon-button" aria-label="关闭" onClick={close}>
							<Icon name="close" />
						</button>
					)}
				</header>
				<div class="menu" part="menu" data-shown={menu} inert={!menu}>
					<button type="button" disabled={state.messages.length === 0} onClick={pick(() => chat.reset())}>
						<Icon name="add" />
						新对话
					</button>
					<button type="button" onClick={pick(() => guard(chat.loadHistory()))}>
						<Icon name="clock" />
						聊过的
					</button>
					<button type="button" onClick={pick(() => guard(chat.loadMemories()))}>
						<Icon name="heart" />
						记住的事
					</button>
				</div>
				<div class="body">
					<div class="pane first" data-shown={!side} inert={Boolean(side)}>
						<div
							class="scroll"
							part="messages"
							ref={scroll}
							role="log"
							aria-live="polite"
							aria-busy={state.busy}
							onLoadCapture={follow}
							onScroll={(event) => {
								const el = event.currentTarget;
								pinned.current = el.scrollHeight - el.scrollTop - el.clientHeight < 60;
							}}
						>
							{persona.greeting && (
								<p class="bubble" part="bubble bubble-bot">
									{persona.greeting}
								</p>
							)}
							{state.messages.length === 0 && (persona.suggestions ?? []).length > 0 && (
								<div class="suggestions">
									{(persona.suggestions ?? []).map((s, i) => (
										<button
											key={s}
											type="button"
											part="suggestion"
											style={{ animationDelay: `${120 + i * 70}ms` }}
											onClick={() => send(s)}
										>
											{s}
										</button>
									))}
								</div>
							)}
							{state.messages.map((m, i) => (
								<MessageView
									key={m.key}
									message={m}
									live={state.busy && i === state.messages.length - 1}
									chat={chat}
									onLink={onLink}
									onError={setNotice}
									picked={picked === m.key}
									pick={(open) => setPicked(open ? m.key : "")}
									run={(entry) => run(entry, m.id)}
								/>
							))}
						</div>
						{state.unread && !state.busy && (
							<button type="button" class="notice" part="notice" onClick={() => guard(chat.openUnread())}>
								<Icon name="heart" />
								有新的提醒，点开看看
							</button>
						)}
						{matches.length > 0 && (
							<ul class="commands" part="menu" aria-label="可用的命令">
								{matches.map((c) => (
									<li key={c.name}>
										<button
											type="button"
											onClick={() => {
												setDraft(`/${c.name} `);
												input.current?.focus();
											}}
										>
											<b>/{c.name}</b> {c.description}
											{c.source && <small>{c.source}</small>}
										</button>
									</li>
								))}
							</ul>
						)}
						{said && !side && (
							<p class="notice" part="notice" role="status">
								{said}
							</p>
						)}
						{notice && !side && (
							<p class="notice error-text" part="notice" role="alert">
								{notice}
							</p>
						)}
						{docked.length > 0 && (
							<div class="dock" part="menu" data-shown={dock} inert={!dock}>
								<ul>
									{docked.map((entry) => (
										<li key={`${entry.plugin}/${entry.id}`}>
											<button
												type="button"
												onClick={() => {
													setDock(false);
													run(entry);
												}}
											>
												<img src={chat.icon(entry.icon)} alt="" />
												<span>{titleOf(entry)}</span>
											</button>
										</li>
									))}
								</ul>
							</div>
						)}
						<form
							part="composer"
							data-plug={docked.length > 0}
							onSubmit={(event) => {
								event.preventDefault();
								send(draft, images, pendingFiles);
							}}
						>
							{images.length > 0 && (
								<ul class="attached" aria-label="要发的图片">
									{images.map((src, i) => (
										<li key={src}>
											<button
												type="button"
												aria-label={`去掉第 ${i + 1} 张图片`}
												onClick={() => {
													setImages(images.filter((_, n) => n !== i));
													attach.current?.focus();
												}}
											>
												<img src={src} alt="" />
												<Icon name="close" />
											</button>
										</li>
									))}
								</ul>
							)}
							{pendingFiles.length > 0 && (
								<ul class="attached-files" aria-label="要发的文件">
									{pendingFiles.map((f, i) => (
										<li key={`${f.name}-${i}`} class="file-chip">
											<Icon name="doc" />
											<span class="name">{f.name}</span>
											{f.size !== undefined && f.size > 0 && <small>{formatSize(f.size)}</small>}
											<button
												type="button"
												aria-label={`去掉文件 ${f.name}`}
												onClick={() => {
													setFiles(pendingFiles.filter((_, n) => n !== i));
													attachFile.current?.focus();
												}}
											>
												<Icon name="close" />
											</button>
										</li>
									))}
								</ul>
							)}
							{docked.length > 0 && (
								<button
									ref={plug}
									type="button"
									class="icon plug"
									part="icon-button"
									aria-label="插件"
									aria-expanded={dock}
									onClick={() => {
										if (!dock) void chat.loadPlugins();
										setDock(!dock);
									}}
								>
									<Icon name="plugin" />
								</button>
							)}
							<textarea
								part="input"
								ref={input}
								rows={1}
								value={draft}
								maxLength={config.max_length}
								placeholder="说点什么"
								aria-label="消息"
								onInput={(event) => setDraft(event.currentTarget.value)}
								onKeyDown={(event) => {
									// 输入法选词时的回车不发送。
									if (event.key === "Enter" && !event.shiftKey && !event.isComposing) {
										event.preventDefault();
										send(draft, images, pendingFiles);
									}
								}}
								onPaste={(event) => take(event, event.clipboardData)}
							/>
							{limit > 0 && (
								<>
									<input
										ref={imagePicker}
										type="file"
										accept="image/*"
										multiple
										hidden
										onChange={(event) => {
											addImages([...(event.currentTarget.files ?? [])]);
											// 清空后再选同一张也会触发
											event.currentTarget.value = "";
										}}
									/>
									<button
										ref={attach}
										type="button"
										class="icon"
										part="icon-button"
										aria-label="发图片"
										aria-disabled={images.length >= limit}
										onClick={() => images.length < limit && imagePicker.current?.click()}
									>
										<Icon name="picture" />
									</button>
								</>
							)}
							{fileLimit > 0 && (
								<>
									<input
										ref={filePicker}
										type="file"
										multiple
										hidden
										onChange={(event) => {
											addFiles([...(event.currentTarget.files ?? [])]);
											event.currentTarget.value = "";
										}}
									/>
									<button
										ref={attachFile}
										type="button"
										class="icon"
										part="icon-button"
										aria-label="发文件"
										aria-disabled={pendingFiles.length >= fileLimit}
										onClick={() => pendingFiles.length < fileLimit && filePicker.current?.click()}
									>
										<Icon name="doc" />
									</button>
								</>
							)}
							{state.busy ? (
								<button type="button" class="button main send" part="send" aria-label="停止" onClick={() => guard(chat.stop())}>
									<span class="stop" />
								</button>
							) : (
								<button
									type="submit"
									class="button main send"
									part="send"
									aria-label="发送"
									disabled={!draft.trim() && images.length === 0 && pendingFiles.length === 0}
								>
									<Icon name="send" />
								</button>
							)}
						</form>
					</div>
					<Pane shown={Boolean(side)}>
						{state.app ? (
							<AppPane app={state.app} />
						) : (
							<div class="sheet">
								{notice && (
									<p class="notice error-text" part="notice" role="alert">
										{notice}
									</p>
								)}
								{state.history && <HistoryList value={state.history} chat={chat} guard={guard} />}
								{state.memories && !state.history && <MemoryList value={state.memories} chat={chat} guard={guard} />}
							</div>
						)}
					</Pane>
				</div>
			</section>
		</>
	);
}
