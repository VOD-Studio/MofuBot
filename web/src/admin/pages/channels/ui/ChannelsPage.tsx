import { type Place, usePlaces } from "#admin/entities/place/model/usePlaces.ts";
import { PlaceIcon } from "#admin/entities/place/ui/PlaceIcon.tsx";
import { PlaceLink } from "#admin/entities/place/ui/PlaceLink.tsx";
import { cn } from "#admin/shared/lib/utils.ts";
import { ButtonLink } from "#admin/shared/ui/button.tsx";
import { Empty, Tag } from "#admin/shared/ui/display.tsx";
import { Face } from "#admin/shared/ui/icon.tsx";
import { Card, Page } from "#admin/shared/ui/page.tsx";
import { Tip } from "#admin/shared/ui/tip.tsx";
import { TONES, toneAt } from "#admin/shared/ui/tone.ts";
import { number } from "#common/format.ts";

export function ChannelsPage() {
	const { places } = usePlaces({ live: true });
	const sites = places.filter((p) => !p.platform);
	const platforms = places.filter((p) => p.platform);
	return (
		<Page
			title="渠道"
			badge={<Tip>一个地方只由一个机器人接待，换人不会丢聊天记录。</Tip>}
			actions={
				<ButtonLink to="/channels/new/{-$kind}" params={{ kind: undefined }} kind="primary">
					加一个地方
				</ButtonLink>
			}
		>
			{places.length === 0 ? (
				<Empty title="还没有地方可去">可以接到自己的网站，也可以接到 QQ、Telegram 或微信。</Empty>
			) : (
				<>
					<Places title="网站" list={sites} />
					{platforms.length > 0 && <Places title="聊天平台" list={platforms} from={sites.length} />}
				</>
			)}
		</Page>
	);
}

/** from 是前面已经有几个，颜色接着排 */
const Places = ({ title, list, from = 0 }: { title: string; list: Place[]; from?: number }) => (
	<Card title={title}>
		<ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,20rem),1fr))] gap-3.5">
			{list.map((p, i) => (
				<li key={p.id} className="enter" style={{ "--i": i }}>
					<PlaceLink
						place={p}
						className={cn(
							"flex h-39 flex-col justify-between rounded-[30px] p-4.5 transition-transform duration-400 ease-spring hover:-translate-y-1 hover:-rotate-[0.4deg]",
							TONES[p.state.tone === "off" ? "off" : toneAt(from + i)],
						)}
					>
						<span className="flex items-center gap-3.5">
							<PlaceIcon place={p} />
							<span className="min-w-0 flex-1">
								<span className="block truncate font-cute text-[21px]/7">{p.name}</span>
								<span className="block truncate text-mut text-sm">{about(p)}</span>
							</span>
						</span>
						<span className="flex items-center gap-2.5">
							<Face src={p.robot.avatar} name={p.robot.name} className="size-9 border-2" />
							<span className="min-w-0 flex-1 truncate">{p.robot.name}</span>
							<Tag tone={p.state.tone === "off" ? "paper" : p.state.tone}>{p.state.label}</Tag>
						</span>
					</PlaceLink>
				</li>
			))}
		</ul>
	</Card>
);

function about({ platform, kind, type, site }: Place) {
	if (!platform || !kind)
		return site.hello.name ? `${number(site.documents)} 篇内容，${number(site.functions)} 项功能` : "还没有连过来";
	const direct = { all: "谁都能私聊", linked: "绑定后能私聊", none: "不回私聊" }[platform.direct];
	return [type, direct, kind.abilities.groups && !platform.groups && "不进群"].filter(Boolean).join("，");
}
