import { Link, Navigate, useParams } from "@tanstack/react-router";
import { Suspense, useEffect, useRef } from "react";
import { type Site, siteName } from "#admin/entities/site/model/types.ts";
import { Connected } from "#admin/entities/site/ui/Connected.tsx";
import { useData } from "#admin/shared/api/query.ts";
import { Loading } from "#admin/shared/ui/display.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Page } from "#admin/shared/ui/page.tsx";
import { Thumb } from "#admin/shared/ui/segment.tsx";
import { CallsTab } from "#admin/widgets/site-calls/ui/CallsTab.tsx";
import { ChatTab } from "#admin/widgets/site-chat/ui/ChatTab.tsx";
import { ContentTab } from "#admin/widgets/site-content/ui/ContentTab.tsx";
import { FunctionsTab } from "#admin/widgets/site-functions/ui/FunctionsTab.tsx";
import { JournalTab } from "#admin/widgets/site-journal/ui/JournalTab.tsx";
import { PlatformsTab } from "#admin/widgets/site-platforms/ui/PlatformsTab.tsx";
import { SettingsTab } from "#admin/widgets/site-settings/ui/SettingsTab.tsx";
import { TracesTab } from "#admin/widgets/site-traces/ui/TracesTab.tsx";

/** needs 是栏目一打开就要的数据，SHARED 之外的都属于这个网站 */
const TABS = {
	settings: { label: "设置", Tab: SettingsTab, needs: ["settings", "personas", "prompts"] },
	chat: { label: "聊天室", Tab: ChatTab, needs: ["rooms", "settings"] },
	platforms: { label: "平台", Tab: PlatformsTab, needs: ["platforms"] },
	journal: { label: "日记", Tab: JournalTab, needs: ["settings", "journal"] },
	functions: { label: "功能", Tab: FunctionsTab, needs: ["functions", "settings"] },
	content: { label: "内容检索", Tab: ContentTab, needs: ["documents"] },
	calls: { label: "调用记录", Tab: CallsTab, needs: ["calls"] },
	traces: { label: "回答过程", Tab: TracesTab, needs: ["settings", "traces"] },
};

const SHARED = new Set(["personas", "prompts"]);

const tabOf = (id = "") => (Object.hasOwn(TABS, id) ? (id as keyof typeof TABS) : "settings");
/** 栏目需要的数据，指向栏目名称时就开始读取 */
export const tabNeeds = (site: string, tab?: string) =>
	TABS[tabOf(tab)].needs.map((name) => (SHARED.has(name) ? name : `sites/${site}/${name}`));

export function SitePage() {
	const { site: id, tab: chosen } = useParams({ from: "/sites/$site/{-$tab}" });
	const { sites } = useData<{ sites: Site[] }>("sites", () => 10_000);
	const tabs = useRef<HTMLElement>(null);
	const site = sites.find((s) => s.id === id);
	const tab = tabOf(chosen);
	// 手机上栏目排不下，让选中的一项露出来
	useEffect(() => {
		const show = () => tabs.current?.querySelector(`[data-tab=${tab}]`)?.scrollIntoView({ block: "nearest", inline: "center" });
		// 路由恢复滚动位置在这之后
		const frame = requestAnimationFrame(show);
		return () => cancelAnimationFrame(frame);
	}, [tab]);
	if (!site) return <Navigate to="/sites" replace />;
	const { Tab } = TABS[tab];
	return (
		<Page
			title={siteName(site)}
			view={tab}
			back={
				<Link
					to="/sites"
					aria-label="全部网站"
					className="-ml-3 grid size-11 shrink-0 place-items-center rounded-2xl transition-colors hover:bg-sky"
				>
					<Icon name="back" size={30} className="wiggle" />
				</Link>
			}
			badge={<Connected site={site} />}
			actions={
				<nav ref={tabs} aria-label="网站的栏目" className="relative flex max-w-full overflow-x-auto [scrollbar-width:none]">
					<Thumb className="rounded-[17px] bg-sun" />
					{Object.entries(TABS).map(([id, { label }]) => (
						<Link
							key={id}
							to="/sites/$site/{-$tab}"
							params={{ site: site.id, tab: id }}
							replace
							resetScroll={false}
							data-tab={id}
							aria-current={id === tab ? "page" : undefined}
							activeProps={{}}
							className="relative h-11 shrink-0 rounded-[17px] px-3.5 font-cute text-[17px]/11 transition-colors not-aria-[current=page]:hover:bg-off aria-[current=page]:text-plum"
						>
							{label}
						</Link>
					))}
				</nav>
			}
		>
			<Suspense key={`${site.id}/${tab}`} fallback={<Loading />}>
				<Tab base={`sites/${site.id}`} site={site} />
			</Suspense>
		</Page>
	);
}
