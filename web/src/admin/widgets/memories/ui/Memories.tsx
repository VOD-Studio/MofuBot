import { memo, useCallback, useMemo, useState } from "react";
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
import { Die, tintOf } from "#admin/shared/ui/icon.tsx";
import { LEAVING, useLeaving } from "#admin/shared/ui/leaving.ts";
import { Strip } from "#admin/shared/ui/list.tsx";
import { Column, useApart } from "#admin/shared/ui/scroll.tsx";
import { toneAt } from "#admin/shared/ui/tone.ts";
import { date } from "#common/format.ts";
import { about } from "../lib/graph.ts";
import type { Revision, RoomMemory } from "../model/types.ts";
import { Head } from "./Head.tsx";
import { Relations } from "./Relations.tsx";

export function Memories({ base, places }: { base: string; places: string[] }) {
	const { memories: all } = useData<{ memories: RoomMemory[] }>(`${base}/memories`);
	const memories = all.filter(within(base, places));
	const [chosen, setChosen] = useState("");
	const [picked, setPicked] = useState("");
	/** 关系图里正指着的那个相关的记忆，和列表里正指着的那条 */
	const [hinted, setHinted] = useState<string[]>([]);
	const [pointed, setPointed] = useState("");
	const [editing, setEditing] = useState<RoomMemory | null>(null);
	const [changes, setChanges] = useState<Revision[] | null>(null);
	const [gone, leave] = useLeaving();
	const apart = useApart();
	const rooms = [...new Map(memories.map((v) => [v.room_id, v.room_name || v.room_id]))];
	// 选中的聊天室里最后一条删除后，回到第一个
	const room = rooms.some(([id]) => id === chosen) ? chosen : (rooms[0]?.[0] ?? "");
	const here = useMemo(() => all.filter((v) => v.room_id === room), [all, room]);
	const only = useMemo(() => about(here, picked), [here, picked]);
	const shown = only.length > 0 ? only : here;
	const forget = useCallback((v: RoomMemory) => leave(v.id, () => change("DELETE", `${base}/memories/${v.id}`)), [base, leave]);
	const graph = here.filter((v) => v.things.length > 0).length > 1 && (
		<Relations
			// 和旁边的 Revise 在同一层，编号要错开
			key={`graph ${room}`}
			memories={here}
			picked={only.length > 0 ? picked : ""}
			lit={pointed}
			onPick={setPicked}
			onHover={setHinted}
			onForget={forget}
		/>
	);
	const head = (
		<div className="flex flex-col gap-3">
			<Head title="记住的事">
				{rooms.length > 1 && (
					<div className="w-44">
						<Choice
							label="聊天室"
							value={room}
							onChange={(next) => {
								setChosen(next);
								setPicked("");
							}}
							options={rooms.map(([value, label]) => ({ value, label }))}
						/>
					</div>
				)}
			</Head>
			{here.length > 0 && <Revise key={room} base={base} room={room} onDone={setChanges} />}
			{apart && graph}
		</div>
	);
	return (
		<Column label="记住的事" pin={head} view={`${room}/${picked}`} className="gap-3">
			{!apart && graph}
			{memories.length === 0 && <Empty>还没有记住什么。聊得多了，它会自己记下来。</Empty>}
			<ul aria-label="记住的事" className="flex flex-col gap-2.5">
				{shown.map((v) => (
					<Row
						key={v.id}
						memory={v}
						lit={!picked && hinted.includes(v.id)}
						gone={gone.includes(v.id)}
						onPoint={setPointed}
						onEdit={setEditing}
						onForget={forget}
					/>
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
		</Column>
	);
}

/** 一件事。指着它时关系图里相关的会亮，所以单独记住，免得整列跟着重画 */
const Row = memo(function Row({
	memory,
	lit,
	gone,
	onPoint,
	onEdit,
	onForget,
}: {
	memory: RoomMemory;
	lit: boolean;
	gone: boolean;
	onPoint: (id: string) => void;
	onEdit: (memory: RoomMemory) => void;
	onForget: (memory: RoomMemory) => Promise<unknown>;
}) {
	const who = memory.person_name || "大家";
	return (
		<li
			data-gone={gone}
			onPointerEnter={(e) => e.pointerType === "mouse" && onPoint(memory.id)}
			onPointerLeave={() => onPoint("")}
			className={cn("flex items-center gap-3 rounded-3xl py-3 pr-2 pl-3.5", tintOf(who), LEAVING, lit && "translate-x-1.5")}
		>
			<Die name={who} round size={40} />
			<div className="min-w-0 flex-1">
				<div className="wrap-anywhere font-cute text-[17px]/6">
					{who} <span className="font-normal font-sans text-mut text-sm">{date(memory.updated_at)}</span>
				</div>
				<p className="wrap-anywhere">{memory.content}</p>
			</div>
			<div className="flex shrink-0">
				<Button kind="plain" icon="edit" label={`编辑：${memory.content}`} onClick={() => onEdit(memory)} />
				<Button kind="plain" icon="trash" label={`忘掉：${memory.content}`} onClick={() => onForget(memory)} />
			</div>
		</li>
	);
});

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
