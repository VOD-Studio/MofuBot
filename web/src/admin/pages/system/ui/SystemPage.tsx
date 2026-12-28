import { useParams } from "@tanstack/react-router";
import { type ComponentType, Suspense } from "react";
import { Loading } from "#admin/shared/ui/display.tsx";
import { Page } from "#admin/shared/ui/page.tsx";
import { Tabs } from "#admin/shared/ui/tabs.tsx";
import { AdminLookTab } from "#admin/widgets/admin-look/ui/AdminLookTab.tsx";
import { CareTab } from "#admin/widgets/care/ui/CareTab.tsx";
import { LogsTab } from "#admin/widgets/logs/ui/LogsTab.tsx";
import { UsageTab } from "#admin/widgets/usage/ui/UsageTab.tsx";
import { type TabId, tabOf } from "../model/tabs.ts";

const TABS: Record<TabId, { label: string; Tab: ComponentType }> = {
	usage: { label: "用量", Tab: UsageTab },
	logs: { label: "日志", Tab: LogsTab },
	look: { label: "外观", Tab: AdminLookTab },
	care: { label: "维护", Tab: CareTab },
};

export function SystemPage() {
	const tab = tabOf(useParams({ from: "/system/{-$tab}" }).tab);
	const { Tab } = TABS[tab];
	return (
		<Page
			title="系统"
			view={tab}
			actions={
				<Tabs label="系统的栏目" value={tab} items={TABS} link={(next) => ({ to: "/system/{-$tab}", params: { tab: next } })} />
			}
		>
			<Suspense key={tab} fallback={<Loading />}>
				<Tab />
			</Suspense>
		</Page>
	);
}
