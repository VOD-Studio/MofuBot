import { useMemo, useState } from "react";
import { within } from "#admin/entities/place/lib/room.ts";
import { api } from "#admin/shared/api/client.ts";
import { change, refresh, useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { useAction } from "#admin/shared/ui/action.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Empty, Hint } from "#admin/shared/ui/display.tsx";
import { Area, Check, Field } from "#admin/shared/ui/field.tsx";
import { Die } from "#admin/shared/ui/icon.tsx";
import { Strip } from "#admin/shared/ui/list.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { toneAt } from "#admin/shared/ui/tone.ts";
import { date } from "#common/format.ts";
import { draw, type Graph, type Node, size, WIDTH } from "../lib/graph.ts";
import type { Revision, RoomMemory } from "../model/types.ts";

export function Memories({ base, places }: { base: string; places: string[] }) {
	const { memories: all } = useData<{ memories: RoomMemory[] }>(`${base}/memories`);
	const memories = all.filter(within(base, places));
	const [chosen, setChosen] = useState("");
	const [picked, setPicked] = useState("");
	const [editing, setEditing] = useState<RoomMemory | null>(null);
	const [changes, setChanges] = useState<Revision[] | null>(null);
	const rooms = [...new Map(memories.map((v) => [v.room_id, v.room_name || v.room_id]))];
	// 选中的聊天室里最后一条删除后，回到第一个
	const room = rooms.some(([id]) => id === chosen) ? chosen : (rooms[0]?.[0] ?? "");
	const here = useMemo(() => all.filter((v) => v.room_id === room), [all, room]);
	const graph = useMemo(() => draw(here), [here]);
	const node = graph.nodes.find((v) => v.id === picked);
	const shown = node ? here.filter((v) => node.memories.includes(v.id)) : here;
	return (
		<Card
			title="记住的事"
			actions={
				rooms.length > 1 && (
					<div className="w-44">
						<Choice
							label="聊天室"
							value={room}
							onChange={setChosen}
							options={rooms.map(([value, label]) => ({ value, label }))}
						/>
					</div>
				)
			}
		>
			{memories.length === 0 && <Empty>还没有记住什么。聊得多了，它会自己记下来。</Empty>}
			{here.length > 0 && <Revise key={room} base={base} room={room} onDone={setChanges} />}
			{graph.links.length > 1 && <Relations graph={graph} picked={node?.id ?? ""} onPick={setPicked} />}
			<ul aria-label="记住的事" className="flex flex-col gap-3">
				{shown.map((v, i) => (
					<Strip
						key={v.id}
						tone={toneAt(i)}
						media={<Die name={v.person_name || "大家"} round />}
						title={
							<>
								{v.person_name || "大家"} <span className="font-normal font-sans text-mut text-sm">{date(v.updated_at)}</span>
							</>
						}
						actions={
							<>
								<Button kind="plain" icon="edit" label="编辑" onClick={() => setEditing(v)} />
								<Button kind="plain" icon="trash" label="忘掉" onClick={() => change("DELETE", `${base}/memories/${v.id}`)} />
							</>
						}
					>
						<p className="wrap-anywhere">{v.content}</p>
					</Strip>
				))}
			</ul>
			{memories.length > 0 && (
				<Hint>成员在群里 @ 它并发送 /forget，关于自己的记忆会删除，以后也不再记。私聊里记住的事不在这里显示。</Hint>
			)}
			{editing && (
				<Dialog title="改一下记忆" onClose={() => setEditing(null)} onSave={() => change("PUT", `${base}/memories`, editing)}>
					<Field label={`关于${editing.person_name || "大家"}`}>
						<Area rows={3} value={editing.content} onChange={(content) => setEditing({ ...editing, content })} />
					</Field>
				</Dialog>
			)}
			{changes && <Changes base={base} changes={changes} onClose={() => setChanges(null)} />}
		</Card>
	);
}

/** 用一句话说明哪里记错了，得到的改动由 Changes 确认 */
function Revise({ base, room, onDone }: { base: string; room: string; onDone: (changes: Revision[]) => void }) {
	const [text, setText] = useState("");
	const [state, run] = useAction();
	return (
		<form
			className="field flex items-center gap-2 p-1.5"
			onSubmit={(e) => {
				e.preventDefault();
				if (!text.trim()) return;
				void run(async () => {
					const { changes } = await api<{ changes: Revision[] }>("POST", `${base}/memories/revisions`, { room_id: room, text });
					if (changes.length === 0) throw new Error("没看出要改什么，说得具体一些试试");
					setText("");
					onDone(changes);
				});
			}}
		>
			<input
				aria-label="哪里记错了"
				placeholder="哪里记错了？说一句就改"
				value={text}
				onChange={(e) => setText(e.currentTarget.value)}
				className="h-11 min-w-0 flex-1 bg-transparent px-3 text-base md:text-[15px]"
			/>
			<Button type="submit" kind="primary" state={state} disabled={!text.trim()}>
				改
			</Button>
		</form>
	);
}

function Changes({ base, changes, onClose }: { base: string; changes: Revision[]; onClose: () => void }) {
	const [skipped, setSkipped] = useState<number[]>([]);
	return (
		<Dialog
			title="要这样改吗"
			saveLabel="就这样改"
			onClose={onClose}
			onSave={async () => {
				try {
					for (const [i, { before, ...v }] of changes.entries()) {
						if (skipped.includes(i)) continue;
						await (v.content ? api("PUT", `${base}/memories`, v) : api("DELETE", `${base}/memories/${v.id}`));
					}
				} finally {
					// 中途失败时，已经改好的也要显示出来
					await refresh();
				}
			}}
		>
			<ul className="flex flex-col gap-3">
				{changes.map((v, i) => (
					<Strip
						key={v.id || i}
						tone={toneAt(i)}
						media={<Die name={v.person_name || "大家"} round />}
						title={v.person_name || "大家"}
					>
						{v.before && <p className="wrap-anywhere text-mut line-through">{v.before}</p>}
						{v.content && <p className="wrap-anywhere">{v.content}</p>}
						<Check
							label={!v.content ? "忘掉" : v.before ? "改成这样" : "记下来"}
							value={!skipped.includes(i)}
							onChange={(on) => setSkipped(on ? skipped.filter((n) => n !== i) : [...skipped, i])}
						/>
					</Strip>
				))}
			</ul>
		</Dialog>
	);
}

/** 谁和什么有关。点一个只看它的记忆，再点一次看全部 */
function Relations({ graph, picked, onPick }: { graph: Graph; picked: string; onPick: (id: string) => void }) {
	const { nodes, links, height } = graph;
	const near = new Set(links.flatMap(([a, b]) => (a.id === picked || b.id === picked ? [a.id, b.id] : [])));
	const place = (n: Node) => ({ left: `${(n.x / WIDTH) * 100}%`, top: n.y });
	return (
		<section aria-label="关系图" className="sheet-dots relative rounded-[26px] p-3">
			<div className="relative" style={{ height }}>
				<svg aria-hidden="true" className="absolute inset-0 size-full overflow-visible">
					{links.map(([a, b]) => (
						<line
							key={`${a.id}\n${b.id}`}
							x1={place(a).left}
							y1={a.y}
							x2={place(b).left}
							y2={b.y}
							className={cn(
								"stroke-3 stroke-lilac-deep transition-[stroke,opacity] duration-300",
								(a.id === picked || b.id === picked) && "stroke-accent",
								picked && a.id !== picked && b.id !== picked && "opacity-30",
							)}
						/>
					))}
				</svg>
				{nodes.map((n) => (
					<button
						key={n.id}
						type="button"
						aria-pressed={n.id === picked}
						onClick={() => onPick(n.id === picked ? "" : n.id)}
						style={{ ...place(n), maxWidth: size(n).w + 8 }}
						className={cn(
							"-translate-1/2 absolute text-center font-cute text-[15px]/5 transition-[background-color,color,opacity] duration-300",
							n.person
								? "flex flex-col items-center gap-0.5 rounded-2xl px-0.5 aria-pressed:text-accent"
								: "h-8.5 rounded-full bg-paper px-3 hover:bg-lilac aria-pressed:bg-sun aria-pressed:text-plum",
							picked && !near.has(n.id) && n.id !== picked && "opacity-40",
						)}
					>
						{n.person && <Die name={n.label} round />}
						<span className="block max-w-full truncate">{n.label}</span>
					</button>
				))}
			</div>
		</section>
	);
}
