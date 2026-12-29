import { useQuery } from "@tanstack/react-query";
import { Link, Outlet, useRouterState } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { useApps } from "#admin/entities/plugin/model/useApps.ts";
import { AppLink, pathOf } from "#admin/entities/plugin/ui/AppLink.tsx";
import type { ServiceStatus } from "#admin/entities/service/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { read } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from "#admin/shared/ui/base/sheet.tsx";
import { Button } from "#admin/shared/ui/button.tsx";
import { expire } from "#admin/shared/ui/feedback.tsx";
import { Icon, type IconName } from "#admin/shared/ui/icon.tsx";
import { LanguagePicker } from "#admin/shared/ui/LanguagePicker.tsx";
import { Thumb } from "#admin/shared/ui/segment.tsx";
import logo from "../../../../logo/logo-sticker.svg";
import { MORE, MoreList } from "./More.tsx";

export const PAGES = [
	{ to: "/", label: "概览", icon: "home" },
	{ to: "/robots/{-$tab}/{-$robot}", label: "机器人", icon: "persona", gap: true },
	{ to: "/channels", label: "渠道", icon: "sign" },
	{ to: "/talks/{-$tab}", label: "对话", icon: "chat" },
	{ to: "/skills/{-$tab}", label: "能力", icon: "bolt", gap: true },
	{ to: "/system/{-$tab}", label: "系统", icon: "toolbox" },
] as const satisfies { to: string; label: string; icon: IconName; gap?: boolean }[];
/** 从第一个栏目开始看。不写明时会沿用现在地址里的栏目 */
export const FIRST = { tab: undefined, robot: undefined };
/** 插件应用的地址，旧写法的页面以 /plugin/ 开头 */
const APP = /^\/(?:app|plugin)\/[^/]+\/[^/]+/;
/** 这个地址属于哪个页面：网站和平台的设置算在渠道里，插件的设置和介绍算在能力里。插件应用直接用它的地址 */
const pageOf = (path: string) => {
	if (path === "/apps") return path;
	if (/^\/(plugins|market)\//.test(path)) return "/skills/{-$tab}";
	return APP.exec(path)?.[0] ?? PAGES.find(({ to }) => to !== "/" && path.startsWith(to.replace(/\/\{.*/, "")))?.to ?? "/";
};

async function signOut() {
	await api("DELETE", "session").catch(() => undefined);
	expire();
}

/** 版本号，读到之前先占好位置 */
function Version({ className }: { className?: string }) {
	const { data } = useQuery({ ...read<ServiceStatus>("status"), staleTime: 60_000, meta: { quiet: true } });
	if (!data) return <p className={cn("h-5 text-center text-mut text-sm/5 tabular-nums", className)} />;
	return (
		<p className={cn("flex h-5 items-center justify-center gap-1.5 text-mut text-sm/5 tabular-nums", className)}>
			<span>MofuBot {data.version}</span>
			{data.latest_version && (
				<Link
					to="/system/{-$tab}"
					params={{ tab: "care" }}
					className="rounded-full bg-mint px-1.5 py-0.5 font-medium text-[11px]/3.5 text-ink hover:opacity-85"
				>
					有新版
				</Link>
			)}
		</p>
	);
}

function BottomBar({ page }: { page: string }) {
	const here = useRouterState({ select: (s) => s.location.href });
	const [open, setOpen] = useState(false);
	// 换了页面后收起来，不留下次进来的脏状态
	useEffect(() => setOpen(false), [here]);
	const groups = Object.values(MORE);
	const extra = page === "/apps" || APP.test(page) || groups.some((g) => g.to === page);
	const item =
		"relative flex h-15.5 flex-col items-center justify-center gap-0.5 rounded-[22px] font-cute text-sm/4 outline-offset-0";
	return (
		<nav
			aria-label="后台"
			data-part="nav"
			className="fixed inset-x-3 bottom-[max(--spacing(3.5),env(safe-area-inset-bottom))] z-20 grid grid-cols-5 rounded-[30px] bg-card p-1.75 shadow-[0_16px_34px_-10px_var(--shade),0_0_0_1px_var(--off)] md:hidden"
		>
			<Thumb className="rounded-[22px] bg-sky" />
			{PAGES.filter((p) => !groups.some((g) => g.to === p.to)).map(({ to, label, icon }) => (
				<Link key={to} to={to} params={FIRST} activeProps={{}} aria-current={to === page ? "page" : undefined} className={item}>
					<Icon name={icon} size={34} />
					{label}
				</Link>
			))}
			<Sheet open={open} onOpenChange={setOpen}>
				<SheetTrigger className={item} data-on={extra}>
					<Icon name="more" size={34} />
					更多
				</SheetTrigger>
				<SheetContent side="bottom" aria-describedby={undefined} className="max-h-[88dvh] gap-0">
					<SheetHeader className="p-6 pb-2">
						<SheetTitle>更多</SheetTitle>
					</SheetHeader>
					<div className="flex min-h-0 grow flex-col gap-3.5 overflow-y-auto px-5 pb-[max(--spacing(6),env(safe-area-inset-bottom))]">
						<MoreList onPick={() => setOpen(false)} />
						<div className="flex items-center gap-3">
							<LanguagePicker className="flex-1" />
							<Button kind="plain" icon="power" onClick={signOut}>
								退出
							</Button>
						</div>
						<Version />
					</div>
				</SheetContent>
			</Sheet>
		</nav>
	);
}

export function Layout() {
	useLanguage();
	const page = useRouterState({ select: (s) => pageOf(s.location.pathname) });
	const { any, pinned } = useApps();
	const apart = pinned.some((a) => pathOf(a) === page);
	const item =
		"relative flex h-11.5 shrink-0 items-center gap-2 rounded-[18px] px-2 font-cute text-lg transition-colors not-aria-[current=page]:hover:bg-card/50";
	return (
		<div className="flex md:h-dvh">
			<nav
				aria-label="后台"
				data-part="nav"
				className="flex w-49 shrink-0 flex-col overflow-y-auto px-3.5 py-4 [scrollbar-width:none] max-md:hidden"
			>
				<Thumb className="rounded-[18px] bg-(--thumb) shadow-[0_6px_12px_-5px_var(--shade)]" />
				<img src={logo} alt="MofuBot" width={174} height={68} className="-ml-0.5 mb-1 max-w-none shrink-0" />
				{PAGES.map(({ to, label, icon, ...rest }) => (
					<Link
						key={to}
						to={to}
						params={FIRST}
						activeProps={{}}
						aria-current={to === page ? "page" : undefined}
						className={cn(item, "gap" in rest && "mt-3.5")}
					>
						<Icon name={icon} size={42} className="wiggle -rotate-5" />
						{label}
					</Link>
				))}
				{any && (
					<Link
						to="/apps"
						activeProps={{}}
						// 没有固定的应用算在这里面
						aria-current={page === "/apps" || (APP.test(page) && !apart) ? "page" : undefined}
						className={cn(item, "mt-3.5")}
					>
						<Icon name="plugin" size={42} className="wiggle -rotate-5" />
						插件应用
					</Link>
				)}
				{pinned.map((app) => (
					<AppLink key={app.key} app={app} aria-current={page === pathOf(app) ? "page" : undefined} className={item}>
						<Icon name={app.icon} size={42} className="wiggle -rotate-5" />
						<span className="truncate">{app.title}</span>
					</AppLink>
				))}
				<LanguagePicker className="mt-auto pt-4" />
				<Button kind="plain" icon="power" className="justify-items-start hover:bg-card/50" onClick={signOut}>
					退出
				</Button>
				<Version className="mt-1 shrink-0" />
			</nav>
			<Outlet />
			<BottomBar page={page} />
		</div>
	);
}
