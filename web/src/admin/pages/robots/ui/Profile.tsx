import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { moodOf } from "#admin/entities/persona/lib/library.ts";
import { assign } from "#admin/entities/place/api/assign.ts";
import { type Place, usePlaces } from "#admin/entities/place/model/usePlaces.ts";
import { PlaceIcon } from "#admin/entities/place/ui/PlaceIcon.tsx";
import { PlaceLink } from "#admin/entities/place/ui/PlaceLink.tsx";
import { change } from "#admin/shared/api/query.ts";
import { Button, FileButton } from "#admin/shared/ui/button.tsx";
import { Dialog, SaveBar } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Face, Tape } from "#admin/shared/ui/icon.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { exportPersona, readImage } from "../lib/files.ts";
import { Idea } from "./Idea.tsx";
import { PersonaFields } from "./PersonaFields.tsx";
import { PersonaTalk } from "./PersonaTalk.tsx";
import { PersonaTrial } from "./PersonaTrial.tsx";
import type { Editing } from "./RobotsPage.tsx";

export function Profile({ editing }: { editing: Editing }) {
	const { places, sites, library } = usePlaces();
	const { value, saved, own, dirty, onChange, onSave, onLeave } = editing;
	const [rewriting, setRewriting] = useState(false);
	// 分栏随窗口宽度重新挂载，已花额度的试题和结果留在分栏外。
	const [trialSite, setTrialSite] = useState("");
	return (
		<Columns
			at="xl"
			className="lg:grid-cols-[17.5rem_minmax(0,1fr)] xl:grid-cols-[17.5rem_minmax(0,1fr)_21rem] 2xl:grid-cols-[19rem_minmax(0,1fr)_28rem]"
		>
			<Column className="gap-6">
				<section
					aria-label="头像和名字"
					className="relative flex flex-col items-center gap-2 rounded-4xl bg-pink p-5 [--field:var(--paper)]"
				>
					<Tape left="calc(50% - 48px)" />
					<Face src={value.avatar} name={value.name} className="size-34" />
					<input
						aria-label="名字"
						placeholder="名字"
						autoComplete="off"
						value={value.name}
						onChange={(e) => onChange({ name: e.currentTarget.value })}
						className="h-12 w-full rounded-2xl bg-transparent px-2 text-center font-cute text-[26px] transition-colors hover:bg-paper focus:bg-paper"
					/>
					{saved && <p className="wrap-anywhere text-center text-mut text-sm">{moodOf(library, saved.id) || "现在心情平静"}</p>}
					<div className="flex flex-wrap justify-center gap-x-1">
						<FileButton
							kind="plain"
							accept="image/png,image/jpeg,image/webp,image/gif"
							onFiles={async ([file]) => file && onChange({ avatar: await readImage(file) })}
						>
							换头像
						</FileButton>
						{value.avatar && (
							<Button kind="plain" onClick={() => onChange({ avatar: "" })}>
								用默认的
							</Button>
						)}
					</div>
				</section>
				{saved && <Places places={places} robot={saved.id} name={saved.name} disabled={dirty} />}
			</Column>
			<Column className="gap-4.5">
				<PersonaFields value={value} onChange={onChange} />
				<div className="flex flex-wrap gap-2.5">
					<Button onClick={() => setRewriting(true)}>用一句话改写</Button>
					<Button onClick={() => onLeave({ draft: { ...value, name: `${value.name} 副本` } })}>复制</Button>
					<Button onClick={() => exportPersona(value)}>导出</Button>
					{own && saved && (
						<Button
							kind="danger"
							icon="trash"
							confirm={`删除“${saved.name}”？它待过的地方会改由别的机器人接待。`}
							onClick={async () => {
								await onLeave();
								await change("DELETE", `personas/${saved.id}`);
							}}
						>
							删除
						</Button>
					)}
				</div>
				{saved && !own && <Hint>这是自带的机器人，改过之后会另存一份，它待的地方一起换过去。只换音色不用另存。</Hint>}
				<SaveBar dirty={dirty} onSave={onSave} />
			</Column>
			<Column className="lg:max-xl:col-span-2">
				<PersonaTalk sites={sites} persona={value} onCompare={setTrialSite} />
			</Column>
			{trialSite && <PersonaTrial key={value.id} site={trialSite} persona={value} onClose={() => setTrialSite("")} />}
			{rewriting && (
				<Dialog title="用一句话改写" onClose={() => setRewriting(false)}>
					<Idea
						base={value}
						label="改写"
						onWritten={(next) => {
							onChange(next);
							setRewriting(false);
						}}
					/>
				</Dialog>
			)}
		</Columns>
	);
}

/** 它待的地方，以及可以换它去的地方 */
function Places({ places, robot, name, disabled }: { places: Place[]; robot: string; name: string; disabled: boolean }) {
	const here = places.filter((p) => p.robot.id === robot);
	const others = places.filter((p) => p.robot.id !== robot);
	return (
		<Card title="在这些地方">
			{here.length === 0 && <Hint>{name}还没有上班，选一个地方让它去。</Hint>}
			{here.length > 0 && (
				<ul className="flex flex-col gap-1">
					{here.map((p) => (
						<li key={p.id}>
							<PlaceLink
								place={p}
								className="-mx-2 flex min-h-16 items-center gap-3.5 rounded-3xl px-2 py-1.5 transition-colors hover:bg-off"
							>
								<PlaceIcon place={p} className="size-11 bg-sky" />
								<span className="min-w-0">
									<span className="block truncate font-cute text-[17px]/6">{p.name}</span>
									<span className="block truncate text-mut text-sm">
										{p.type}，{p.state.label}
									</span>
								</span>
							</PlaceLink>
						</li>
					))}
				</ul>
			)}
			{others.length > 0 && (
				<ul aria-label="换它去" className="flex flex-col gap-1">
					{others.map((p) => (
						<li key={p.id} className="flex min-h-13 items-center gap-3">
							<span className="min-w-0 flex-1">
								<span className="block truncate">{p.name}</span>
								<span className="block truncate text-mut text-sm">现在是{p.robot.name}</span>
							</span>
							<Button disabled={disabled} onClick={() => assign(p, robot)}>
								换它来
							</Button>
						</li>
					))}
				</ul>
			)}
			<Link
				to="/channels/new/{-$kind}"
				params={{ kind: undefined }}
				search={{ robot }}
				className="self-start rounded-lg text-mut underline underline-offset-4"
			>
				再加一个地方
			</Link>
		</Card>
	);
}
