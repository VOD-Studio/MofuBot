import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { type ReactNode, Suspense } from "react";
import { type Place, usePlaces } from "#admin/entities/place/model/usePlaces.ts";
import type { Site } from "#admin/entities/site/model/types.ts";
import { SitePicker } from "#admin/entities/site/ui/SitePicker.tsx";
import { ButtonLink } from "#admin/shared/ui/button.tsx";
import { Empty, Loading } from "#admin/shared/ui/display.tsx";
import { Page } from "#admin/shared/ui/page.tsx";
import { Tabs } from "#admin/shared/ui/tabs.tsx";
import { CallsTab } from "#admin/widgets/calls/ui/CallsTab.tsx";
import { RoomsTab } from "#admin/widgets/rooms/ui/RoomsTab.tsx";
import { TracesTab } from "#admin/widgets/traces/ui/TracesTab.tsx";
import { type TabId, tabOf } from "../model/tabs.ts";

const TABS: Record<TabId, { label: string; show: (site: Site, places: Place[]) => ReactNode }> = {
	rooms: { label: "聊天室", show: (site, places) => <RoomsTab site={site} places={places} /> },
	traces: { label: "回答过程", show: (site) => <TracesTab base={`sites/${site.id}`} /> },
	calls: { label: "调用记录", show: (site) => <CallsTab base={`sites/${site.id}`} /> },
};
const route = getRouteApi("/talks/{-$tab}");

export function TalksPage() {
	const { tab: chosen } = route.useParams();
	const { site: wanted } = route.useSearch();
	const navigate = useNavigate();
	const { places, sites } = usePlaces();
	const site = sites.find((s) => s.id === wanted) ?? sites[0];
	const tab = tabOf(chosen);
	return (
		<Page
			title="对话"
			view={`${site?.id}/${tab}`}
			badge={
				site && (
					<SitePicker
						sites={sites}
						value={site}
						onPick={(id) => navigate({ to: "/talks/{-$tab}", params: { tab }, search: { site: id }, replace: true })}
					/>
				)
			}
			actions={
				<Tabs
					label="对话的栏目"
					value={tab}
					items={TABS}
					link={(next) => ({ to: "/talks/{-$tab}", params: { tab: next }, search: { site: wanted } })}
				/>
			}
		>
			{site ? (
				<Suspense key={`${site.id}/${tab}`} fallback={<Loading />}>
					{TABS[tab].show(
						site,
						places.filter((p) => p.site.id === site.id),
					)}
				</Suspense>
			) : (
				<Empty title="还没有人和它说过话">
					<p className="mb-4">先给它找一个地方，聊过的都会出现在这里。</p>
					<ButtonLink to="/channels/new/{-$kind}" params={{ kind: undefined }}>
						加一个地方
					</ButtonLink>
				</Empty>
			)}
		</Page>
	);
}
