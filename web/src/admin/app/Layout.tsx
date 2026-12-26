import { useQuery } from "@tanstack/react-query";
import { Link, Outlet, useRouterState } from "@tanstack/react-router";
import { useState } from "react";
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
/** 手机底部放不下的，收进“更多”，直接列出里面的栏目 */
const MORE = {
	skills: {
		to: "/skills/{-$tab}",
		label: "能力",
		tabs: {
			models: { label: "模型", icon: "model" },
			tools: { label: "联网与工具", icon: "web" },
			agents: { label: "智能体", icon: "program" },
			plugins: { label: "插件", icon: "plugin" },
		},
	},
	system: {
		to: "/system/{-$tab}",
		label: "系统",
		tabs: {
			usage: { label: "用量", icon: "usage" },
			logs: { label: "日志", icon: "doc" },
			care: { label: "维护", icon: "toolbox" },
		},
	},
} as const satisfies Record<string, { to: string; label: string; tabs: Record<string, { label: string; icon: IconName }> }>;
/** 这个地址属于哪个页面，网站和平台的设置都算在渠道里 */
const pageOf = (path: string) => PAGES.find(({ to }) => to !== "/" && path.startsWith(to.replace(/\/\{.*/, "")))?.to ?? "/";

async function signOut() {
	await api("DELETE", "session").catch(() => undefined);
	expire();
}

/** 版本号，读到之前先占好位置 */
function Version({ className }: { className?: string }) {
	const { data } = useQuery({ ...read<ServiceStatus>("status"), staleTime: Number.POSITIVE_INFINITY, meta: { quiet: true } });
	return <p className={cn("h-5 text-center text-mut text-sm/5 tabular-nums", className)}>{data && `MofuBot ${data.version}`}</p>;
}

function BottomBar({ page }: { page: string }) {
	const [more, setMore] = useState(false);
	const groups = Object.values(MORE);
	const extra = groups.some((g) => g.to === page);
	const item =
		"relative flex h-15.5 flex-col items-center justify-center gap-0.5 rounded-[22px] font-cute text-sm/4 outline-offset-0";
	return (
		<nav
			aria-label="后台"
			className="fixed inset-x-3 bottom-[max(--spacing(3.5),env(safe-area-inset-bottom))] z-20 grid grid-cols-5 rounded-[30px] bg-card p-1.75 shadow-[0_16px_34px_-10px_var(--shade),0_0_0_1px_var(--off)] md:hidden"
		>
			<Thumb className="rounded-[22px] bg-sky" />
			{PAGES.filter((p) => !groups.some((g) => g.to === p.to)).map(({ to, label, icon }) => (
				<Link key={to} to={to} params={FIRST} activeProps={{}} aria-current={to === page ? "page" : undefined} className={item}>
					<Icon name={icon} size={34} />
					{label}
				</Link>
			))}
			<Sheet open={more} onOpenChange={setMore}>
				<SheetTrigger className={item} data-on={extra}>
					<Icon name="more" size={34} />
					更多
				</SheetTrigger>
				<SheetContent side="bottom" aria-describedby={undefined}>
					<SheetHeader className="p-6 pb-0">
						<SheetTitle>更多</SheetTitle>
					</SheetHeader>
					<div className="flex flex-col gap-5 overflow-y-auto px-5 pb-[max(--spacing(6),env(safe-area-inset-bottom))]">
						{groups.map(({ to, label, tabs }) => (
							<section key={to} aria-label={label} className="flex flex-col gap-2">
								<h3 className="font-cute text-xl">{label}</h3>
								<div className="grid grid-cols-2 gap-2.5">
									{Object.entries(tabs).map(([tab, { label, icon }]) => (
										<Link
											key={tab}
											to={to}
											params={{ tab }}
											onClick={() => setMore(false)}
											className="flex h-15 items-center gap-2 rounded-3xl bg-sky px-3.5 font-cute text-lg"
										>
											<Icon name={icon} size={38} />
											{label}
										</Link>
									))}
								</div>
							</section>
						))}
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
	return (
		<div className="flex md:h-dvh">
			<nav
				aria-label="后台"
				className="flex w-49 shrink-0 flex-col overflow-y-auto px-3.5 py-4 [scrollbar-width:none] max-md:hidden"
			>
				<Thumb className="rounded-[18px] bg-[light-dark(#fff,#4d4266)] shadow-[0_6px_12px_-5px_var(--shade)]" />
				<img src={logo} alt="MofuBot" width={174} height={68} className="-ml-0.5 mb-1 max-w-none shrink-0" />
				{PAGES.map(({ to, label, icon, ...rest }) => (
					<Link
						key={to}
						to={to}
						params={FIRST}
						activeProps={{}}
						aria-current={to === page ? "page" : undefined}
						className={cn(
							"relative flex h-11.5 shrink-0 items-center gap-2 rounded-[18px] px-2 font-cute text-lg transition-colors not-aria-[current=page]:hover:bg-card/50",
							"gap" in rest && "mt-3.5",
						)}
					>
						<Icon name={icon} size={42} className="wiggle -rotate-5" />
						{label}
					</Link>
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
