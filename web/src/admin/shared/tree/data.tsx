import {
	closestCenter,
	DndContext,
	type DragEndEvent,
	KeyboardSensor,
	PointerSensor,
	useSensor,
	useSensors,
} from "@dnd-kit/core";
import {
	arrayMove,
	SortableContext,
	sortableKeyboardCoordinates,
	useSortable,
	verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { Fragment, type ReactNode, useEffect, useState } from "react";
import { ago, locale, moment } from "#common/format.ts";
import { cn } from "../lib/utils.ts";
import { Button, Mini } from "../ui/button.tsx";
import { Icon } from "../ui/icon.tsx";
import { Glyph } from "./glyph.tsx";
import { Cover, useWidth } from "./layout.tsx";
import { More } from "./menu.tsx";
import { Nodes } from "./nodes.tsx";
import { useAct, useParam, useTree } from "./screen.ts";
import type {
	Branch,
	Calendar,
	Column,
	List,
	ListItem,
	MenuItem,
	Moment,
	Node,
	Paging,
	Table,
	TableRow,
	Timeline,
	Tone,
	Tree,
} from "./types.ts";

function Pager({ page }: { page?: Paging }) {
	const { turn } = useTree();
	if (!page || !(page.prev || page.next || page.note)) return null;
	return (
		<div className="flex items-center justify-center gap-2 pt-1">
			<Mini icon="back" label="上一页" disabled={!page.prev} onClick={() => turn(page.param, page.prev ?? "")} />
			<span className="min-w-24 text-center text-mut text-sm">{page.note}</span>
			<Mini icon="next" label="下一页" disabled={!page.next} onClick={() => turn(page.param, page.next ?? "")} />
		</div>
	);
}

/** 多选：平时不占地方，点了“多选”才出现勾选框 */
function useBulk(keys: string[]) {
	const [on, setOn] = useState(false);
	const [picked, setPicked] = useState<string[]>([]);
	// 已经不在的不算
	const chosen = picked.filter((k) => keys.includes(k));
	return {
		on,
		chosen,
		all: chosen.length === keys.length,
		start: () => setOn(true),
		stop: () => {
			setOn(false);
			setPicked([]);
		},
		toggle: (key: string) => setPicked((v) => (v.includes(key) ? v.filter((k) => k !== key) : [...v, key])),
		toggleAll: () => setPicked(chosen.length === keys.length ? [] : keys),
	};
}
type Bulk = ReturnType<typeof useBulk>;

function BulkAction({ item, bulk }: { item: MenuItem; bulk: Bulk }) {
	const [state, act] = useAct();
	return (
		<Button
			kind={item.danger ? "danger" : ""}
			state={state}
			disabled={bulk.chosen.length === 0}
			onClick={() => void act(item.action, { keys: bulk.chosen })}
		>
			{item.label}
		</Button>
	);
}
function BulkBar({ items, bulk }: { items?: MenuItem[]; bulk: Bulk }) {
	if (!items || items.length === 0) return null;
	return (
		<div className="flex min-h-11 flex-wrap items-center justify-end gap-2">
			{bulk.on ? (
				<>
					<span className="mr-auto pl-1" aria-live="polite">
						选了 {bulk.chosen.length} 个
					</span>
					<Button kind="plain" onClick={bulk.toggleAll}>
						{bulk.all ? "全不选" : "全选"}
					</Button>
					{items.map((item, i) => (
						<BulkAction key={i} item={item} bulk={bulk} />
					))}
					<Button kind="plain" onClick={bulk.stop}>
						好了
					</Button>
				</>
			) : (
				<Button kind="plain" onClick={bulk.start}>
					多选
				</Button>
			)}
		</div>
	);
}
const Tick = ({ on, name, onChange }: { on: boolean; name: string; onChange: () => void }) => (
	<button
		type="button"
		aria-pressed={on}
		aria-label={`选中 ${name}`}
		onClick={onChange}
		className="grid size-11 shrink-0 place-items-center rounded-2xl"
	>
		<span
			className={cn(
				"grid size-6.5 place-items-center rounded-[9px] transition-colors",
				on ? "bg-hot" : "bg-paper shadow-[inset_0_0_0_2px_#a99bc9]",
			)}
		>
			{on && <Icon name="check" size={20} />}
		</span>
	</button>
);

interface RowProps {
	item: ListItem;
	index?: number;
	selected?: boolean;
	onSelect?: () => void;
	tick?: ReactNode;
	handle?: ReactNode;
}
function Line({ item, index, selected, onSelect, tick, handle }: RowProps) {
	const [state, act] = useAct();
	const press = onSelect ?? (item.action ? () => void act(item.action as NonNullable<typeof item.action>) : undefined);
	return (
		<div
			data-state={state}
			className={cn(
				"relative flex min-h-16 min-w-0 items-center gap-3 rounded-3xl px-3 py-2.5 transition-colors data-[state=busy]:opacity-60",
				press && "cover-host",
				selected ? "bg-[var(--chosen,var(--lilac))]" : press && "hover:bg-off",
			)}
		>
			{tick}
			{handle}
			{index !== undefined && <span className="w-6 shrink-0 text-center font-cute text-mut tabular-nums">{index}</span>}
			{item.lead && item.lead.length > 0 && (
				<div className="flex max-w-32 shrink-0 items-center [&>figure]:w-14 [&>figure]:rounded-2xl">
					<Nodes nodes={item.lead} />
				</div>
			)}
			<div className="min-w-0 flex-1">
				<p className={cn("wrap-anywhere line-clamp-2 font-cute text-[17px]/6", item.unread && "font-semibold")}>
					{item.unread && <span className="mr-2 inline-block size-2.5 rounded-full bg-hot align-middle" title="未读" />}
					{item.title}
				</p>
				{item.text && <p className="wrap-anywhere line-clamp-2 text-mut text-sm">{item.text}</p>}
			</div>
			{item.trail && item.trail.length > 0 && (
				<div className="flex max-w-1/2 shrink-0 flex-wrap items-center justify-end gap-2">
					<Nodes nodes={item.trail} />
				</div>
			)}
			<More items={item.menu} name={item.title} />
			{press && <Cover label={item.title} pressed={onSelect && selected} onClick={press} />}
		</div>
	);
}

function Movable({ item, ...rest }: RowProps) {
	const { attributes, listeners, setNodeRef, setActivatorNodeRef, transform, transition, isDragging } = useSortable({
		id: item.key,
	});
	return (
		<li
			ref={setNodeRef}
			style={{ transform: CSS.Translate.toString(transform && { ...transform, x: 0 }), transition }}
			className={cn("rounded-3xl", isDragging && "relative z-10 bg-off-deep shadow-[0_8px_18px_var(--shade)]")}
		>
			<Line
				item={item}
				{...rest}
				handle={
					<button
						type="button"
						{...attributes}
						{...listeners}
						ref={setActivatorNodeRef}
						data-dragging={isDragging || undefined}
						aria-label={`调整 ${item.title} 的顺序`}
						className="grid h-11 w-8 shrink-0 cursor-grab touch-none place-items-center rounded-2xl text-mut hover:text-ink active:cursor-grabbing"
					>
						<svg aria-hidden="true" width="12" height="20" viewBox="0 0 12 20" fill="currentColor">
							{[3, 10, 17].map((y) => [2.5, 9.5].map((x) => <circle key={`${x},${y}`} cx={x} cy={y} r="2" />))}
						</svg>
					</button>
				}
			/>
		</li>
	);
}

export function ListNode({ items, param, selected, numbered, order, bulk: bulkItems, page, empty }: List) {
	const tree = useTree();
	const now = useParam(param, selected);
	const bulk = useBulk(items.map((i) => i.key));
	const [, act] = useAct();
	const [moved, setMoved] = useState<ListItem[]>();
	// 插件给了新的顺序，就不再用拖动时的
	useEffect(() => setMoved(undefined), [items]);
	const sensors = useSensors(
		useSensor(PointerSensor, { activationConstraint: { distance: 3 } }),
		useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
	);
	if (items.length === 0) return <Nodes nodes={empty} />;
	const list = moved ?? items;
	const props = (item: ListItem, i: number): RowProps => ({
		item,
		index: numbered ? i + 1 : undefined,
		selected: param ? item.key === now : undefined,
		onSelect: param
			? () => {
					tree.step();
					// 选中的是同一个列表里的一项，页数不变
					tree.turn(param, item.key);
				}
			: undefined,
		tick: bulk.on && <Tick on={bulk.chosen.includes(item.key)} name={item.title} onChange={() => bulk.toggle(item.key)} />,
	});
	const drop = async ({ active, over }: DragEndEvent) => {
		if (!order || !over || over.id === active.id) return;
		const at = (id: unknown) => list.findIndex((i) => i.key === id);
		const next = arrayMove(list, at(active.id), at(over.id));
		setMoved(next);
		const place = next.findIndex((i) => i.key === active.id);
		await act(order, { key: active.id, before: next[place + 1]?.key ?? "" });
		setMoved(undefined);
	};
	return (
		<div className="flex min-w-0 flex-col gap-1">
			<BulkBar items={bulkItems} bulk={bulk} />
			{order && list.length > 1 ? (
				<DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={drop}>
					<SortableContext items={list.map((i) => i.key)} strategy={verticalListSortingStrategy}>
						<ol className="flex min-w-0 flex-col gap-1">
							{list.map((item, i) => (
								<Movable key={item.key} {...props(item, i)} />
							))}
						</ol>
					</SortableContext>
				</DndContext>
			) : (
				<ul className="flex min-w-0 flex-col gap-1">
					{list.map((item, i) => (
						<Fragment key={item.key}>
							{item.group && item.group !== list[i - 1]?.group && (
								<li className="px-3 pt-3 pb-1 text-mut text-sm first:pt-0">{item.group}</li>
							)}
							<li className="min-w-0">
								<Line {...props(item, i)} />
							</li>
						</Fragment>
					))}
				</ul>
			)}
			<Pager page={page} />
		</div>
	);
}

const WIDTHS = { s: "w-24", m: "w-40", l: "w-64", fill: "" };
/** 每列至少多宽时才排成表格 */
const LEAST = { s: 88, m: 130, l: 180, fill: 150 };

function SortBy({ column, param, now }: { column: Column; param: string; now: string }) {
	const tree = useTree();
	const way = now === column.key ? "up" : now === `-${column.key}` ? "down" : "";
	return (
		<button
			type="button"
			onClick={() => {
				tree.step();
				tree.choose(param, way === "up" ? `-${column.key}` : column.key);
			}}
			className="-mx-2 inline-flex h-9 items-center gap-1 rounded-xl px-2 hover:bg-off hover:text-ink"
		>
			{column.title}
			<Glyph name={way || "up"} size={16} className={cn(!way && "opacity-0")} />
		</button>
	);
}

export /** 这一格里的第一段文字 */
const textOf = (n: Node): string | undefined =>
	(n.type === "text" || n.type === "link") && n.text
		? n.text
		: "children" in n
			? n.children?.map(textOf).find(Boolean)
			: undefined;

export function TableNode({ columns, rows, param, sort, selected, bulk: bulkItems, page, empty }: Table) {
	const { route } = useTree();
	// 点一行只是改地址的，改了以后和现在的地址一样就是选中的，不用等插件回答
	const current =
		rows.find(({ action: a }) => a?.set && Object.entries(a.set).every(([k, v]) => (route.query?.[k] ?? "") === v))?.key ??
		selected;
	const [ref, width] = useWidth<HTMLDivElement>();
	const now = useParam(param, sort);
	const bulk = useBulk(rows.map((r) => r.key));
	const sorting = (c: Column) => (c.sort && param ? <SortBy column={c} param={param} now={now} /> : c.title);
	const wide = width === 0 || width >= columns.reduce((sum, c) => sum + LEAST[c.width ?? "fill"], 0);
	const nameOf = (row: TableRow) => row.cells.map(textOf).find(Boolean) ?? row.key;
	const tick = (row: TableRow) =>
		bulk.on && <Tick on={bulk.chosen.includes(row.key)} name={nameOf(row)} onChange={() => bulk.toggle(row.key)} />;
	const sortable = param ? columns.filter((c) => c.sort) : [];
	return (
		<div ref={ref} className="flex min-w-0 flex-col gap-1.5">
			<BulkBar items={bulkItems} bulk={bulk} />
			{rows.length === 0 ? (
				<Nodes nodes={empty} />
			) : wide ? (
				<table className="w-full table-fixed border-separate border-spacing-0">
					<thead>
						<tr className="text-left text-mut text-sm">
							{bulk.on && <th className="w-13" aria-label="选中" />}
							{columns.map((c) => (
								<th
									key={c.key}
									aria-sort={now === c.key ? "ascending" : now === `-${c.key}` ? "descending" : undefined}
									className={cn("px-3 font-normal", WIDTHS[c.width ?? "fill"], c.number && "text-right")}
								>
									{sorting(c)}
								</th>
							))}
							{rows.some((r) => r.menu?.length) && <th className="w-14" aria-label="更多" />}
						</tr>
					</thead>
					<tbody>
						{rows.map((row) => (
							<Cells key={row.key} row={row} on={row.key === current} columns={columns} name={nameOf(row)} tick={tick(row)} />
						))}
					</tbody>
				</table>
			) : (
				<>
					{sortable.length > 0 && (
						<div className="flex flex-wrap gap-x-4 px-3 text-mut text-sm">
							{sortable.map((c) => (
								<Fragment key={c.key}>{sorting(c)}</Fragment>
							))}
						</div>
					)}
					<ul className="flex min-w-0 flex-col">
						{rows.map((row) => (
							<Block key={row.key} row={row} on={row.key === current} columns={columns} name={nameOf(row)} tick={tick(row)} />
						))}
					</ul>
				</>
			)}
			<Pager page={page} />
		</div>
	);
}

interface TableRowProps {
	row: TableRow;
	/** 是选中的一行 */
	on: boolean;
	columns: Column[];
	name: string;
	tick: ReactNode;
}
/** 点整行所做的事 */
function useRow({ action }: TableRow) {
	const [state, act] = useAct();
	return { state, press: action && (() => void act(action)) };
}

function Cells({ row, on, columns, name, tick }: TableRowProps) {
	const { state, press } = useRow(row);
	const cell = cn(
		"border-sky border-t-2 px-3 py-3 align-middle transition-colors first:rounded-l-3xl last:rounded-r-3xl",
		on && "bg-sky",
	);
	return (
		<tr data-state={state} className={cn("relative data-[state=busy]:opacity-60", press && "cover-host [&:hover>td]:bg-sky")}>
			{tick && <td className={cn(cell, "px-1")}>{tick}</td>}
			{columns.map((c, i) => (
				<td key={c.key} className={cn(cell, c.number && "text-right tabular-nums")}>
					{row.cells[i] && <Nodes nodes={[row.cells[i]]} />}
					{i === 0 && press && <Cover label={name} pressed={on || undefined} onClick={press} />}
				</td>
			))}
			{row.menu && row.menu.length > 0 && (
				<td className={cn(cell, "px-1 text-right")}>
					<More items={row.menu} name={name} />
				</td>
			)}
		</tr>
	);
}

function Block({ row, on, columns, name, tick }: TableRowProps) {
	const { state, press } = useRow(row);
	const cells = columns.flatMap((column, i) => {
		const node = row.cells[i];
		return node ? [{ column, node }] : [];
	});
	const [first, ...rest] = cells;
	// 开关放在行尾，和菜单一样随手能点
	const switches = rest.filter((c) => c.node.type === "toggle").map((c) => c.node);
	return (
		<li
			data-state={state}
			className={cn(
				"relative flex min-w-0 items-center gap-2 rounded-3xl border-sky border-t-2 px-3 py-3 transition-colors data-[state=busy]:opacity-60",
				press && "cover-host",
				on && "bg-sky",
			)}
		>
			{tick}
			<div className="flex min-w-0 flex-1 flex-col gap-1.5">
				{first && (
					<div className="font-cute text-[17px]/6">
						<Nodes nodes={[first.node]} />
					</div>
				)}
				{rest
					.filter((c) => c.node.type !== "toggle")
					.map(({ column, node }) => (
						<div key={column.key} className="flex min-w-0 items-center gap-2.5 text-sm">
							{column.title && <span className="shrink-0 text-mut">{column.title}</span>}
							<div className="min-w-0">
								<Nodes nodes={[node]} />
							</div>
						</div>
					))}
			</div>
			<Nodes nodes={switches} />
			<More items={row.menu} name={name} />
			{press && <Cover label={name} pressed={on || undefined} onClick={press} />}
		</li>
	);
}

/** 选中的在不在这一支里 */
const holds = (branch: Branch, key: string): boolean => branch.key === key || (branch.branches ?? []).some((b) => holds(b, key));

function Twig({ branch, now, depth, onPick }: { branch: Branch; now: string; depth: number; onPick: (key: string) => void }) {
	const { host } = useTree();
	const kids = branch.branches ?? [];
	const [open, setOpen] = useState(branch.open || kids.some((b) => holds(b, now)));
	const picture = host.picture(branch.src);
	return (
		<li className="min-w-0">
			<div
				className={cn(
					"flex min-h-11 items-center rounded-[18px] transition-colors",
					branch.key === now ? "bg-pick text-pick-ink" : "hover:bg-lilac",
				)}
				style={{ paddingLeft: `${depth * 1.1}rem` }}
			>
				{kids.length > 0 && (
					<button
						type="button"
						aria-label={open ? `收起 ${branch.text}` : `展开 ${branch.text}`}
						aria-expanded={open}
						onClick={() => setOpen(!open)}
						className="-mr-2 grid h-11 w-9 shrink-0 place-items-center rounded-2xl"
					>
						<svg
							aria-hidden="true"
							viewBox="0 0 12 12"
							className={cn("size-3 fill-current opacity-60 transition-transform duration-300 ease-spring", open && "rotate-90")}
						>
							<path d="M3 1.8Q3 .6 4 1.2l5.4 4q.8.8 0 1.6l-5.4 4Q3 11.400 3 10.200Z" />
						</svg>
					</button>
				)}
				<button
					type="button"
					aria-pressed={branch.key === now}
					onClick={() => onPick(branch.key)}
					className="flex min-h-11 min-w-0 flex-1 items-center gap-2.5 rounded-[18px] px-3 py-1.5 text-left"
				>
					{picture ? (
						<img src={picture} alt="" loading="lazy" className="size-6 shrink-0 rounded-lg object-cover" />
					) : (
						<Glyph name={branch.icon} size={24} />
					)}
					<span className="min-w-0 flex-1 truncate font-cute text-base">{branch.text}</span>
					{branch.count !== undefined && branch.count > 0 && (
						<span className="shrink-0 text-[13px] tabular-nums opacity-70">{branch.count}</span>
					)}
				</button>
			</div>
			{open && kids.length > 0 && (
				<ul className="mt-0.5 flex flex-col gap-0.5">
					{kids.map((b) => (
						<Twig key={b.key} branch={b} now={now} depth={depth + 1} onPick={onPick} />
					))}
				</ul>
			)}
		</li>
	);
}
export function TreeNode({ param, value, branches }: Tree) {
	const tree = useTree();
	const now = useParam(param, value);
	return (
		<ul className="flex min-w-0 flex-col gap-0.5">
			{branches.map((b) => (
				<Twig
					key={b.key}
					branch={b}
					now={now}
					depth={0}
					onPick={(key) => {
						tree.step();
						tree.choose(param, key);
					}}
				/>
			))}
		</ul>
	);
}

/** 过一会儿就要改写的时间 */
function Ago({ at }: { at: string }) {
	const [, tick] = useState(0);
	useEffect(() => {
		const timer = setInterval(() => tick((n) => n + 1), 60_000);
		return () => clearInterval(timer);
	}, []);
	return (
		<time dateTime={at} title={moment(at)} className="shrink-0 text-mut text-sm">
			{ago(at)}
		</time>
	);
}
const Post = ({ item }: { item: Moment }) => (
	<li className="relative flex min-w-0 gap-3.5 pb-7 last:pb-1">
		<div className="relative flex w-11 shrink-0 flex-col items-center">
			{item.lead && item.lead.length > 0 ? (
				<Nodes nodes={item.lead} />
			) : (
				<span className="mt-1.5 size-4 rounded-full bg-hot shadow-[0_0_0_4px_var(--pink)]" />
			)}
			<span
				aria-hidden="true"
				className="absolute top-13 -bottom-6 w-0.75 rounded-full bg-off-deep [li:last-child>div>&]:hidden"
			/>
		</div>
		<div className="flex min-w-0 flex-1 flex-col gap-2 pt-0.5">
			<div className="flex min-h-8 items-center gap-2">
				<span className="wrap-anywhere min-w-0 font-cute text-[17px]/6">{item.title}</span>
				{item.at && <Ago at={item.at} />}
				<span className="grow" />
				<More items={item.menu} name={item.title} />
			</div>
			<Nodes nodes={item.children} />
		</div>
	</li>
);
export const TimelineNode = ({ items, page, empty }: Timeline) =>
	items.length === 0 ? (
		<Nodes nodes={empty} />
	) : (
		<div className="flex min-w-0 flex-col">
			<ol className="min-w-0">
				{items.map((item) => (
					<Post key={item.key} item={item} />
				))}
			</ol>
			<Pager page={page} />
		</div>
	);

const DOTS: Record<Tone, string> = {
	mint: "bg-[#54cfa5]",
	lemon: "bg-[#ffcf3f]",
	lilac: "bg-[#a98cf5]",
	pink: "bg-[#ff86aa]",
	sky: "bg-[#5fb2fb]",
	muted: "bg-[#a99bc9]",
	danger: "bg-bad",
};
const iso = (d: Date) => d.toISOString().slice(0, 10);
export function CalendarNode({ param, month, value, marks = [] }: Calendar) {
	const tree = useTree();
	const now = useParam(param, value);
	const first = new Date(`${month}-01T00:00:00Z`);
	if (Number.isNaN(first.getTime())) return null;
	const shift = (by: number) => {
		const d = new Date(first);
		d.setUTCMonth(d.getUTCMonth() + by);
		return iso(d).slice(0, 7);
	};
	// 从周一开始，一共排满几周
	const lead = (first.getUTCDay() + 6) % 7;
	const count = new Date(Date.UTC(first.getUTCFullYear(), first.getUTCMonth() + 1, 0)).getUTCDate();
	const days = Array.from({ length: Math.ceil((lead + count) / 7) * 7 }, (_, i) => {
		const d = new Date(first);
		d.setUTCDate(1 - lead + i);
		return d;
	});
	const week = new Intl.DateTimeFormat(locale, { weekday: "narrow", timeZone: "UTC" });
	const full = new Intl.DateTimeFormat(locale, { month: "long", day: "numeric", timeZone: "UTC" });
	const title = new Intl.DateTimeFormat(locale, { year: "numeric", month: "long", timeZone: "UTC" });
	const local = new Date();
	const today = iso(new Date(Date.UTC(local.getFullYear(), local.getMonth(), local.getDate())));
	return (
		<div className="flex max-w-lg min-w-0 flex-col gap-2">
			<div className="flex items-center justify-between">
				<Mini icon="back" label="上个月" onClick={() => tree.choose(param, shift(-1))} />
				<span className="font-cute text-lg">{title.format(first)}</span>
				<Mini icon="next" label="下个月" onClick={() => tree.choose(param, shift(1))} />
			</div>
			<div className="grid grid-cols-7 gap-1 text-center">
				{days.slice(0, 7).map((d) => (
					<span key={iso(d)} aria-hidden="true" className="text-mut text-sm">
						{week.format(d)}
					</span>
				))}
				{days.map((d) => {
					const date = iso(d);
					const list = marks.filter((m) => m.date === date);
					const label = [full.format(d), ...list.map((m) => m.text)].filter(Boolean).join("，");
					if (date.slice(0, 7) !== month) return <span key={date} />;
					return (
						<button
							key={date}
							type="button"
							title={label}
							aria-label={label}
							aria-pressed={date === now}
							aria-current={date === today ? "date" : undefined}
							onClick={() => {
								tree.step();
								tree.choose(param, date);
							}}
							className="relative flex h-12 flex-col items-center justify-center rounded-2xl font-cute text-base transition-colors not-aria-pressed:hover:bg-lilac aria-[current=date]:bg-off aria-pressed:bg-pick aria-pressed:text-pick-ink"
						>
							{d.getUTCDate()}
							<span className="flex h-1.5 gap-0.5">
								{list.slice(0, 3).map((m, i) => (
									<span key={i} className={cn("size-1.5 rounded-full", DOTS[m.tone ?? "pink"])} />
								))}
							</span>
						</button>
					);
				})}
			</div>
		</div>
	);
}
