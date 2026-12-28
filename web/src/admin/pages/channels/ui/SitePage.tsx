import { Navigate, useParams } from "@tanstack/react-router";
import { type ComponentType, Suspense } from "react";
import { type Site, siteName } from "#admin/entities/site/model/types.ts";
import { Connected } from "#admin/entities/site/ui/Connected.tsx";
import { useData } from "#admin/shared/api/query.ts";
import { Loading } from "#admin/shared/ui/display.tsx";
import { Page } from "#admin/shared/ui/page.tsx";
import { Tabs } from "#admin/shared/ui/tabs.tsx";
import { ContentTab } from "#admin/widgets/site-content/ui/ContentTab.tsx";
import { DiagnosticsTab } from "#admin/widgets/site-diagnostics/ui/DiagnosticsTab.tsx";
import { FunctionsTab } from "#admin/widgets/site-functions/ui/FunctionsTab.tsx";
import { GrantsTab } from "#admin/widgets/site-grants/ui/GrantsTab.tsx";
import { LookTab } from "#admin/widgets/site-look/ui/LookTab.tsx";
import { SettingsTab } from "#admin/widgets/site-settings/ui/SettingsTab.tsx";
import { type TabId, tabOf } from "../model/tabs.ts";
import { Back } from "./Back.tsx";

const TABS: Record<TabId, { label: string; Tab: ComponentType<{ base: string; site: Site }> }> = {
	settings: { label: "设置", Tab: SettingsTab },
	look: { label: "外观", Tab: LookTab },
	functions: { label: "功能", Tab: FunctionsTab },
	grants: { label: "权限", Tab: GrantsTab },
	content: { label: "内容检索", Tab: ContentTab },
	diagnostics: { label: "诊断", Tab: DiagnosticsTab },
};

export function SitePage() {
	const { site: id, tab: chosen } = useParams({ from: "/channels/site/$site/{-$tab}" });
	const { sites } = useData<{ sites: Site[] }>("sites", () => 10_000);
	const site = sites.find((s) => s.id === id);
	const wanted = tabOf(chosen);
	if (!site) return <Navigate to="/channels" replace />;
	// 网站没有和别的网站互通时，没有权限可以申请
	const { grants, ...rest } = TABS;
	const items = (site.hello.grants ? TABS : rest) as typeof TABS;
	const tab = wanted in items ? wanted : "settings";
	const { Tab } = TABS[tab];
	return (
		<Page
			title={siteName(site)}
			view={tab}
			back={<Back />}
			badge={<Connected site={site} />}
			actions={
				<Tabs
					label="网站的栏目"
					value={tab}
					items={items}
					link={(next) => ({ to: "/channels/site/$site/{-$tab}", params: { site: id, tab: next } })}
				/>
			}
		>
			<Suspense key={`${id}/${tab}`} fallback={<Loading />}>
				<Tab base={`sites/${id}`} site={site} />
			</Suspense>
		</Page>
	);
}
