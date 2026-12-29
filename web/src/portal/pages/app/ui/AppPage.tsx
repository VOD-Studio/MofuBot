import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { Frame } from "#admin/shared/frame/Frame.tsx";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import type { Shell } from "#admin/shared/tree/fill.ts";
import { Nav } from "#admin/shared/tree/nav.tsx";
import { Nodes } from "#admin/shared/tree/nodes.tsx";
import { partOf } from "#admin/shared/tree/route.ts";
import { ScreenContext, useScreen, useScrolled, useTree } from "#admin/shared/tree/screen.ts";
import { inColumns, Tree } from "#admin/shared/tree/Tree.tsx";
import type { Route, View } from "#admin/shared/tree/types.ts";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { useWide } from "#admin/shared/ui/scroll.tsx";
import { Back, Self } from "#portal/shared/Bar.tsx";
import { embedded, go, type Spot, wandered } from "#portal/shared/location.ts";
import { type App, codeOf, embedOriginOf, type Me, useTitle } from "#portal/shared/me.ts";
import { hostOf } from "#portal/shared/session.ts";

interface Props {
	me: Me;
	app: App;
	spot: Spot;
}

/** 一个应用，占满整个网页 */
export function AppPage({ me, app, spot }: Props) {
	const title = useTitle(app);
	const targetOrigin = embedOriginOf(me);
	useEffect(() => {
		document.title = `${title} · ${me.robot.name}`;
		if (embedded() && targetOrigin && window.parent !== window) {
			try {
				window.parent.postMessage(
					{ type: "mofubot:portal:title", title: me.room?.name ? `${title} · ${me.room.name}` : title },
					targetOrigin,
				);
			} catch {
				// 宿主关闭或不可达时忽略
			}
		}
	}, [title, me.robot.name, me.room?.name, targetOrigin]);
	return app.view === "app" ? <Standalone me={me} app={app} spot={spot} /> : <Composed me={me} app={app} spot={spot} />;
}

/** 到了里面一层时，返回先回上一层 */
function upFrom(spot: Spot, top: boolean) {
	if (top) return;
	return () => (wandered() ? history.back() : go({ ...spot, route: { path: "/", query: {} } }, true));
}

/** 应用自己选的底色 */
function useTone(view?: View) {
	const tone = view?.tone;
	const dots = Boolean(view?.dots);
	useLayoutEffect(() => {
		const { dataset } = document.documentElement;
		if (tone) dataset.tone = tone;
		if (tone && dots) dataset.dots = "";
		return () => {
			delete dataset.tone;
			delete dataset.dots;
		};
	}, [tone, dots]);
}

/** 整个网页滚动时，返回到看过的页面接着看 */
function Remember() {
	const { key, restore, save } = useScrolled();
	const now = useRef({ restore, save });
	now.current = { restore, save };
	useLayoutEffect(() => {
		void key;
		const page = document.scrollingElement as HTMLElement;
		now.current.restore(page);
		const moved = () => now.current.save(page);
		addEventListener("scroll", moved, { passive: true });
		return () => removeEventListener("scroll", moved);
	}, [key]);
	return null;
}

/** 组件树写的应用 */
function Composed({ me, app, spot }: Props) {
	const lang = codeOf(useLanguage());
	const wide = useWide();
	const host = useMemo(() => hostOf(app.audience, spot.room), [app.audience, spot.room]);
	const screen = useScreen({
		host,
		plugin: app.plugin,
		ui: app.id,
		lang,
		route: spot.route,
		go: (route, replace) => go({ ...spot, route }, replace),
	});
	const { view } = screen;
	const named = useTitle(app);
	const title = view?.title || named;
	useTone(view);
	const { path } = screen.route;
	const inEmbed = embedded();
	const up = upFrom(spot, path === "/" || partOf(view?.nav, path)?.to.split("?")[0] === path);
	const showBack = !inEmbed || Boolean(up);
	const columns = inColumns(view) && !screen.failure;
	const nav = Boolean(view?.nav?.length);

	const bottom = nav && !wide && (
		<Nav
			float
			className="fixed inset-x-4 bottom-[max(--spacing(4),env(safe-area-inset-bottom))] z-20 mx-auto max-w-md [--pick:var(--sun)] [--pick-ink:#43355f]"
		/>
	);
	const header = <Header me={me} title={title} up={up} inEmbed={inEmbed} />;
	const shell: Shell = {
		header,
		bottom,
		lead: (
			<div className="flex shrink-0 flex-col gap-1 px-2.5 pt-2.5 pb-3">
				{showBack && <Back me={me} up={up} />}
				<h1 className="wrap-anywhere px-3 pt-2 font-cute text-[27px]/9">{title}</h1>
				{nav && <Nav className="mt-2 px-1.5" />}
				{view?.tools && (
					<div className="mt-2 flex items-center gap-2 px-1.5">
						<Nodes nodes={view.tools} />
					</div>
				)}
			</div>
		),
	};
	return (
		<ScreenContext value={screen}>
			{columns ? (
				<main className="flex h-dvh flex-col overflow-hidden">
					<Tree screen={screen} fill={shell} />
				</main>
			) : (
				<main
					className={cn(
						"mx-auto flex min-h-dvh max-w-[1560px] flex-col",
						wide ? (inEmbed ? "px-6 pt-4 pb-8" : "px-11 pb-12") : nav ? "pb-30" : "pb-10",
					)}
				>
					<Remember />
					{wide ? (
						<>
							{(showBack || Boolean(view?.tools?.length) || !inEmbed) && (
								<div className="flex h-19 items-center gap-3">
									<div className="-ml-3 min-w-0 grow">{showBack && <Back me={me} up={up} />}</div>
									<div className="flex min-w-0 items-center gap-2 [&_search]:w-60">
										<Nodes nodes={view?.tools} />
									</div>
									{!inEmbed && <Self me={me} />}
								</div>
							)}
							<header className="mt-2 mb-6 flex flex-wrap items-end justify-between gap-x-6 gap-y-3">
								<h1 className="wrap-anywhere font-cute text-[44px]/13">{title}</h1>
								<Nav />
							</header>
						</>
					) : (
						header
					)}
					<div className={cn("flex min-w-0 flex-col", !wide && "px-4.5 pt-1")}>
						<Tree screen={screen} fill={shell} />
					</div>
					{bottom}
				</main>
			)}
		</ScreenContext>
	);
}

/** 窄屏的标题栏。搜索收成图标，点开后占住标题的位置 */
function Header({ me, title, up, inEmbed }: { me: Me; title: string; up?: () => void; inEmbed?: boolean }) {
	const { view, route } = useTree();
	const search = view?.tools?.find((n) => n.type === "search");
	const others = view?.tools?.filter((n) => n !== search);
	const [open, setOpen] = useState(false);
	const box = useRef<HTMLDivElement>(null);
	const searching = search && (open || Boolean(route.query?.[search.param]));
	const showBack = !inEmbed || Boolean(up);
	useEffect(() => {
		if (open) box.current?.querySelector("input")?.focus();
	}, [open]);
	if (inEmbed && !showBack && !view?.tools?.length) return null;
	return (
		<div className="flex min-h-16 shrink-0 items-center gap-1.5 px-2.5 pt-2">
			{showBack && <Back me={me} up={up} short />}
			{searching ? (
				// biome-ignore lint/a11y/noStaticElementInteractions: 只看焦点离开了没有
				<div ref={box} className="min-w-0 grow" onBlur={(e) => !e.currentTarget.contains(e.relatedTarget) && setOpen(false)}>
					<Nodes nodes={[search]} />
				</div>
			) : (
				<>
					<h1 className="min-w-0 grow truncate font-cute text-[26px]/9">{title}</h1>
					<Nodes nodes={others} />
					{search && (
						<button
							type="button"
							aria-label={search.placeholder || "搜索"}
							onClick={() => setOpen(true)}
							className="grid size-11 shrink-0 place-items-center rounded-2xl"
						>
							<Icon name="search" size={30} />
						</button>
					)}
				</>
			)}
			{!inEmbed && <Self me={me} />}
		</div>
	);
}

/** 自带网页的应用。返回按钮盖在左上角，占了多大告诉里面 */
function Standalone({ me, app, spot }: Props) {
	const lang = codeOf(useLanguage());
	const wide = useWide();
	const title = useTitle(app);
	const host = useMemo(() => hostOf(app.audience, spot.room), [app.audience, spot.room]);
	const inEmbed = embedded();
	const up = upFrom(spot, spot.route.path === "/");
	const showCorner = !inEmbed || Boolean(up);
	const [lead, setLead] = useState({ width: 0, height: 0 });
	const corner = useRef<HTMLDivElement>(null);
	useLayoutEffect(() => {
		const el = corner.current;
		if (!showCorner || !el) {
			setLead({ width: 0, height: 0 });
			return;
		}
		const measure = () => {
			const { right, bottom } = el.getBoundingClientRect();
			setLead({ width: Math.ceil(right), height: Math.ceil(bottom) });
		};
		measure();
		const observer = new ResizeObserver(measure);
		observer.observe(el);
		return () => observer.disconnect();
	}, [showCorner]);
	const move = (route: Route, replace: boolean) => go({ ...spot, route }, replace);
	return (
		<main className="relative flex h-dvh flex-col overflow-hidden">
			<Frame
				host={host}
				plugin={app.plugin}
				ui={app.id}
				lang={lang}
				title={title}
				route={spot.route}
				go={move}
				lead={lead}
				fill
			/>
			{showCorner && (
				<div ref={corner} className="absolute top-2 left-2 z-10 flex max-w-[60%] items-center gap-1">
					<Back me={me} up={up} short={!wide} />
					{!wide && <h1 className="min-w-0 truncate font-cute text-[22px]/8">{me.room?.name || title}</h1>}
				</div>
			)}
		</main>
	);
}
