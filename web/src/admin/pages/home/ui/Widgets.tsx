import { useState } from "react";
import { arranged, raised, type Surface, surfaces, toggled } from "#admin/entities/plugin/lib/apps.ts";
import { type Plugin, SHELF, type Shelf } from "#admin/entities/plugin/model/types.ts";
import { Inset } from "#admin/entities/plugin/ui/Screen.tsx";
import { amend, useData } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuTrigger,
} from "#admin/shared/ui/base/dropdown-menu.tsx";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { report } from "#admin/shared/ui/feedback.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Card, HeadActions } from "#admin/shared/ui/page.tsx";
import { TONES, type Tone } from "#admin/shared/ui/tone.ts";

const CYCLE: Tone[] = ["lilac", "pink", "sky", "lemon", "mint", "peach"];
const save = (edit: (cards: string[]) => string[]) =>
	amend<Shelf>(SHELF, (now) => ({ ...now, cards: edit(now.cards) }), { cacheResponse: true });

/** 插件的小组件，由管理员自己加。一个也没有时什么都不显示 */
export function Widgets() {
	const language = useLanguage();
	const { plugins } = useData<{ plugins: Plugin[] }>("plugins");
	const { cards } = useData<Shelf>(SHELF);
	const [adding, setAdding] = useState(false);
	const all = surfaces(plugins, language).filter((s) => s.at === "overview.card");
	const shown = arranged(
		all.filter((s) => cards.includes(s.key)),
		cards,
	);
	const rest = all.filter((s) => !cards.includes(s.key));
	if (all.length === 0) return null;
	return (
		<>
			{rest.length > 0 && (
				<HeadActions>
					<Button onClick={() => setAdding(!adding)}>{adding ? "加好了" : "加小组件"}</Button>
				</HeadActions>
			)}
			{shown.length > 0 && (
				<ul aria-label="小组件" className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,18rem),1fr))] gap-5">
					{shown.map((s, i) => (
						<Widget
							key={s.key}
							surface={s}
							tone={CYCLE[i % CYCLE.length] ?? "sky"}
							onRaise={
								i > 0
									? () =>
											save(() =>
												raised(
													shown.map((v) => v.key),
													s.key,
												),
											)
									: undefined
							}
						/>
					))}
				</ul>
			)}
			{adding && rest.length > 0 && (
				<Card tone="off" title="还可以加">
					<ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,17rem),1fr))] gap-3">
						{rest.map((s) => (
							<li key={s.key} className="flex min-h-18 items-center gap-3.5 rounded-[26px] bg-paper py-2 pr-2.5 pl-4">
								<Icon name={s.icon} size={42} />
								<span className="min-w-0 flex-1">
									<span className="block truncate font-cute text-[18px]/6.5">{s.title}</span>
									<span className="block truncate text-mut text-sm">{`来自 ${s.plugin.manifest.name}`}</span>
								</span>
								<Mini
									icon="add"
									label={`加上 ${s.title}`}
									className="hover:bg-off"
									onClick={() => save((now) => toggled(now, s.key, true))}
								/>
							</li>
						))}
					</ul>
				</Card>
			)}
		</>
	);
}

function Widget({ surface: s, tone, onRaise }: { surface: Surface; tone: Tone; onRaise?: () => Promise<unknown> }) {
	const run = (act: () => Promise<unknown>) => () => void act().catch(report);
	return (
		<li className={cn("flex min-h-52 min-w-0 flex-col gap-3 rounded-4xl p-5 [--field:var(--paper)]", TONES[tone])}>
			<div className="flex items-center gap-3">
				<Icon name={s.icon} size={42} />
				<h2 className="min-w-0 flex-1 truncate font-cute text-[21px]/7">{s.title}</h2>
				<DropdownMenu>
					<DropdownMenuTrigger
						aria-label={`${s.title} 的更多操作`}
						className="grid size-11 shrink-0 place-items-center rounded-2xl transition-colors hover:bg-paper data-[state=open]:bg-paper"
					>
						<svg aria-hidden="true" width="20" height="6" viewBox="0 0 20 6" fill="currentColor">
							<circle cx="3" cy="3" r="2.4" />
							<circle cx="10" cy="3" r="2.4" />
							<circle cx="17" cy="3" r="2.4" />
						</svg>
					</DropdownMenuTrigger>
					<DropdownMenuContent>
						{onRaise && <DropdownMenuItem onSelect={run(onRaise)}>往前挪</DropdownMenuItem>}
						<DropdownMenuItem onSelect={run(() => save((now) => toggled(now, s.key, false)))}>从概览拿掉</DropdownMenuItem>
					</DropdownMenuContent>
				</DropdownMenu>
			</div>
			<Inset plugin={s.plugin.manifest.id} ui={s.id} title={s.title} view={s.view} compact />
		</li>
	);
}
