import { Link, type LinkProps } from "@tanstack/react-router";
import { type ReactNode, useState } from "react";
import type { ModelConfig } from "#admin/entities/model/model/types.ts";
import { moodOf, working } from "#admin/entities/persona/lib/library.ts";
import { type Place, usePlaces } from "#admin/entities/place/model/usePlaces.ts";
import { PlaceIcon } from "#admin/entities/place/ui/PlaceIcon.tsx";
import { PlaceLink } from "#admin/entities/place/ui/PlaceLink.tsx";
import { useData } from "#admin/shared/api/query.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { ButtonLink } from "#admin/shared/ui/button.tsx";
import { Hint, Tag } from "#admin/shared/ui/display.tsx";
import { Face, Icon, type IconName, Tape } from "#admin/shared/ui/icon.tsx";
import { Card, Page } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { TONES, toneAt } from "#admin/shared/ui/tone.ts";
import { dayOf, lastDays, sum, WEEK } from "#admin/widgets/usage/lib/usage.ts";
import { USAGE, type UsageRow } from "#admin/widgets/usage/model/types.ts";
import { number, when, yuan } from "#common/format.ts";
import { OVERVIEW, type Overview, type OverviewEvent } from "../model/types.ts";
import { Start } from "./Start.tsx";
import { Widgets } from "./Widgets.tsx";

/** 选过“先看看后台”之后不再显示三步 */
const SKIPPED = "mofubot:skipped";

export function HomePage() {
	const models = useData<ModelConfig>("models");
	const { places } = usePlaces({ live: true });
	const [skipped, setSkipped] = useState(() => localStorage.getItem(SKIPPED) !== null);
	const talks = (models.routes.chat ?? []).length > 0;
	// 打开时没有配好就一直显示，配好最后一步不会突然换成另一个页面
	const [starting] = useState(!talks || places.length === 0);
	if (starting && !skipped)
		return (
			<Start
				data={models}
				onSkip={() => {
					localStorage.setItem(SKIPPED, "1");
					setSkipped(true);
				}}
			/>
		);
	return <Today places={places} talks={talks} />;
}

function Today({ places, talks }: { places: Place[]; talks: boolean }) {
	const { said, pending, recent } = useData<Overview>(OVERVIEW, () => 30_000);
	return (
		<Page
			title="概览"
			actions={
				<ButtonLink to="/channels/new/{-$kind}" params={{ kind: undefined }}>
					加一个地方
				</ButtonLink>
			}
		>
			<Columns className="lg:grid-cols-[minmax(0,1fr)_20rem] 2xl:grid-cols-[minmax(0,1fr)_24rem]">
				<Column className="gap-7">
					<Robots places={places} said={said} />
					<Widgets />
					<div className="flex flex-col lg:hidden">
						<Todo places={places} talks={talks} pending={pending} />
					</div>
					<Card title="都在哪些地方" actions={<More to="/channels">全部渠道</More>}>
						{places.length === 0 && <Hint>还没有地方可去，点“加一个地方”给它找一个。</Hint>}
						<ul className="grid grid-cols-1 gap-3 md:grid-cols-2">
							{places.map((p, i) => (
								<li key={p.id} className="enter" style={{ "--i": i }}>
									<PlaceLink
										place={p}
										className={cn(
											"flex min-h-22 items-center gap-3.5 rounded-[30px] px-4 py-3 transition-transform duration-400 ease-spring hover:-translate-y-0.5",
											TONES[p.state.tone === "off" ? "off" : toneAt(i + 5)],
										)}
									>
										<PlaceIcon place={p} />
										<span className="min-w-0 flex-1">
											<span className="block truncate font-cute text-[19px]/7">{p.name}</span>
											<span className="block truncate text-mut text-sm">
												{said[p.id] ? `${p.type}，今天 ${number(said[p.id] ?? 0)} 句` : `${p.type}，今天没说话`}
											</span>
										</span>
										<Tag tone={p.state.tone === "off" ? "paper" : p.state.tone}>{p.state.label}</Tag>
									</PlaceLink>
								</li>
							))}
						</ul>
					</Card>
					<Card
						title="刚才"
						actions={
							<More to="/talks/{-$tab}" params={{ tab: "traces" }}>
								回答过程
							</More>
						}
					>
						{recent.length === 0 && <Hint>它做过的事会出现在这里。</Hint>}
						<ul className="flex flex-col gap-1">
							{recent.map((e, i) => (
								<Event key={`${e.at}${i}`} event={e} place={places.find((p) => p.id === e.place)} />
							))}
						</ul>
					</Card>
				</Column>
				<Column className="gap-7">
					<div className="flex flex-col max-lg:hidden">
						<Todo places={places} talks={talks} pending={pending} />
					</div>
					<Spent />
				</Column>
			</Columns>
		</Page>
	);
}

const More = ({ children, ...link }: { children: ReactNode } & Pick<LinkProps, "to" | "params">) => (
	<Link {...link} className="rounded-lg py-2 font-cute text-mut underline underline-offset-4">
		{children}
	</Link>
);

/** 今天说话最多的机器人，其他的排在旁边 */
function Robots({ places, said }: { places: Place[]; said: Record<string, number> }) {
	const { library } = usePlaces();
	const saidBy = (id: string) => places.filter((p) => p.robot.id === id).reduce((n, p) => n + (said[p.id] ?? 0), 0);
	const list = working(library).sort((a, b) => saidBy(b.id) - saidBy(a.id));
	const [first = library.default, ...others] = list;
	const mood = moodOf(library, first.id);
	const total = saidBy(first.id);
	return (
		<section
			aria-label="机器人"
			className="relative flex flex-wrap items-center gap-x-6 gap-y-4 rounded-4xl bg-pink p-5 sm:px-6.5"
		>
			<Tape left={150} />
			<Face src={first.avatar} name={first.name} className="size-20 sm:size-26" />
			<div className="min-w-0 flex-1 basis-48">
				<h2 className="wrap-anywhere font-cute text-[27px]/9">{first.name}</h2>
				<p className="wrap-anywhere text-mut">
					{mood ? `${mood}。` : "现在心情平静。"}
					{total > 0 ? `今天说了 ${number(total)} 句。` : "今天还没说过话。"}
				</p>
				{others.length > 0 && (
					<div className="mt-2.5 flex flex-wrap items-center gap-2">
						<span className="text-mut text-sm">还有</span>
						{others.map((p) => (
							<Link
								key={p.id}
								to="/robots/{-$tab}/{-$robot}"
								params={{ tab: "profile", robot: p.id }}
								aria-label={p.name}
								title={p.name}
								className="rounded-full"
							>
								<Face src={p.avatar} name={p.name} className="wiggle size-11" />
							</Link>
						))}
					</div>
				)}
			</div>
			<ButtonLink
				kind="primary"
				to="/robots/{-$tab}/{-$robot}"
				params={{ tab: "profile", robot: first.id }}
				className="max-sm:w-full"
			>
				{`和${first.name}说话`}
			</ButtonLink>
		</section>
	);
}

/** 需要管理员动手的事，没有时说一声 */
function Todo({ places, talks, pending }: { places: Place[]; talks: boolean; pending: Record<string, number> }) {
	const look =
		"flex h-11 shrink-0 items-center rounded-2xl bg-lemon-deep px-3.5 font-cute transition-transform duration-300 ease-spring hover:-translate-y-0.5";
	const list: { id: string; title: string; hint: string; go: ReactNode }[] = [];
	if (!talks)
		list.push({
			id: "models",
			title: "还没有对话模型",
			hint: "它现在说不了话",
			go: (
				<Link to="/skills/{-$tab}" params={{ tab: "models" }} className={look}>
					去添加
				</Link>
			),
		});
	for (const p of places) {
		// 停用的和还没连过来的不算
		if (p.state.tone === "pink")
			list.push({
				id: p.id,
				title: p.platform ? `${p.name}没连上` : `${p.name}断开了`,
				hint: p.platform ? served(p.platform.status.error ?? "") : "网站没有连着，在那里回不了话",
				go: (
					<PlaceLink place={p} className={look}>
						去看
					</PlaceLink>
				),
			});
		const waiting = pending[p.id] ?? 0;
		if (waiting > 0)
			list.push({
				id: `${p.id}/learned`,
				title: `${number(waiting)} 条新学的说法`,
				hint: `${p.name}，看过才会用`,
				go: (
					<Link
						to="/robots/{-$tab}/{-$robot}"
						params={{ tab: "memory", robot: p.robot.id }}
						search={{ site: p.site.id }}
						className={look}
					>
						去看
					</Link>
				),
			});
	}
	return (
		<Card tone="lemon" tape title="等你处理" className="gap-3!">
			{list.length === 0 && <Hint>都好好的，没有要处理的。</Hint>}
			<ul className="flex flex-col gap-2.5">
				{list.map(({ id, title, hint, go }) => (
					<li key={id} className="flex min-h-16.5 items-center gap-3 rounded-3xl bg-paper py-2 pr-2.5 pl-4">
						<span className="min-w-0 flex-1">
							<span className="wrap-anywhere block">{title}</span>
							<span className="line-clamp-2 text-mut text-sm">{hint}</span>
						</span>
						{go}
					</li>
				))}
			</ul>
		</Card>
	);
}

const ICONS: Record<OverviewEvent["kind"], IconName> = { said: "chat", called: "bolt", diary: "diary", moment: "chat" };
function Event({ event: { kind, room, text, at }, place }: { event: OverviewEvent; place?: Place }) {
	const said = room ? `在${room}说：${text}` : "回了一条私聊";
	const title = { said, called: `用了“${text}”`, diary: `写了日记：${text}`, moment: `发了动态：${text}` }[kind];
	return (
		<li className="flex min-h-15 items-center gap-4">
			<Icon name={ICONS[kind]} size={38} />
			<span className="min-w-0 flex-1">
				<span className="block truncate">{title}</span>
				<span className="block truncate text-mut text-sm">{place ? `${place.name}，${place.robot.name}` : ""}</span>
			</span>
			<time className="shrink-0 text-mut text-sm">{when(at)}</time>
		</li>
	);
}

/** 最近七天每天花了多少，没有价格的按调用次数画 */
function Spent() {
	const rows = useData<{ usage: UsageRow[] | null }>(USAGE).usage ?? [];
	const days = lastDays(WEEK);
	const cost = sum(
		rows.filter((r) => days.includes(r.day)),
		"cost",
	);
	const bars = days.map((day) => {
		const list = rows.filter((r) => r.day === day);
		return { day, value: sum(list, cost > 0 ? "cost" : "calls"), cost: sum(list, "cost"), calls: sum(list, "calls") };
	});
	const most = Math.max(...bars.map((b) => b.value));
	return (
		<Card
			title={`这 ${WEEK} 天花了 ${yuan(cost)}`}
			actions={
				<More to="/system/{-$tab}" params={{ tab: "usage" }}>
					用量
				</More>
			}
		>
			{most === 0 ? (
				<Hint>这几天没有调用过模型。</Hint>
			) : (
				<>
					<ol className="flex h-24 items-end gap-2">
						{bars.map(({ day, value, cost, calls }, i) => {
							const text = `${dayOf(day)}，${yuan(cost)}，${number(calls)} 次`;
							return (
								<li
									key={day}
									title={text}
									className={cn("min-w-0 flex-1 rounded-xl", i === WEEK - 1 ? "bg-hot" : "bg-sky-deep")}
									style={{ height: `${Math.max(8, (value / most) * 100)}%` }}
								>
									<span className="sr-only">{text}</span>
								</li>
							);
						})}
					</ol>
					<div aria-hidden="true" className="flex justify-between text-mut text-sm">
						<span>{dayOf(days[0] ?? "")}</span>
						<span>今天</span>
					</div>
				</>
			)}
		</Card>
	);
}
