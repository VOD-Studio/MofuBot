import { getRouteApi, Link, useNavigate } from "@tanstack/react-router";
import { type ReactNode, Suspense } from "react";
import type { Persona } from "#admin/entities/persona/model/types.ts";
import { type Place, usePlaces } from "#admin/entities/place/model/usePlaces.ts";
import type { Site } from "#admin/entities/site/model/types.ts";
import { SitePicker } from "#admin/entities/site/ui/SitePicker.tsx";
import { Empty, Loading } from "#admin/shared/ui/display.tsx";
import { JournalTab } from "#admin/widgets/journal/ui/JournalTab.tsx";
import { MemoryTab } from "#admin/widgets/memories/ui/MemoryTab.tsx";
import { NEW } from "../model/tabs.ts";

const route = getRouteApi("/robots/{-$tab}/{-$robot}");

/** 记忆和日记归在网站下面，待在几个网站时选一个来看 */
function AtSite({ sites, children }: { sites: Site[]; children: (site: Site) => ReactNode }) {
	const params = route.useParams();
	const { site: chosen } = route.useSearch();
	const navigate = useNavigate();
	const site = sites.find((s) => s.id === chosen) ?? sites[0];
	if (!site) return null;
	return (
		<>
			<SitePicker
				sites={sites}
				value={site}
				onPick={(id) => navigate({ to: "/robots/{-$tab}/{-$robot}", params, search: { site: id }, replace: true })}
			/>
			<Suspense key={site.id} fallback={<Loading />}>
				{children(site)}
			</Suspense>
		</>
	);
}

const sitesOf = (places: Place[]) => [...new Map(places.map((p) => [p.site.id, p.site])).values()];

const Idle = ({ robot, children }: { robot: string; children: ReactNode }) => (
	<Empty title="还没有上班">
		{children}
		<Link to="/robots/{-$tab}/{-$robot}" params={{ tab: "profile", robot }} className="mt-3 block underline underline-offset-4">
			去选一个地方
		</Link>
	</Empty>
);

export function Memory({ robot }: { robot: Persona }) {
	const here = usePlaces().places.filter((p) => p.robot.id === robot.id);
	if (here.length === 0) return <Idle robot={robot.id || NEW}>它去了哪个地方，就会记住那里聊过的事。</Idle>;
	return (
		<AtSite sites={sitesOf(here)}>
			{(site) => <MemoryTab base={`sites/${site.id}`} places={here.filter((p) => p.site.id === site.id).map((p) => p.id)} />}
		</AtSite>
	);
}

export function Diary({ robot }: { robot: Persona }) {
	const here = usePlaces().places.filter((p) => p.robot.id === robot.id && !p.platform);
	if (here.length === 0) return <Idle robot={robot.id || NEW}>日记和动态发在网站上，由接待那个网站的机器人来写。</Idle>;
	return <AtSite sites={sitesOf(here)}>{(site) => <JournalTab base={`sites/${site.id}`} />}</AtSite>;
}
