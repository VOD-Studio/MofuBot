import {
	Archive,
	ArrowDown,
	ArrowLeft,
	ArrowRight,
	ArrowUp,
	Bell,
	Bookmark,
	Calendar,
	Clock,
	Cloud,
	Copy,
	Database,
	ExternalLink,
	EyeOff,
	Film,
	Filter,
	Flag,
	Globe,
	Heart,
	History,
	Image,
	Info,
	LayoutGrid,
	List,
	ListMusic,
	Lock,
	type LucideIcon,
	Mail,
	MapPin,
	Maximize2,
	Minus,
	Music,
	Newspaper,
	Pause,
	Pin,
	Play,
	Repeat,
	Rss,
	Server,
	Share2,
	Shuffle,
	SkipBack,
	SkipForward,
	SlidersHorizontal,
	Sparkles,
	Star,
	Tag,
	ThumbsUp,
	Timer,
	TriangleAlert,
	Tv,
	User,
	Users,
	Volume2,
	Wifi,
} from "lucide-react";
import { cn } from "../lib/utils.ts";
import { Icon, iconNamed } from "../ui/icon.tsx";
import type { Tone } from "./types.ts";

/** 贴纸图标之外的线条图标，名称写在插件的文档里，加了要一起改 */
const LINES: Record<string, LucideIcon> = {
	alert: TriangleAlert,
	archive: Archive,
	bell: Bell,
	bookmark: Bookmark,
	calendar: Calendar,
	clock: Clock,
	cloud: Cloud,
	copy: Copy,
	database: Database,
	down: ArrowDown,
	expand: Maximize2,
	external: ExternalLink,
	film: Film,
	filter: Filter,
	flag: Flag,
	forward: ArrowRight,
	globe: Globe,
	grid: LayoutGrid,
	heart: Heart,
	hide: EyeOff,
	history: History,
	image: Image,
	info: Info,
	left: ArrowLeft,
	like: ThumbsUp,
	list: List,
	lock: Lock,
	mail: Mail,
	minus: Minus,
	music: Music,
	news: Newspaper,
	pause: Pause,
	pin: Pin,
	place: MapPin,
	play: Play,
	previous: SkipBack,
	queue: ListMusic,
	repeat: Repeat,
	rss: Rss,
	server: Server,
	share: Share2,
	shuffle: Shuffle,
	skip: SkipForward,
	sliders: SlidersHorizontal,
	sparkle: Sparkles,
	star: Star,
	tag: Tag,
	timer: Timer,
	tv: Tv,
	up: ArrowUp,
	user: User,
	users: Users,
	volume: Volume2,
	wifi: Wifi,
};

/** 小图形和文字的颜色，在白底和各种浅色底上都看得清 */
export const INK: Record<Tone, string> = {
	mint: "text-[light-dark(#187a58,#8fe3c6)]",
	lemon: "text-[light-dark(#8a6100,#ffdf70)]",
	lilac: "text-[light-dark(#6746bd,#cbb8ff)]",
	pink: "text-[light-dark(#c03a70,#ffa6c4)]",
	sky: "text-[light-dark(#1d6cb0,#a5d4ff)]",
	muted: "text-mut",
	danger: "text-bad",
};

/** 图标：贴纸、线条，或者表示状态的圆点 dot。没有这个名称时不显示 */
export function Glyph({
	name = "",
	size = 24,
	tone,
	className,
}: {
	name?: string;
	size?: number;
	tone?: Tone;
	className?: string;
}) {
	if (name === "dot")
		return (
			<span
				aria-hidden="true"
				className={cn("inline-block size-2.5 shrink-0 rounded-full bg-current", INK[tone ?? "muted"], className)}
			/>
		);
	const sticker = iconNamed(name);
	if (sticker) return <Icon name={sticker} size={size} className={className} />;
	const Line = Object.hasOwn(LINES, name) ? LINES[name] : undefined;
	return Line ? (
		<Line aria-hidden="true" size={size * 0.86} strokeWidth={2.4} className={cn("shrink-0", tone && INK[tone], className)} />
	) : null;
}
