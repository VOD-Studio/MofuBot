import { useState } from "react";
import type { Values } from "#admin/entities/plugin/model/types.ts";
import { FieldInput } from "#admin/entities/plugin/ui/FieldInput.tsx";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { iconNamed, Tape } from "#admin/shared/ui/icon.tsx";
import { DEEP, TONES, type Tone, toneAt } from "#admin/shared/ui/tone.ts";
import type { Act, PageButton, Section } from "../model/types.ts";

const toneOf = (name = "") => (Object.hasOwn(TONES, name) ? (name as Tone) : "lilac");

/** 有宽的一块时，其余的排在它左边；都不宽时按三列排 */
export function Sections({ sections, onAct }: { sections: Section[]; onAct: Act }) {
	const blocks = sections.map((section, i) => ({ section, i }));
	const block = ({ section, i }: (typeof blocks)[number]) => (
		<Block key={i} section={section} tone={toneAt(i + 3)} tape={i === 0} onAct={onAct} />
	);
	const wide = blocks.filter(({ section }) => section.wide);
	const narrow = blocks.filter(({ section }) => !section.wide);
	if (wide.length === 0) return <div className="gap-5 pt-1 md:columns-2 xl:columns-3 *:mb-5">{blocks.map(block)}</div>;
	return (
		<div className={cn("grid items-start gap-8 pt-1", narrow.length > 0 && "lg:grid-cols-[minmax(0,25rem)_minmax(0,1fr)]")}>
			{narrow.length > 0 && <div className="flex min-w-0 flex-col gap-5">{narrow.map(block)}</div>}
			<div className="flex min-w-0 flex-col gap-8">{wide.map(block)}</div>
		</div>
	);
}

function Block({ section: s, tone, tape, onAct }: { section: Section; tone: Tone; tape: boolean; onAct: Act }) {
	const [draft, setDraft] = useState<Values>({});
	const fields = s.fields ?? [];
	const press = async (button: PageButton) => {
		if (fields.length === 0) return onAct(button);
		await onAct(button, Object.fromEntries(fields.flatMap((f) => [[f.key, draft[f.key] ?? f.default ?? ""]])));
		setDraft({});
	};
	return (
		<section
			className={cn(
				"relative flex min-w-0 break-inside-avoid flex-col gap-4",
				!s.wide && `rounded-4xl p-5 [--field:var(--paper)] sm:p-6 ${TONES[tone]}`,
			)}
		>
			{tape && !s.wide && <Tape left="38%" />}
			{s.image && (
				<img
					src={s.image}
					alt=""
					className="size-37.5 self-center rounded-full border-4 border-white bg-white object-cover shadow-[0_6px_12px_-4px_var(--shade)]"
				/>
			)}
			{(s.title || s.text) && (
				<div className={cn(s.image && "text-center")}>
					{s.title && <h2 className={cn("wrap-anywhere font-cute text-[22px]/7.5", s.image && "text-[26px]/9")}>{s.title}</h2>}
					{s.text && <p className="wrap-anywhere whitespace-pre-line text-mut">{s.text}</p>}
				</div>
			)}
			{s.stats && s.stats.length > 0 && (
				<dl className="grid grid-cols-[repeat(auto-fit,minmax(7rem,1fr))] gap-2.5">
					{s.stats.map((stat, i) => (
						<div key={i} className="flex flex-col-reverse rounded-[22px] bg-paper px-4 py-2.5">
							<dt className="wrap-anywhere text-mut text-sm">{stat.label}</dt>
							<dd className="wrap-anywhere font-cute text-[28px]/9">{stat.value}</dd>
						</div>
					))}
				</dl>
			)}
			{s.progress && <Bar {...s.progress} label={s.title} />}
			{s.items && s.items.length > 0 && (
				<ul className="flex flex-col gap-1">
					{s.items.map((item, i) => (
						<li key={i} className="flex min-h-15 items-center gap-3 py-1">
							{s.numbered && <span className="w-9 shrink-0 text-center font-cute text-mut text-xl">{i + 1}</span>}
							<div className="min-w-0 flex-1">
								<div className="wrap-anywhere font-cute text-lg/6.5">{item.title}</div>
								{item.text && <div className="wrap-anywhere text-mut text-sm">{item.text}</div>}
							</div>
							{item.tag?.text && (
								<span className={cn("shrink-0 rounded-[10px] px-2.5 py-1 text-[13px]/4.5", DEEP[toneOf(item.tag.tone)])}>
									{item.tag.text}
								</span>
							)}
							{item.buttons?.map((button, j) => {
								const icon = iconNamed(button.icon);
								const props = { confirm: button.confirm, onClick: () => press(button) };
								return icon ? (
									<Mini key={j} {...props} icon={icon} label={button.label} />
								) : (
									<Button key={j} {...props}>
										{button.label}
									</Button>
								);
							})}
						</li>
					))}
				</ul>
			)}
			{fields.map((f) => (
				<FieldInput key={f.key} field={f} value={draft[f.key]} onChange={(v) => setDraft((now) => ({ ...now, [f.key]: v }))} />
			))}
			{s.buttons && s.buttons.length > 0 && (
				<div className={cn("flex flex-wrap gap-2.5", s.image && "justify-center")}>
					{s.buttons.map((button, i) => (
						<Button
							key={i}
							kind={button.primary ? "primary" : ""}
							icon={iconNamed(button.icon)}
							confirm={button.confirm}
							onClick={() => press(button)}
						>
							{button.label}
						</Button>
					))}
				</div>
			)}
		</section>
	);
}

function Bar({ value, start, end, label }: NonNullable<Section["progress"]> & { label?: string }) {
	const percent = Math.round(Math.min(1, Math.max(0, value)) * 100);
	return (
		<div>
			<div
				role="progressbar"
				aria-label={label || "进度"}
				aria-valuenow={percent}
				className="h-3.5 overflow-hidden rounded-full bg-paper"
			>
				<span className="striped block h-full rounded-full transition-[width] duration-300" style={{ width: `${percent}%` }} />
			</div>
			{(start || end) && (
				<div className="mt-1.5 flex justify-between text-mut text-sm">
					<span>{start}</span>
					<span>{end}</span>
				</div>
			)}
		</div>
	);
}
