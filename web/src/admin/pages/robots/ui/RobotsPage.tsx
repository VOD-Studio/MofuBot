import { Link, Navigate, useBlocker, useNavigate, useParams } from "@tanstack/react-router";
import { type ReactNode, Suspense, useState } from "react";
import { everyone, isOwn, personaOf, working } from "#admin/entities/persona/lib/library.ts";
import type { Persona, PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import { surfaces } from "#admin/entities/plugin/lib/apps.ts";
import type { Plugin } from "#admin/entities/plugin/model/types.ts";
import { Inset } from "#admin/entities/plugin/ui/Screen.tsx";
import { change, useData } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { SaveBar } from "#admin/shared/ui/dialog.tsx";
import { Hint, Loading } from "#admin/shared/ui/display.tsx";
import { ask, toast } from "#admin/shared/ui/feedback.tsx";
import { Face, Icon } from "#admin/shared/ui/icon.tsx";
import { Page } from "#admin/shared/ui/page.tsx";
import { Tabs } from "#admin/shared/ui/tabs.tsx";
import { StickersTab } from "#admin/widgets/stickers/ui/StickersTab.tsx";
import { cardPreferences, personaDetailsTooLong } from "../lib/card.ts";
import { sameCard } from "../lib/files.ts";
import { NEW, type TabId, tabOf } from "../model/tabs.ts";
import { AddRobot } from "./AddRobot.tsx";
import { Diary, Memory } from "./AtSites.tsx";
import { PersonaStickerGroups } from "./PersonaStickerGroups.tsx";
import { Profile } from "./Profile.tsx";
import { Voice } from "./Voice.tsx";

const TABS: Record<TabId, { label: string }> = {
	profile: { label: "资料" },
	voice: { label: "声音" },
	stickers: { label: "表情包" },
	memory: { label: "记忆" },
	diary: { label: "日记" },
};

/** 正在看的机器人，以及还没有保存的改动 */
export interface Editing {
	/** 改过之后的样子 */
	value: Persona;
	/** 保存过的样子，新的没有 */
	saved?: Persona;
	own: boolean;
	dirty: boolean;
	onChange: (patch: Partial<Persona>) => void;
	onSave: () => Promise<unknown>;
	/** 放弃改动，去看另一个，省略时去看默认的 */
	onLeave: (to?: { draft: Persona }) => Promise<unknown>;
}

const empty = (library: PersonaLibrary): Persona => ({
	id: "",
	name: "",
	identity: "",
	style: "",
	greeting: "",
	state_chance: library.default.state_chance,
	sticker_chance: library.default.sticker_chance,
});

export function RobotsPage() {
	const { tab: chosen, robot: id } = useParams({ from: "/robots/{-$tab}/{-$robot}" });
	const library = useData<PersonaLibrary>("personas");
	const navigate = useNavigate();
	const language = useLanguage();
	const { plugins } = useData<{ plugins: Plugin[] }>("plugins");
	// 插件加的栏目，编号里有点，不会和自带的重名
	const extra = new Map(
		surfaces(plugins, language)
			.filter((s) => s.at === "robot.tab")
			.map((s) => [`${s.plugin.manifest.id}.${s.id}`, s]),
	);
	const tab = chosen && extra.has(chosen) ? chosen : tabOf(chosen);
	/** 改过还没有保存的，键是编号。在几个之间切换时都留着 */
	const [drafts, setDrafts] = useState<Record<string, Persona>>({});
	const [adding, setAdding] = useState(false);
	const drop = (key: string) => setDrafts(({ [key]: _, ...rest }) => rest);
	useBlocker({
		shouldBlockFn: async ({ next }) => !next.pathname.startsWith("/robots") && !(await ask("还没保存的改动会丢掉，继续？")),
		disabled: Object.keys(drafts).length === 0,
		enableBeforeUnload: false,
	});
	const busy = working(library);
	const robot = id || busy[0]?.id || library.default.id;
	const known = everyone(library).find((p) => p.id === robot);
	if (!known && robot !== NEW) return <Navigate to="/robots/{-$tab}/{-$robot}" params={{ tab, robot: undefined }} replace />;
	const go = (to: string, replace = false) =>
		navigate({ to: "/robots/{-$tab}/{-$robot}", params: { tab: to === NEW ? "profile" : tab, robot: to }, replace });
	const value = drafts[robot] ?? known ?? empty(library);
	const own = isOwn(library, robot);
	const editing: Editing = {
		value,
		saved: known,
		own,
		dirty: robot in drafts,
		onChange: (patch) => setDrafts((now) => ({ ...now, [robot]: { ...(now[robot] ?? value), ...patch } })),
		onSave: async () => {
			if (!value.name.trim()) throw new Error("先给它起个名字");
			if (personaDetailsTooLong(value)) throw new Error("幽默与创意、熟悉过程各最多 500 字");
			if (known && !own && sameCard(value, known)) {
				await change("PUT", `personas/${encodeURIComponent(known.id)}/voices`, { voices: value.voice_ids ?? {} });
				return drop(robot);
			}
			// 自带的改过之后另存一份，由另存的这份接着接待，否则改了也看不到变化
			const replaces = known && !own && busy.includes(known) ? known.id : "";
			const card = { ...value, ...cardPreferences(value) };
			const stored = await change<Persona>("PUT", "personas", own ? card : { ...card, id: "", replaces });
			if (known && !own) toast(replaces ? "另存了一份，已经换成它接待" : "另存了一份，自带的那个没有变");
			drop(robot);
			if (stored.id !== robot) await go(stored.id, true);
		},
		onLeave: async (to) => {
			drop(robot);
			if (to) await start(to.draft);
			else await navigate({ to: "/robots/{-$tab}/{-$robot}", params: { tab: undefined, robot: undefined }, replace: true });
		},
	};
	const start = async (draft: Persona = empty(library)) => {
		if (NEW in drafts && !(await ask("还没保存的新机器人会换掉，继续？"))) return;
		setAdding(false);
		setDrafts((now) => ({ ...now, [NEW]: { ...draft, id: "" } }));
		await go(NEW);
	};
	// 正在接待的和自己的一直显示，其余自带的点到才出现
	const near = [...new Set([...busy, ...library.personas, ...(known ? [known] : [])])].filter((p) => p.id !== robot);
	const bodies: Record<string, () => ReactNode> = {
		...Object.fromEntries(
			[...extra].map(([key, s]) => [
				key,
				// 没保存过的机器人还没有编号
				() =>
					robot === NEW ? (
						<Hint>先保存这个机器人。</Hint>
					) : (
						<Inset key={robot} plugin={s.plugin.manifest.id} ui={s.id} title={s.title} view={s.view} context={{ robot }} />
					),
			]),
		),
		profile: () => <Profile editing={editing} />,
		voice: () => <Voice editing={editing} />,
		stickers: () => (
			<StickersTab foot={<SaveBar dirty={editing.dirty} onSave={editing.onSave} />}>
				<PersonaStickerGroups
					value={value.sticker_groups ?? []}
					onChange={(sticker_groups) => editing.onChange({ sticker_groups })}
				/>
			</StickersTab>
		),
		memory: () => <Memory robot={value} />,
		diary: () => <Diary robot={value} />,
	};
	return (
		<Page
			title={value.name || "新的机器人"}
			view={`${robot}/${tab}`}
			back={<Face src={value.avatar} name={value.name} className="size-13 shrink-0" />}
			badge={
				<div className="flex max-w-1/2 shrink-0 items-center gap-2">
					{near.length > 0 && (
						<nav aria-label="别的机器人" className="flex min-w-0 items-center gap-2 overflow-x-auto py-1 [scrollbar-width:none]">
							{near.map((p) => (
								<Link
									key={p.id}
									to="/robots/{-$tab}/{-$robot}"
									params={{ tab, robot: p.id }}
									aria-label={p.name}
									title={p.name}
									activeProps={{}}
									className="shrink-0 rounded-full transition-transform duration-300 ease-spring hover:-rotate-6 hover:scale-110"
								>
									<Face src={p.avatar} name={p.name} className="size-11" />
								</Link>
							))}
						</nav>
					)}
					<button
						type="button"
						aria-label="加一个机器人"
						title="加一个机器人"
						onClick={() => setAdding(true)}
						className="grid size-11 shrink-0 place-items-center rounded-2xl transition-colors hover:bg-sky"
					>
						<Icon name="add" size={28} className="wiggle" />
					</button>
				</div>
			}
			tabs={
				<Tabs
					label="机器人的栏目"
					value={tab}
					items={{ ...TABS, ...Object.fromEntries([...extra].map(([key, s]) => [key, { label: s.title }])) }}
					link={(next) => ({ to: "/robots/{-$tab}/{-$robot}", params: { tab: next, robot } })}
				/>
			}
		>
			<Suspense key={`${robot}/${tab}`} fallback={<Loading />}>
				{bodies[tab]?.()}
			</Suspense>
			{adding && (
				<AddRobot
					library={library}
					blank={empty(library)}
					onClose={() => setAdding(false)}
					onStart={start}
					onOpen={async (p) => {
						setAdding(false);
						await go(personaOf(library, p).id);
					}}
				/>
			)}
		</Page>
	);
}
