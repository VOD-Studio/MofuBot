import { Link } from "@tanstack/react-router";
import { useState } from "react";
import type { Connections } from "#admin/entities/connection/model/types.ts";
import type { Model, ModelConfig, Task } from "#admin/entities/model/model/types.ts";
import { change, useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint, Tag } from "#admin/shared/ui/display.tsx";
import { report } from "#admin/shared/ui/feedback.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { TONES } from "#admin/shared/ui/tone.ts";
import { seconds, when } from "#common/format.ts";
import { FITS, LOOKS, missingTasks, type Tests, tested } from "../model/tasks.ts";
import { Cost } from "./Cost.tsx";
import { Sortable } from "./Sortable.tsx";

const TILE = "flex h-full w-full flex-col gap-4 rounded-[28px] px-5 pt-4 pb-4.5 text-left";

export function TaskTile({ task, data, tests, onOpen }: { task: Task; data: ModelConfig; tests: Tests; onOpen: () => void }) {
	const { icon, tone } = LOOKS[task.id] ?? { icon: "model", tone: "off" };
	const chosen = data.routes[task.id] ?? [];
	const names = chosen.map((id) => data.models.find((m) => m.id === id)?.name ?? id);
	const fallback = data.tasks.find((t) => t.id === task.fallback);
	const missing = missingTasks(data).includes(task);
	const failed = tested(task) && chosen.some((id) => tests[id]?.ok === false);
	const faulty = chosen.some((id) => data.faults[task.id]?.[id] && !(tests[id]?.ok && tested(task)));
	const speed = data.speed[task.id];
	return (
		<button type="button" onClick={onOpen} className={cn(TILE, TONES[tone])}>
			<span className="flex w-full items-center gap-3.5">
				<Icon name={icon} size={52} className="wiggle -my-1" />
				<span className="min-w-0 flex-1">
					<span className="block font-cute text-xl/6.5">{task.label}</span>
					<span className="line-clamp-2 text-mut text-sm">{task.help}</span>
				</span>
				{failed ? (
					<Tag tone="pink">没通过</Tag>
				) : faulty ? (
					<Tag tone="pink">最近失败</Tag>
				) : speed ? (
					<span className="text-mut text-sm">{seconds(speed)}</span>
				) : null}
			</span>
			<span className="flex w-full items-center gap-1.5 text-sm">
				{names.length === 0 && (
					<span className="flex h-9 min-w-0 flex-1 items-center justify-center rounded-[14px] bg-paper/55 px-3 text-mut">
						{missing || !fallback ? "还没有模型" : `和${fallback.label}用同一个`}
					</span>
				)}
				{names.slice(0, 2).map((name, i) => (
					<span key={name} className="contents">
						{i > 0 && <Icon name="next" size={16} />}
						<span
							className={cn(
								"flex h-9 min-w-0 flex-1 items-center justify-center rounded-[14px] px-3",
								i === 0 ? "bg-paper" : "bg-paper/55 text-mut",
							)}
						>
							<span className="truncate">{name}</span>
						</span>
					</span>
				))}
				{names.length > 2 && <span className="text-mut">+{names.length - 2}</span>}
			</span>
		</button>
	);
}

/** 联网不用选模型，在“联网与工具”里设置 */
export function WebTile({ speed }: { speed?: number }) {
	const { settings, search_kinds } = useData<Connections>("connections");
	const kind = search_kinds.find((k) => k.id === settings.web.search);
	return (
		<Link to="/skills/{-$tab}" params={{ tab: "tools" }} className={cn(TILE, TONES.lilac)}>
			<span className="flex w-full items-center gap-3.5">
				<Icon name="web" size={52} className="wiggle -my-1" />
				<span className="min-w-0 flex-1">
					<span className="block font-cute text-xl/6.5">联网</span>
					<span className="line-clamp-2 text-mut text-sm">搜索和读网页，在“联网与工具”里设置</span>
				</span>
				{speed ? <span className="text-mut text-sm">{seconds(speed)}</span> : null}
			</span>
			<span
				className={cn(
					"flex h-9 w-full items-center justify-center rounded-[14px] px-3 text-sm",
					kind ? "bg-paper" : "bg-paper/55 text-mut",
				)}
			>
				<span className="truncate">{kind?.label ?? "没有打开"}</span>
			</span>
		</Link>
	);
}

export function TaskDialog({ task, data, tests, onClose }: { task: Task; data: ModelConfig; tests: Tests; onClose: () => void }) {
	const chosen = data.routes[task.id] ?? [];
	const fallback = data.tasks.find((t) => t.id === task.fallback);
	const named = (id: string) => {
		const m = data.models.find((m) => m.id === id);
		return { model: m?.name ?? id, provider: data.providers.find((p) => p.id === m?.provider_id)?.name ?? "" };
	};
	const set = (models: string[]) => change("PUT", `routes/${task.id}`, { models });
	const [adding, setAdding] = useState(false);
	const fits = FITS[task.id] ?? ["chat"];
	const others = data.models.filter((m) => !chosen.includes(m.id));
	const options = (list: Model[], group?: string) =>
		list.map((m) => ({ value: m.id, label: m.name, group: group ?? named(m.id).provider, note: <Cost of={m} /> }));
	return (
		<Dialog
			title={task.label}
			help="第一个是正在用的，它失败时才依次换后面的，拖动可以调整先后。自己改过之后不会再被自动修改。"
			onClose={onClose}
		>
			<Hint>{task.help}。</Hint>
			{chosen.length === 0 && <p>{fallback ? `现在和${fallback.label}用同一个模型。` : "还没有模型。"}</p>}
			<Sortable label="使用顺序" items={chosen} idOf={(id) => id} nameOf={(id) => named(id).model} onSort={set}>
				{(id, i) => {
					const { model, provider } = named(id);
					const test = tested(task) ? tests[id] : undefined;
					const fault = test ? undefined : data.faults[task.id]?.[id];
					return (
						<>
							<span className="min-w-0 flex-1">
								<span className="wrap-anywhere block">{model}</span>
								<span className="block text-mut text-sm">
									{i === 0 ? "正在用" : "备用"} · {provider}
								</span>
								{test && <span className={cn("wrap-anywhere block text-sm", !test.ok && "text-bad")}>{test.text}</span>}
								{fault && (
									<span className="wrap-anywhere block text-bad text-sm">
										{when(fault.at)} 失败：{fault.error}
									</span>
								)}
							</span>
							<Button kind="plain" icon="close" label={`移除 ${model}`} onClick={() => set(chosen.filter((c) => c !== id))} />
						</>
					);
				}}
			</Sortable>
			<Choice
				label={`${task.label}换用的模型`}
				placeholder={
					adding
						? "正在试一下能不能用…"
						: others.length === 0
							? "没有别的模型了"
							: chosen.length > 0
								? "换一个模型，原来的留作备用"
								: "选一个模型"
				}
				value=""
				onChange={(id) => {
					if (adding) return;
					setAdding(true);
					set([id, ...chosen])
						.catch(report)
						.finally(() => setAdding(false));
				}}
				options={[
					...options(others.filter((m) => fits.includes(m.use))),
					...options(
						others.filter((m) => !fits.includes(m.use)),
						`看起来不适合${task.label}`,
					),
				]}
			/>
		</Dialog>
	);
}
