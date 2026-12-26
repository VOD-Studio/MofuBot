import { useState } from "react";
import type { Persona, PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import type { Site } from "#admin/entities/site/model/types.ts";
import { change, useData } from "#admin/shared/api/query.ts";
import { Button, FileButton } from "#admin/shared/ui/button.tsx";
import { SaveBar } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { ask, report, toast } from "#admin/shared/ui/feedback.tsx";
import { Face } from "#admin/shared/ui/icon.tsx";
import { Item, List } from "#admin/shared/ui/list.tsx";
import { Detail, Page } from "#admin/shared/ui/page.tsx";
import { Column, Columns, useWide } from "#admin/shared/ui/scroll.tsx";
import { exportPersona, readCard, readImage, sameCard } from "../lib/files.ts";
import { Idea } from "./Idea.tsx";
import { PersonaFields } from "./PersonaFields.tsx";
import { PersonaTalk } from "./PersonaTalk.tsx";

/** 与服务端的默认值一致 */
export const VOICE_CHANCE = 0.3;

/** 正在编辑的人设。saved 为空表示还没有保存过，builtin 表示保存时另存一份 */
interface Opened {
	key: number;
	saved: Persona | null;
	builtin: boolean;
	draft: Persona;
	dirty: boolean;
}

export function PersonasPage() {
	const data = useData<PersonaLibrary>("personas");
	const { sites } = useData<{ sites: Site[] }>("sites");
	const wide = useWide();
	const [open, setOpen] = useState(false);
	const [now, setNow] = useState<Opened>(() => {
		const first = data.personas[0];
		return first
			? { key: 0, saved: first, builtin: false, draft: first, dirty: false }
			: { key: 0, saved: data.default, builtin: true, draft: data.default, dirty: false };
	});
	const show = async (draft: Persona, from: { saved?: Persona; builtin?: boolean } = {}) => {
		setOpen(true);
		if (from.saved && from.saved.id === now.saved?.id) return;
		if (now.dirty && !(await ask("还没保存的改动会丢掉，继续？"))) return;
		setNow({ key: now.key + 1, saved: from.saved ?? null, builtin: Boolean(from.builtin), draft, dirty: !from.saved });
	};
	const blank: Persona = {
		id: "",
		name: "",
		identity: "",
		style: "",
		greeting: "",
		state_chance: data.default.state_chance,
		sticker_chance: data.default.sticker_chance,
	};
	const patch = (v: Partial<Persona>) => setNow((o) => ({ ...o, draft: { ...o.draft, ...v }, dirty: true }));
	const { draft, saved, builtin } = now;
	const save = async () => {
		if (!draft.name.trim()) throw new Error("先给它起个名字");
		if (builtin && saved && sameCard(draft, saved)) {
			await change("PUT", `personas/${encodeURIComponent(saved.id)}/voices`, { voices: draft.voice_ids ?? {} });
			setNow({ ...now, saved: draft, dirty: false });
			return;
		}
		// 改的是正在当值的内置人设时，由另存的这份接着当值，否则改了也看不到变化
		const replaces = builtin && saved && sites.some((v) => data.on_duty[v.id]?.persona === saved.id) ? saved.id : "";
		const stored = await change<Persona>("PUT", "personas", builtin ? { ...draft, id: "", replaces } : draft);
		if (replaces) toast("另存了一份，已经换成它当值");
		setNow({ key: now.key, saved: stored, builtin: false, draft: stored, dirty: false });
	};
	const mine = saved !== null && !builtin;
	const onDuty = new Set(sites.map((v) => data.on_duty[v.id]?.persona));
	const editor = (
		<section aria-label="编辑人设" className="flex min-w-0 flex-col gap-4.5">
			<Idea
				current={draft}
				onWritten={async (next, fresh) => {
					if (!fresh) return patch(next);
					await show({ ...blank, ...next, id: "" });
				}}
			/>
			<div className="flex items-center gap-4">
				<div className="relative">
					<Face src={draft.avatar} name={draft.name} className="size-20 -rotate-6" />
				</div>
				<div className="min-w-0 flex-1">
					<input
						aria-label="名字"
						placeholder="名字"
						autoComplete="off"
						value={draft.name}
						onChange={(e) => patch({ name: e.currentTarget.value })}
						className="h-12 w-full rounded-2xl bg-transparent px-2 font-cute text-[32px] transition-colors hover:bg-off focus:bg-off"
					/>
					<div className="flex flex-wrap gap-x-1">
						<FileButton
							kind="plain"
							accept="image/png,image/jpeg,image/webp,image/gif"
							onFiles={async ([file]) => file && patch({ avatar: await readImage(file) })}
						>
							换头像
						</FileButton>
						{draft.avatar && (
							<Button kind="plain" onClick={() => patch({ avatar: "" })}>
								用默认的
							</Button>
						)}
						{mine && (
							<>
								<Button kind="plain" onClick={() => show({ ...draft, id: "", name: `${draft.name} 副本` })}>
									复制
								</Button>
								<Button kind="plain" onClick={() => exportPersona(draft)}>
									导出
								</Button>
								<Button
									kind="plain"
									confirm={`删除人设“${saved.name}”？使用它的网站会改用内置人设。`}
									onClick={async () => {
										await change("DELETE", `personas/${saved.id}`);
										setOpen(false);
										setNow({ key: now.key + 1, saved: data.default, builtin: true, draft: data.default, dirty: false });
									}}
								>
									删除
								</Button>
							</>
						)}
					</div>
				</div>
			</div>
			{saved && (
				<ul aria-label="在哪里当值" className="flex flex-col gap-1.5 rounded-3xl bg-off p-2 pl-4.5">
					{sites.map((site) => {
						const duty = data.on_duty[site.id];
						return (
							<li key={site.id} className="flex min-h-11 items-center gap-3">
								<p className="min-w-0 flex-1">
									{duty?.persona === saved.id ? (
										<>
											正在“{site.name}”当值
											<span className="block text-mut text-sm">
												{duty.mood.text ? `现在的心情：${duty.mood.text}` : "现在心情平静"}
											</span>
										</>
									) : (
										<span className="text-mut">没在“{site.name}”当值</span>
									)}
								</p>
								{duty?.persona !== saved.id && (
									<Button
										kind="primary"
										disabled={now.dirty}
										onClick={async () => {
											await change("PUT", `sites/${site.id}/persona`, { persona_id: saved.id });
											toast(`换好了，下一句话就由${saved.name}来说`);
										}}
									>
										让它当值
									</Button>
								)}
							</li>
						);
					})}
				</ul>
			)}
			<PersonaFields key={now.key} value={draft} onChange={patch} />
			{builtin && <Hint>这是内置人设，改过之后会另存一份，正在用它的网站一起换过去。只换音色不用另存。</Hint>}
			<SaveBar dirty={now.dirty} onSave={save} />
		</section>
	);
	const talk = <PersonaTalk key={now.key} sites={sites} persona={draft} />;
	return (
		<Page
			title="人设"
			actions={
				<>
					<FileButton
						accept=".json,.png,application/json,image/png"
						onFiles={async ([file]) => file && show(await readCard(file, blank))}
					>
						导入
					</FileButton>
					<Button icon="add" onClick={() => void show(blank)}>
						新建
					</Button>
				</>
			}
		>
			<Columns
				at="xl"
				className="lg:grid-cols-[14.5rem_minmax(0,1fr)] xl:grid-cols-[14.5rem_minmax(0,1fr)_21rem] 2xl:grid-cols-[16rem_minmax(0,1fr)_30rem]"
			>
				<Column>
					<List label="全部人设">
						{[
							...data.personas.map((p) => ({ p, builtin: false })),
							...[data.default, ...data.presets].map((p) => ({ p, builtin: true })),
						].map(({ p, builtin }) => (
							<Item
								key={p.id}
								media={<Face src={p.avatar} name={p.name} />}
								title={p.name}
								hint={onDuty.has(p.id) ? "当值中" : builtin ? "内置" : "我的"}
								selected={wide ? p.id === saved?.id : open && p.id === saved?.id}
								onClick={() => {
									show(p, { saved: p, builtin }).catch(report);
								}}
							/>
						))}
					</List>
				</Column>
				{wide ? (
					<>
						<Column>{editor}</Column>
						<Column className="lg:max-xl:col-start-2">{talk}</Column>
					</>
				) : (
					<Detail title={draft.name || "新的人设"} open={open} onClose={() => setOpen(false)}>
						<div className="flex flex-col gap-6">
							<div className="px-1.5">{editor}</div>
							{talk}
						</div>
					</Detail>
				)}
			</Columns>
		</Page>
	);
}
