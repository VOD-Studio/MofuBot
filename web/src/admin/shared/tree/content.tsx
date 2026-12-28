import { type CSSProperties, type ReactNode, useEffect, useMemo, useRef, useState } from "react";
import { type Block, type Inline, parse } from "#common/markdown.ts";
import { cn } from "../lib/utils.ts";
import { Dialog, DialogContent, DialogTitle } from "../ui/base/dialog.tsx";
import { Mini } from "../ui/button.tsx";
import { Die } from "../ui/icon.tsx";
import { Glyph, INK } from "./glyph.tsx";
import { Cover, SURFACES } from "./layout.tsx";
import { Nodes } from "./nodes.tsx";
import { useAct, useTree } from "./screen.ts";
import type { Audio, Avatar, Banner, Gallery, Heading, Icon, Image, Markdown, Tag, Text, Tone } from "./types.ts";

const STYLES = { body: "", title: "font-cute text-lg/6.5", note: "text-mut text-sm", mono: "font-mono text-sm" };
export const TextNode = ({ text, style = "body", tone, lines }: Text) => (
	<p
		className={cn(
			"wrap-anywhere min-w-0 whitespace-pre-line",
			STYLES[style],
			tone && INK[tone],
			lines && (lines === 1 ? "truncate" : "line-clamp-(--lines)"),
		)}
		style={lines && lines > 1 ? ({ "--lines": lines } as CSSProperties) : undefined}
		title={lines ? text : undefined}
	>
		{text}
	</p>
);

/** 页面自己的标题是 h1，界面里的从 h2 开始 */
export function HeadingNode({ text, level = 2 }: Heading) {
	const Tag = `h${Math.min(level + 1, 6)}` as "h2";
	return (
		<Tag className={cn("wrap-anywhere min-w-0 font-cute", { 1: "text-[28px]/9", 2: "text-[22px]/7.5", 3: "text-lg/6.5" }[level])}>
			{text}
		</Tag>
	);
}

const DEEPS: Record<Tone, string> = {
	mint: "bg-mint-deep",
	lemon: "bg-lemon-deep",
	lilac: "bg-lilac-deep",
	pink: "bg-pink-deep",
	sky: "bg-sky-deep",
	muted: "bg-off-deep",
	danger: "bg-pink-deep text-bad",
};
export const TagNode = ({ text, tone = "muted" }: Tag) => (
	<span
		className={cn(
			"inline-flex h-6.5 max-w-full shrink-0 items-center rounded-[10px] px-2.5 text-[13px] whitespace-nowrap",
			DEEPS[tone],
		)}
	>
		<span className="truncate">{text}</span>
	</span>
);

export const IconNode = ({ name, tone }: Icon) => <Glyph name={name} tone={tone} size={name === "dot" ? 10 : 26} />;

const SIZES = { s: 30, m: 44, l: 72 };
export function AvatarNode({ name, src, size = "m" }: Avatar) {
	const picture = useTree().host.picture(src);
	const [broken, setBroken] = useState("");
	const px = SIZES[size];
	if (!picture || broken === picture) return <Die name={name} size={px} round />;
	return (
		<img
			src={picture}
			alt=""
			loading="lazy"
			onError={() => setBroken(picture)}
			className="shrink-0 rounded-full bg-off object-cover"
			style={{ width: px, height: px }}
		/>
	);
}

/** 图片占好位置再读，读不到时留一块底色和名称 */
function Picture({ src, alt, contain, className }: Pick<Image, "src" | "alt" | "contain"> & { className?: string }) {
	const picture = useTree().host.picture(src);
	const [state, setState] = useState<{ of?: string; ok?: boolean }>({});
	const settled = state.of === picture ? state.ok : undefined;
	if (!picture || settled === false)
		return (
			<span
				{...(alt && { role: "img", "aria-label": alt })}
				className={cn("grid min-h-16 w-full place-items-center bg-lilac p-3 text-center text-mut text-sm", className)}
			>
				<span className="line-clamp-3">{alt || <Glyph name="image" size={28} />}</span>
			</span>
		);
	return (
		<img
			src={picture}
			alt={alt}
			loading="lazy"
			decoding="async"
			onLoad={() => setState({ of: picture, ok: true })}
			onError={() => setState({ of: picture, ok: false })}
			className={cn("block w-full transition-opacity duration-300", contain ? "object-contain" : "object-cover", className)}
		/>
	);
}

function Lightbox({ images, at, onMove }: { images: Image[]; at: number | undefined; onMove: (at?: number) => void }) {
	const image = at === undefined ? undefined : images[at];
	const many = images.length > 1;
	const turn = (by: number) => at !== undefined && onMove((at + by + images.length) % images.length);
	return (
		<Dialog open={image !== undefined} onOpenChange={(open) => !open && onMove()}>
			<DialogContent
				aria-describedby={undefined}
				className="bg-transparent shadow-none max-sm:top-1/2 max-sm:bottom-auto max-sm:-translate-y-1/2 sm:max-w-[min(92vw,70rem)]"
				showCloseButton={false}
				onClick={(e) => e.target === e.currentTarget && onMove()}
				onKeyDown={(e) => many && (e.key === "ArrowLeft" ? turn(-1) : e.key === "ArrowRight" && turn(1))}
			>
				<DialogTitle className="sr-only">{image?.alt || "图片"}</DialogTitle>
				{image && <Picture {...image} contain className="max-h-[78dvh] rounded-3xl" />}
				<div className="mx-auto mt-3 flex items-center gap-1 rounded-2xl bg-card p-1">
					{many && <Mini icon="back" label="上一张" onClick={() => turn(-1)} />}
					{image?.alt && <span className="max-w-72 truncate px-2">{image.alt}</span>}
					{many && <Mini icon="next" label="下一张" onClick={() => turn(1)} />}
					<Mini icon="close" label="关闭" onClick={() => onMove()} />
				</div>
			</DialogContent>
		</Dialog>
	);
}

/** 在一个框里显示的图片，框的比例事先就定好 */
function Framed({ image, onOpen }: { image: Image; onOpen?: () => void }) {
	const [first, ...rest] = image.top ?? [];
	return (
		<figure
			className={cn("relative w-full min-w-0 overflow-hidden rounded-[22px] bg-off", (onOpen || image.corner) && "cover-host")}
			style={{ aspectRatio: image.ratio?.replace(":", " / ") }}
		>
			<Picture {...image} className={image.ratio ? "absolute inset-0 size-full" : "max-h-[70dvh]"} />
			{onOpen && <Cover label={`看大图：${image.alt}`} onClick={onOpen} />}
			{first && (
				<div className="absolute inset-x-2 top-2 flex items-start gap-1.5">
					<Nodes nodes={[first]} />
					<span className="grow" />
					<Nodes nodes={rest} />
				</div>
			)}
			{image.corner && (
				<div className="absolute right-2 bottom-2 flex gap-1.5">
					<Nodes nodes={image.corner} />
				</div>
			)}
		</figure>
	);
}

export function ImageNode(image: Image) {
	const [at, setAt] = useState<number>();
	return (
		<>
			<Framed image={image} onOpen={image.preview ? () => setAt(0) : undefined} />
			{image.preview && <Lightbox images={[image]} at={at} onMove={setAt} />}
		</>
	);
}

export function GalleryNode({ images }: Gallery) {
	const [at, setAt] = useState<number>();
	const columns = images.length === 1 ? 1 : images.length === 2 || images.length === 4 ? 2 : 3;
	return (
		<div className="grid max-w-xl min-w-0 gap-2" style={{ gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))` }}>
			{images.map((image, i) => (
				<Framed key={i} image={{ ...image, ratio: image.ratio ?? (columns > 1 ? "1:1" : undefined) }} onOpen={() => setAt(i)} />
			))}
			<Lightbox images={images} at={at} onMove={setAt} />
		</div>
	);
}

export function BannerNode({ src, tone = "lilac", children }: Banner) {
	const found = useTree().host.picture(src);
	const [broken, setBroken] = useState("");
	const picture = found === broken ? "" : found;
	return (
		<div
			className={cn(
				"relative flex min-h-40 min-w-0 flex-col justify-end overflow-hidden rounded-4xl p-5",
				// 图片上的字一律是白的
				picture ? "bg-plum [--field:rgb(255_255_255/0.2)] [--ink:#fff] [--mut:#e9e2f6] text-white" : SURFACES[tone],
			)}
		>
			{picture && (
				<>
					<img src={picture} alt="" onError={() => setBroken(picture)} className="absolute inset-0 size-full object-cover" />
					<span className="absolute inset-0 bg-linear-to-t from-[rgb(43_33_64/0.88)] via-[rgb(43_33_64/0.45)] to-[rgb(43_33_64/0.1)]" />
				</>
			)}
			<div className="relative flex flex-col gap-2">
				<Nodes nodes={children} />
			</div>
		</div>
	);
}

type OnLink = (href: string) => void;
function inline(nodes: Inline[], link: OnLink): ReactNode {
	return nodes.map((node, i) => {
		switch (node.type) {
			case "text":
				return node.text;
			case "code":
				return <code key={i}>{node.text}</code>;
			case "break":
				return <br key={i} />;
			case "image":
				return (
					<span key={i} className="my-1 block overflow-hidden rounded-[22px]">
						<Picture src={node.src} alt={node.alt} contain />
					</span>
				);
			case "link":
				// 和界面里其他的外链一样，先问一声再打开
				return (
					<a
						key={i}
						href={node.href}
						rel="noopener noreferrer nofollow"
						onClick={(e) => {
							e.preventDefault();
							link(node.href);
						}}
					>
						{inline(node.children, link)}
					</a>
				);
			case "strong":
				return <strong key={i}>{inline(node.children, link)}</strong>;
			case "em":
				return <em key={i}>{inline(node.children, link)}</em>;
			case "del":
				return <del key={i}>{inline(node.children, link)}</del>;
		}
	});
}
function blocks(nodes: Block[], link: OnLink): ReactNode {
	return nodes.map((node, i) => {
		switch (node.type) {
			case "paragraph":
				return <div key={i}>{inline(node.children, link)}</div>;
			case "heading": {
				const Tag = `h${Math.min(node.level + 2, 6)}` as "h3";
				return <Tag key={i}>{inline(node.children, link)}</Tag>;
			}
			case "code":
				return (
					<pre key={i} tabIndex={0}>
						<code>{node.text}</code>
					</pre>
				);
			case "quote":
				return <blockquote key={i}>{blocks(node.children, link)}</blockquote>;
			case "rule":
				return <hr key={i} />;
			case "table":
				return (
					<div key={i} className="overflow-x-auto">
						<table>
							<thead>
								<tr>
									{node.head.map((cell, n) => (
										<th key={n}>{inline(cell, link)}</th>
									))}
								</tr>
							</thead>
							<tbody>
								{node.rows.map((row, n) => (
									<tr key={n}>
										{row.map((cell, m) => (
											<td key={m}>{inline(cell, link)}</td>
										))}
									</tr>
								))}
							</tbody>
						</table>
					</div>
				);
			case "list": {
				const items = node.items.map(([first, ...rest], n) => (
					<li key={n}>
						{first?.type === "paragraph" ? inline(first.children, link) : blocks(first ? [first] : [], link)}
						{blocks(rest, link)}
					</li>
				));
				return node.ordered ? (
					<ol key={i} start={node.start}>
						{items}
					</ol>
				) : (
					<ul key={i}>{items}</ul>
				);
			}
		}
	});
}

export function MarkdownNode({ text, reading }: Markdown) {
	const [, act] = useAct();
	const tree = useMemo(() => parse(text), [text]);
	return (
		<div className={cn("prose min-w-0", reading && "prose-reading")}>
			{blocks(tree, (href) => {
				if (/^https:\/\//i.test(href)) void act({ href });
			})}
		</div>
	);
}

const BAR_FILLS: Record<Tone, string> = {
	mint: "bg-[#54cfa5]",
	lemon: "bg-[#ffcf3f]",
	lilac: "bg-[#a98cf5]",
	pink: "bg-[#ff86aa]",
	sky: "bg-[#5fb2fb]",
	muted: "bg-[#a99bc9]",
	danger: "bg-bad",
};

function clock(seconds: number) {
	const total = Math.max(0, Math.floor(seconds));
	const two = (n: number) => String(n).padStart(2, "0");
	const mins = Math.floor(total / 60);
	return mins < 60 ? `${mins}:${two(total % 60)}` : `${Math.floor(mins / 60)}:${two(mins % 60)}:${two(total % 60)}`;
}

export function AudioNode({
	title,
	subtitle,
	src,
	cover,
	duration = 0,
	position = 0,
	playing = false,
	tone = "lilac",
	on_play,
	on_pause,
	on_prev,
	on_next,
}: Audio) {
	const { host } = useTree();
	const audioSrc = host.audio(src);
	const audioRef = useRef<HTMLAudioElement>(null);
	const [busy, act] = useAct();
	const [localPlaying, setLocalPlaying] = useState(false);
	const [mediaTime, setMediaTime] = useState(0);
	const [mediaDuration, setMediaDuration] = useState(0);
	const [passed, setPassed] = useState(0);

	// 切换音频文件时重置本地播放进度
	useEffect(() => {
		setLocalPlaying(false);
		setMediaTime(0);
		setMediaDuration(0);
	}, [audioSrc]);

	// 远程控台模式（无直链音频）在播放中平滑推进进度条
	useEffect(() => {
		setPassed(0);
		if (audioSrc || !playing || duration <= 0) return;
		const from = performance.now();
		const timer = setInterval(() => setPassed((performance.now() - from) / 1000), 500);
		return () => clearInterval(timer);
	}, [audioSrc, playing, position, duration]);

	const isPlaying = audioSrc ? localPlaying : playing;
	const total = audioSrc && mediaDuration > 0 ? mediaDuration : duration;
	const elapsed = audioSrc ? mediaTime : Math.min(total || Number.POSITIVE_INFINITY, position + (playing ? passed : 0));
	const ratio = total > 0 ? Math.max(0, Math.min(1, elapsed / total)) : 0;

	const togglePlay = () => {
		if (audioSrc && audioRef.current) {
			if (audioRef.current.paused) {
				void audioRef.current.play().catch(() => undefined);
				if (on_play) void act(on_play);
			} else {
				audioRef.current.pause();
				if (on_pause) void act(on_pause);
			}
			return;
		}
		if (isPlaying && on_pause) void act(on_pause);
		else if (!isPlaying && on_play) void act(on_play);
	};

	const canToggle = Boolean(audioSrc || (isPlaying ? on_pause : on_play));
	const canSeek = Boolean(audioSrc && mediaDuration > 0);
	const disabled = busy === "busy";

	return (
		<div className={cn("flex min-w-0 flex-col gap-3 rounded-3xl p-4 [--field:var(--paper)]", SURFACES[tone])}>
			{audioSrc && (
				// biome-ignore lint/a11y/useMediaCaption: 插件试听或音乐片段没有固定字幕轨道
				<audio
					ref={audioRef}
					src={audioSrc}
					preload="metadata"
					onPlay={() => setLocalPlaying(true)}
					onPause={() => setLocalPlaying(false)}
					onEnded={() => {
						setLocalPlaying(false);
						setMediaTime(0);
					}}
					onTimeUpdate={(e) => setMediaTime(e.currentTarget.currentTime)}
					onLoadedMetadata={(e) => {
						const d = e.currentTarget.duration;
						if (Number.isFinite(d) && d > 0) setMediaDuration(d);
					}}
				/>
			)}
			<div className="flex min-w-0 items-center gap-3.5">
				{cover ? (
					<div className="size-14 shrink-0 overflow-hidden rounded-2xl bg-paper">
						<Picture src={cover} alt={title} className="size-full" />
					</div>
				) : (
					<span className="grid size-14 shrink-0 place-items-center rounded-2xl bg-paper/80">
						<Glyph name="music" tone={tone} size={26} />
					</span>
				)}
				<div className="min-w-0 flex-1">
					<p className="truncate font-cute text-lg/6">{title}</p>
					{subtitle && <p className="truncate text-mut text-sm">{subtitle}</p>}
				</div>
				<div className="flex shrink-0 items-center gap-1">
					{on_prev && (
						<button
							type="button"
							aria-label="上一首"
							disabled={disabled}
							onClick={() => void act(on_prev)}
							className="grid size-10 place-items-center rounded-full bg-paper/75 transition-colors hover:bg-paper disabled:opacity-50"
						>
							<Glyph name="previous" size={19} />
						</button>
					)}
					{canToggle && (
						<button
							type="button"
							aria-label={isPlaying ? "暂停" : "播放"}
							disabled={disabled}
							onClick={togglePlay}
							className="grid size-11 place-items-center rounded-full bg-paper transition-colors hover:bg-paper/85 disabled:opacity-50"
						>
							<Glyph name={isPlaying ? "pause" : "play"} tone={tone} size={22} />
						</button>
					)}
					{on_next && (
						<button
							type="button"
							aria-label="下一首"
							disabled={disabled}
							onClick={() => void act(on_next)}
							className="grid size-10 place-items-center rounded-full bg-paper/75 transition-colors hover:bg-paper disabled:opacity-50"
						>
							<Glyph name="skip" size={19} />
						</button>
					)}
				</div>
			</div>
			{(total > 0 || audioSrc) && (
				<div className="flex flex-col gap-1">
					<div className="relative h-2.5 overflow-hidden rounded-full bg-[color-mix(in_oklab,var(--ink)_10%,transparent)]">
						<span
							className={cn("block h-full rounded-full transition-[width] duration-200 ease-linear", BAR_FILLS[tone])}
							style={{ width: `${ratio * 100}%` }}
						/>
						{canSeek && (
							<input
								type="range"
								aria-label="调整播放进度"
								min={0}
								max={mediaDuration}
								step={0.1}
								value={Math.min(mediaTime, mediaDuration)}
								onChange={(e) => {
									const next = e.currentTarget.valueAsNumber;
									setMediaTime(next);
									if (audioRef.current) audioRef.current.currentTime = next;
								}}
								className="absolute inset-0 m-0 size-full cursor-pointer opacity-0"
							/>
						)}
					</div>
					<div className="flex justify-between text-mut text-xs tabular-nums">
						<span>{clock(elapsed)}</span>
						<span>{total > 0 ? clock(total) : "--:--"}</span>
					</div>
				</div>
			)}
		</div>
	);
}
