import type { ReactNode } from "react";
import { appsOf, arranged, raised, type Surface, surfaces, toggled } from "#admin/entities/plugin/lib/apps.ts";
import { channelTag } from "#admin/entities/plugin/lib/channels.ts";
import { type Plugin, SHELF, type Shelf } from "#admin/entities/plugin/model/types.ts";
import { AppLink } from "#admin/entities/plugin/ui/AppLink.tsx";
import { amend, useData } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Glyph } from "#admin/shared/tree/glyph.tsx";
import { Button, ButtonLink } from "#admin/shared/ui/button.tsx";
import { Empty, Hint, Tag } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Advanced, Toggle } from "#admin/shared/ui/field.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Card, Page } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { TONES, type Tone } from "#admin/shared/ui/tone.ts";

/** 侧栏最多直接放几个，服务端也会检查 */
const PINNED = 3;
const ROWS: Tone[] = ["sky", "lemon", "mint", "pink", "lilac", "peach"];

const save = (edit: (now: Shelf) => Partial<Shelf>) =>
	amend<Shelf>(SHELF, (now) => ({ ...now, ...edit(now) }), { cacheResponse: true });

/** 插件带来的应用都收在这里，常用的再固定到侧栏 */
export function AppsPage() {
	const language = useLanguage();
	const { plugins } = useData<{ plugins: Plugin[] }>("plugins");
	const shelf = useData<Shelf>(SHELF);
	const apps = appsOf(plugins, shelf, language);
	const shown = apps.filter((a) => !shelf.hidden.includes(a.key));
	const hidden = apps.filter((a) => shelf.hidden.includes(a.key));
	const forUsers = arranged(surfaces(plugins, language, true), shelf.order);
	if (apps.length + forUsers.length === 0)
		return (
			<Page title="插件应用">
				<Empty title="还没有带应用的插件">
					<p className="mb-4">有些插件带着自己的页面，装上并启用以后会出现在这里。</p>
					<ButtonLink to="/skills/{-$tab}" params={{ tab: "plugins" }} search={{ market: true }}>
						去市场看看
					</ButtonLink>
				</Empty>
			</Page>
		);
	return (
		<Page title="插件应用">
			<Columns className={cn(forUsers.length > 0 && "lg:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)]")}>
				<Column className="gap-5">
					<div className="flex flex-wrap items-baseline gap-x-3">
						<h2 className="font-cute text-[22px]/7.5">在后台里用</h2>
						<span className="text-mut">{`侧栏最多固定 ${PINNED} 个`}</span>
					</div>
					{shown.length === 0 && <Hint>现在没有给后台用的应用。</Hint>}
					<ul className="flex max-w-4xl flex-col gap-3.5 empty:hidden">
						{shown.map((app, i) => (
							<Row
								key={app.key}
								app={app}
								tone={ROWS[i % ROWS.length] ?? "sky"}
								pinned={shelf.pinned.includes(app.key)}
								full={shelf.pinned.length >= PINNED}
								onRaise={
									i > 0
										? () =>
												save(() => ({
													order: raised(
														[...shown, ...hidden].map((a) => a.key),
														app.key,
													),
												}))
										: undefined
								}
							/>
						))}
					</ul>
					{hidden.length > 0 && (
						<div className="max-w-4xl">
							<Advanced title={`收起来的 ${hidden.length} 个`}>
								<ul className="flex flex-col gap-1">
									{hidden.map((app) => (
										<li key={app.key} className="flex min-h-13 items-center gap-3">
											<Icon name={app.icon} size={36} />
											<span className="min-w-0 flex-1 truncate font-cute text-lg">{app.title}</span>
											<Button onClick={() => save((now) => ({ hidden: toggled(now.hidden, app.key, false) }))}>放回来</Button>
										</li>
									))}
								</ul>
							</Advanced>
						</div>
					)}
				</Column>
				{forUsers.length > 0 && (
					<Column>
						<Card dotted tape title="给别人用的" hint="从聊天窗口和聊天室打开，个人内容你看不到" className="mt-2">
							<ul className="flex flex-col gap-1.5">
								{forUsers.map((app) => (
									<ForUsers key={app.key} app={app} open={!shelf.closed.includes(app.key)} />
								))}
							</ul>
						</Card>
					</Column>
				)}
			</Columns>
		</Page>
	);
}

/** 只有线条图标的按钮 */
const Small = ({
	icon,
	label,
	on,
	disabled,
	onClick,
}: {
	icon: string;
	label: string;
	on?: boolean;
	disabled?: boolean;
	onClick: () => unknown;
}) => (
	<Button
		kind="plain"
		label={label}
		disabled={disabled}
		onClick={onClick}
		className={cn("w-11 shrink-0 px-0", on ? "bg-sun text-plum hover:bg-sun" : "hover:bg-paper", disabled && "opacity-30")}
	>
		<Glyph name={icon} size={24} />
	</Button>
);

function Row({
	app,
	tone,
	pinned,
	full,
	onRaise,
}: {
	app: Surface;
	tone: Tone;
	pinned: boolean;
	full: boolean;
	onRaise?: () => unknown;
}) {
	const limit = channelTag(app.plugin.manifest.channels);
	return (
		<li
			className={cn("flex min-h-19 items-center gap-2 rounded-[28px] pr-4 max-sm:flex-wrap max-sm:pb-2 max-sm:pl-3", TONES[tone])}
		>
			<AppLink
				app={app}
				className="flex min-h-19 min-w-0 flex-1 items-center gap-4 rounded-[28px] pl-5 max-sm:basis-full max-sm:pl-2"
			>
				<Icon name={app.icon} size={46} className="wiggle" />
				<span className="min-w-0">
					<span className="flex flex-wrap items-center gap-1.5">
						<span className="truncate font-cute text-[20px]/7">{app.title}</span>
						{limit && <Tag tone="paper">{limit}</Tag>}
					</span>
					<span className="line-clamp-1 text-mut text-sm">{app.about}</span>
				</span>
			</AppLink>
			<span className="grow sm:hidden" />
			<Small
				icon="pin"
				on={pinned}
				label={pinned ? `不再固定 ${app.title}` : `把 ${app.title} 固定到侧栏`}
				onClick={() => {
					if (!pinned && full) return toast(`侧栏已经固定了 ${PINNED} 个，先取下一个`);
					return save((now) => ({ pinned: toggled(now.pinned, app.key, !pinned) }));
				}}
			/>
			<Small icon="up" label={`把 ${app.title} 往上挪`} disabled={!onRaise} onClick={() => onRaise?.()} />
			<Small
				icon="hide"
				label={`收起 ${app.title}`}
				onClick={() =>
					save((now) => ({ hidden: toggled(now.hidden, app.key, true), pinned: toggled(now.pinned, app.key, false) }))
				}
			/>
		</li>
	);
}

const WHERE: Record<string, string> = { "chat.toolbar": "输入框旁", "message.menu": "消息菜单" };
const WHOSE: Record<Surface["audience"], string> = { admin: "", user: "个人", site: "全站", room: "聊天室" };

function ForUsers({ app, open }: { app: Surface; open: boolean }): ReactNode {
	const limit = channelTag(app.plugin.manifest.channels);
	return (
		<li className="flex min-h-18 items-center gap-3.5">
			<Icon name={app.icon} size={42} />
			<span className="min-w-0 flex-1">
				<span className="wrap-anywhere block font-cute text-[19px]/6.5">{app.title}</span>
				<span className="line-clamp-2 text-mut text-sm">{app.about}</span>
			</span>
			{limit && <Tag tone="sky">{limit}</Tag>}
			<Tag tone="paper">{WHERE[app.at] ?? WHOSE[app.audience]}</Tag>
			<Toggle
				aria-label={`给用户打开 ${app.title}`}
				value={open}
				onChange={(on) => save((now) => ({ closed: toggled(now.closed, app.key, !on) }))}
			/>
		</li>
	);
}
