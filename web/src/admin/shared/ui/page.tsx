import { createContext, type ReactNode, useContext, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { cn } from "../lib/utils.ts";
import { Sheet, SheetContent, SheetTitle } from "./base/sheet.tsx";
import { Icon, type IconName, Tape } from "./icon.tsx";
import { Column, Scroll, useWide } from "./scroll.tsx";
import { Tip } from "./tip.tsx";
import { TONES, type Tone } from "./tone.ts";

const Head = createContext<HTMLElement | null>(null);
/** 没有栏目导航的页面，可以从内容里把操作放到标题栏右侧 */
export const HeadActions = ({ children }: { children: ReactNode }) => {
	const head = useContext(Head);
	return head && createPortal(children, head);
};

/** 整个页面：标题行和内容。手机上标题直接写在格子布上，内容放在白卡片里 */
export function Page({
	title,
	back,
	badge,
	tabs,
	view,
	children,
	actions,
}: {
	title: string;
	back?: ReactNode;
	badge?: ReactNode;
	/** 栏目导航靠右，栏目专属操作放到内容区 */
	tabs?: ReactNode;
	/** 没有栏目导航时的标题栏操作 */
	actions?: ReactNode;
	/** 页面里当前的栏目，换栏目后从头显示 */
	view?: string;
	children: ReactNode;
}) {
	const [head, setHead] = useState<HTMLElement | null>(null);
	const scroll = useRef<HTMLDivElement>(null);
	const shown = useRef(view);
	// 换栏目只重置滚动位置，不卸载子组件，避免保留内部状态的页面（如插件应用）重装闪烁
	useLayoutEffect(() => {
		if (shown.current === view) return;
		shown.current = view;
		const el = scroll.current;
		if (el && getComputedStyle(el).overflowY !== "visible") el.scrollTop = 0;
		else document.scrollingElement?.scrollTo(0, 0);
	}, [view]);
	const heading = (
		<div className="flex min-w-0 items-center gap-2">
			{back}
			<h1 data-part="title" className="min-w-0 truncate font-cute text-[32px]/11">
				<span className="marked">{title}</span>
			</h1>
		</div>
	);
	return (
		<main
			data-part="page"
			className="flex min-w-0 flex-1 flex-col max-md:gap-5 max-md:px-2.5 max-md:pt-5 max-md:pb-32 md:my-4 md:mr-4 md:overflow-hidden md:rounded-[38px] md:bg-card md:shadow-[0_14px_30px_-14px_var(--shade)]"
		>
			<header
				className={cn(
					"flex shrink-0 gap-x-4 gap-y-2.5 max-md:px-2.5 md:min-h-17.5 md:px-8 md:pt-6.5",
					tabs ? "flex-col lg:flex-row lg:items-center" : "flex-wrap items-center",
				)}
			>
				{tabs ? (
					<>
						<div className="flex h-13 min-w-0 items-center gap-4 lg:flex-1">
							{heading}
							{badge}
						</div>
						<div className="max-w-full self-end lg:max-w-2/3 lg:self-auto">{tabs}</div>
					</>
				) : (
					<>
						{heading}
						{badge}
						<div className="ml-auto flex max-w-full flex-wrap items-center gap-2.5">
							{actions}
							<div ref={setHead} className="contents" />
						</div>
					</>
				)}
			</header>
			{/* 手机上跟着整个网页滚动，浏览器的地址栏才会收起来 */}
			<Scroll
				viewport={scroll}
				className="grow max-md:[&>.scroll-view]:overflow-visible"
				inner="flex min-h-full min-w-0 flex-col gap-6 max-md:rounded-[34px] max-md:bg-card max-md:p-4 max-md:shadow-[0_14px_30px_-14px_var(--shade)] md:px-8 md:pt-5 md:pb-8"
			>
				<Head value={head}>{children}</Head>
			</Scroll>
		</main>
	);
}

/** 内容上方的一排操作 */
export const Bar = ({ children }: { children: ReactNode }) => (
	<div className="flex flex-wrap items-center gap-2.5">{children}</div>
);

/** 一块内容。有 tone 时是色块，dotted 是带圆点的操作区，都没有时直接放在页面上 */
export function Card({
	title,
	help,
	hint,
	icon,
	actions,
	tone,
	dotted,
	tape,
	className,
	children,
}: {
	title?: ReactNode;
	/** 收在标题后面“?”里的说明 */
	help?: ReactNode;
	hint?: ReactNode;
	icon?: IconName;
	actions?: ReactNode;
	tone?: Tone;
	dotted?: boolean;
	tape?: boolean;
	className?: string;
	children?: ReactNode;
}) {
	return (
		<section
			data-part="card"
			className={cn(
				"relative flex min-w-0 flex-col gap-4",
				(tone || dotted) && "rounded-4xl p-5 [--field:var(--paper)] sm:p-6",
				tone && TONES[tone],
				dotted && "sheet-dots",
				className,
			)}
		>
			{tape && <Tape />}
			{(title || actions) && (
				<div className="flex flex-wrap items-center gap-x-4 gap-y-2">
					{icon && <Icon name={icon} size={54} className="-my-1 -rotate-5" />}
					<div className="min-w-0 flex-1 basis-40">
						{title && (
							<div className="flex items-center gap-1">
								<h2 className="wrap-anywhere font-cute text-[22px]/7.5">{title}</h2>
								{help && <Tip>{help}</Tip>}
							</div>
						)}
						{hint && <div className="wrap-anywhere text-mut text-sm">{hint}</div>}
					</div>
					{actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
				</div>
			)}
			{children}
		</section>
	);
}

/**
 * 详情。屏幕够宽时是 Columns 里的一栏，手机上从底部升起，open 只影响手机。view 是正在看的那一个，换了从头显示。
 * pin 是固定在上面的标题，手机上已经有 title，不再显示
 */
export function Detail({
	title,
	open,
	view,
	pin,
	onClose,
	className,
	children,
}: {
	title: string;
	open: boolean;
	view: string;
	pin?: ReactNode;
	onClose: () => void;
	className?: string;
	children: ReactNode;
}) {
	if (useWide())
		return (
			<Column label={title} view={view} pin={pin} className={className}>
				{children}
			</Column>
		);
	return (
		<Sheet open={open} onOpenChange={(next) => !next && onClose()}>
			<SheetContent side="bottom" aria-describedby={undefined} className="max-h-[94dvh] gap-0">
				<SheetTitle className="truncate py-5 pr-18 pl-5">{title}</SheetTitle>
				<Scroll inner="px-4 pt-4 pb-[max(--spacing(5),env(safe-area-inset-bottom))]">{children}</Scroll>
			</SheetContent>
		</Sheet>
	);
}
