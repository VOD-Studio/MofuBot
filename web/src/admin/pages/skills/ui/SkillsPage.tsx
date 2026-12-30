import { useParams } from "@tanstack/react-router";
import { type ComponentType, Suspense } from "react";
import { Loading } from "#admin/shared/ui/display.tsx";
import { Page } from "#admin/shared/ui/page.tsx";
import { Tabs } from "#admin/shared/ui/tabs.tsx";
import { AgentsTab } from "#admin/widgets/agents/ui/AgentsTab.tsx";
import { CommandsTab } from "#admin/widgets/commands/ui/CommandsTab.tsx";
import { ModelsTab } from "#admin/widgets/models/ui/ModelsTab.tsx";
import { PluginsTab } from "#admin/widgets/plugins/ui/PluginsTab.tsx";
import { SkillsTab } from "#admin/widgets/skills/ui/SkillsTab.tsx";
import { ToolsTab } from "#admin/widgets/tools/ui/ToolsTab.tsx";
import { type TabId, tabOf } from "../model/tabs.ts";

const TABS: Record<TabId, { label: string; Tab: ComponentType }> = {
	models: { label: "模型", Tab: ModelsTab },
	tools: { label: "联网与工具", Tab: ToolsTab },
	agents: { label: "智能体", Tab: AgentsTab },
	guides: { label: "技能", Tab: SkillsTab },
	commands: { label: "指令", Tab: CommandsTab },
	plugins: { label: "插件", Tab: PluginsTab },
};

export function SkillsPage() {
	const tab = tabOf(useParams({ from: "/skills/{-$tab}" }).tab);
	const { Tab } = TABS[tab];
	return (
		<Page
			title="能力"
			view={tab}
			tabs={
				<Tabs label="能力的栏目" value={tab} items={TABS} link={(next) => ({ to: "/skills/{-$tab}", params: { tab: next } })} />
			}
		>
			<Suspense key={tab} fallback={<Loading />}>
				<Tab />
			</Suspense>
		</Page>
	);
}
