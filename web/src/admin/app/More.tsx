import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { Connections } from "#admin/entities/connection/model/types.ts";
import type { ModelConfig } from "#admin/entities/model/model/types.ts";
import type { Plugin } from "#admin/entities/plugin/model/types.ts";
import { useApps } from "#admin/entities/plugin/model/useApps.ts";
import { AppLink } from "#admin/entities/plugin/ui/AppLink.tsx";
import type { LogEntry, ServiceStatus } from "#admin/entities/service/model/types.ts";
import { read } from "#admin/shared/api/query.ts";
import { Icon, type IconName } from "#admin/shared/ui/icon.tsx";
import { type UsageRow, usageOf } from "#admin/widgets/usage/model/types.ts";
import { when, yuan } from "#common/format.ts";

/** 手机底部放不下的页面，直接列出里面的栏目 */
export const MORE = {
	skills: {
		to: "/skills/{-$tab}",
		label: "能力",
		tabs: {
			models: { label: "模型", icon: "model" },
			tools: { label: "联网与工具", icon: "web" },
			agents: { label: "智能体", icon: "program" },
			guides: { label: "技能", icon: "doc" },
			plugins: { label: "插件", icon: "plugin" },
		},
	},
	system: {
		to: "/system/{-$tab}",
		label: "系统",
		tabs: {
			usage: { label: "用量", icon: "usage" },
			logs: { label: "日志", icon: "doc" },
			look: { label: "外观", icon: "paint" },
			care: { label: "维护", icon: "toolbox" },
		},
	},
} as const satisfies Record<string, { to: string; label: string; tabs: Record<string, { label: string; icon: IconName }> }>;

/** 右边的一句现状。只是顺便看看，读不到就空着 */
function useNow<T>(path: string, say: (data: T) => string) {
	const { data } = useQuery({ ...read<T>(path), staleTime: 60_000, meta: { quiet: true } });
	return data && say(data);
}

const today = (at: string) => new Date(at).toDateString() === new Date().toDateString();

function useStates(): Record<string, string | undefined> {
	return {
		models: useNow<ModelConfig>("models", ({ providers }) => `${providers.length} 个来源`),
		tools: useNow<Connections>("connections", ({ status }) => `${status.reduce((n, s) => n + s.tools.length, 0)} 个工具`),
		agents: useNow<Connections>("connections", ({ settings }) => `${settings.agents.filter((a) => a.enabled).length} 个`),
		plugins: useNow<{ plugins: Plugin[] }>("plugins", ({ plugins }) => `${plugins.length} 个`),
		usage: useNow<{ usage: UsageRow[] | null }>(
			usageOf(7),
			({ usage }) => `这 7 天 ${yuan((usage ?? []).reduce((n, r) => n + r.cost, 0))}`,
		),
		logs: useNow<{ entries: LogEntry[] }>("logs?level=error", ({ entries }) => {
			const count = entries.filter((e) => today(e.at)).length;
			return count > 0 ? `今天 ${count} 条出错` : "今天正常";
		}),
		care: useNow<ServiceStatus>("status", ({ backup_at, latest_version }) =>
			latest_version ? `有新版 ${latest_version}` : backup_at ? `${when(backup_at)} 备份过` : "还没有备份过",
		),
	};
}

export function MoreList({ onPick }: { onPick: () => void }) {
	const states = useStates();
	const { any, shown } = useApps();
	const row = "flex min-h-13 items-center gap-2.5 rounded-3xl px-3 py-1 transition-colors hover:bg-sky";
	const groups = Object.values(MORE).map(({ to, label, tabs }) => (
		<section key={to} aria-label={label} className="rounded-4xl bg-off px-1.5 pt-3 pb-1.5">
			<h3 className="mx-3.5 font-cute text-[22px]/7.5">{label}</h3>
			{Object.entries(tabs).map(([tab, { label, icon }]) => (
				<Link key={tab} to={to} params={{ tab }} onClick={onPick} className={row}>
					<Icon name={icon} size={38} />
					<span className="flex-1 font-cute text-lg">{label}</span>
					<span className="text-mut text-sm">{states[tab]}</span>
					<Icon name="next" size={20} />
				</Link>
			))}
		</section>
	));
	if (!any) return groups;
	return [
		...groups,
		<section key="plugin" aria-label="插件应用" className="rounded-4xl bg-off px-1.5 pt-3 pb-1.5">
			<h3 className="mx-3.5 font-cute text-[22px]/7.5">插件应用</h3>
			{shown.map((app) => (
				<AppLink key={app.key} app={app} onClick={onPick} className={row}>
					<Icon name={app.icon} size={38} />
					<span className="min-w-0 flex-1 truncate font-cute text-lg">{app.title}</span>
					<Icon name="next" size={20} />
				</AppLink>
			))}
			<Link to="/apps" onClick={onPick} className={row}>
				<Icon name="plugin" size={38} />
				<span className="min-w-0 flex-1 truncate font-cute text-lg">整理应用</span>
				<Icon name="next" size={20} />
			</Link>
		</section>,
	];
}
