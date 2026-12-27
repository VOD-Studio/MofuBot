import { getRouteApi, Link, useNavigate } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { usePlaces } from "#admin/entities/place/model/usePlaces.ts";
import { iconOf } from "#admin/entities/platform/lib/platform.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Icon, type IconName, Tape } from "#admin/shared/ui/icon.tsx";
import { Card, Detail, Page } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { pickTone, toneAt } from "#admin/shared/ui/tone.ts";
import { AddPlatform } from "./AddPlatform.tsx";
import { AddSite } from "./AddSite.tsx";
import { AddTelegram } from "./AddTelegram.tsx";
import { Back } from "./Back.tsx";

const route = getRouteApi("/channels/new/{-$kind}");

export function AddPage() {
	const { kind: chosen } = route.useParams();
	const { robot: wanted } = route.useSearch();
	const navigate = useNavigate();
	const { kinds, sites, places, library } = usePlaces();
	const kind = kinds.find((k) => k.id === chosen);
	const robot = wanted || library.default.id;
	return (
		<Page title="加一个地方" back={<Back />}>
			<Columns className="lg:grid-cols-[minmax(0,1fr)_24rem] 2xl:grid-cols-[minmax(0,1fr)_30rem]">
				<Column>
					<Card title="现在就能用">
						<ul className="grid grid-cols-2 gap-3 pt-2 sm:grid-cols-[repeat(auto-fill,minmax(13rem,1fr))] sm:gap-3.5">
							<Kind icon="site" label="网站" on={!kind} tone={5} robot={wanted}>
								懂内容，能办事
							</Kind>
							{kinds.map((k, i) => (
								<Kind key={k.id} id={k.id} icon={iconOf(k.id)} label={k.label} on={k === kind} tone={i + 1} robot={wanted}>
									{k.brief}
								</Kind>
							))}
						</ul>
					</Card>
				</Column>
				<Detail
					title={kind?.label ?? "网站"}
					view={kind?.id ?? "site"}
					open={chosen !== undefined}
					onClose={() =>
						navigate({ to: "/channels/new/{-$kind}", params: { kind: undefined }, search: { robot: wanted }, replace: true })
					}
				>
					{kind?.id === "telegram" ? (
						<AddTelegram
							kind={kind}
							sites={sites}
							platforms={places.flatMap(({ platform }) => platform ?? [])}
							library={library}
							robot={robot}
						/>
					) : kind ? (
						<AddPlatform key={kind.id} kind={kind} sites={sites} library={library} robot={robot} />
					) : (
						<AddSite library={library} robot={robot} />
					)}
				</Detail>
			</Columns>
		</Page>
	);
}

const Kind = ({
	id = "site",
	icon,
	label,
	on,
	tone,
	robot,
	children,
}: {
	id?: string;
	icon: IconName;
	label: string;
	on: boolean;
	tone: number;
	robot?: string;
	children: ReactNode;
}) => (
	<li className="relative">
		{on && <Tape width={64} left="calc(50% - 32px)" className="z-1" />}
		<Link
			to="/channels/new/{-$kind}"
			params={{ kind: id }}
			search={{ robot }}
			replace
			resetScroll={false}
			activeProps={{}}
			aria-current={on ? "true" : undefined}
			className={cn("flex h-36 flex-col items-start justify-between rounded-[28px] p-4.5", pickTone(toneAt(tone), on))}
		>
			<Icon name={icon} size={48} className="wiggle" />
			<span>
				<span className="block font-cute text-lg/6.5">{label}</span>
				<span className="line-clamp-2 text-mut text-sm">{children}</span>
			</span>
		</Link>
	</li>
);
