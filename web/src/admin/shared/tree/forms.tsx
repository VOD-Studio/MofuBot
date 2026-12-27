import { createContext, useContext, useEffect, useMemo, useRef, useState } from "react";
import { served } from "../i18n/i18n.ts";
import { cn } from "../lib/utils.ts";
import { Popover, PopoverAnchor, PopoverContent } from "../ui/base/popover.tsx";
import { Button, FileButton } from "../ui/button.tsx";
import { Choice } from "../ui/choice.tsx";
import { toast } from "../ui/feedback.tsx";
import { Area, Check, Field, Text, Toggle } from "../ui/field.tsx";
import { Icon } from "../ui/icon.tsx";
import { Picks } from "../ui/picks.tsx";
import { Seg } from "../ui/segment.tsx";
import { fieldsOf, valueIn, visible, type Wrong } from "./form.ts";
import { Glyph } from "./glyph.tsx";
import { Actions } from "./menu.tsx";
import { Nodes } from "./nodes.tsx";
import { nodesOf } from "./patch.ts";
import { useAct, useParam, useTree } from "./screen.ts";
import type { Button as ButtonOf, Field as FieldOf, Filter, Form, Menu, Search, Toggle as ToggleOf } from "./types.ts";

const FormContext = createContext("");

/** 还没读到的内容里可能有多个字段共用一张表单，按 id 找，不靠嵌套的位置 */
export function FormNode({ id, children, submit, label }: Form) {
	const [state, act] = useAct();
	return (
		<FormContext value={id}>
			<form
				noValidate
				className="flex min-w-0 flex-col gap-4.5"
				onSubmit={(e) => {
					e.preventDefault();
					e.stopPropagation();
					if (submit) void act({ ...submit, form: id });
				}}
			>
				<Nodes nodes={children} />
				{submit && label && (
					<div className="flex justify-end">
						<Button type="submit" kind="primary" state={state}>
							{label}
						</Button>
					</div>
				)}
				{/* 主按钮放在别处时，按回车也能提交 */}
				{submit && !label && <button type="submit" hidden />}
			</form>
		</FormContext>
	);
}

function explain(wrong: Wrong | string): string {
	if (typeof wrong === "string") return served(wrong);
	if (wrong.why === "required") return "这一项要填";
	if (wrong.why === "min") return wrong.text ? `至少写 ${wrong.limit} 个字` : `不能小于 ${wrong.limit}`;
	return wrong.text ? `最多写 ${wrong.limit} 个字` : `不能大于 ${wrong.limit}`;
}

const two = (n: number) => String(n).padStart(2, "0");
/** 日期时间在输入框里按本地时间写，交给插件时带上时区 */
const toLocal = (value: unknown) => {
	const d = new Date(String(value ?? ""));
	if (!value || Number.isNaN(d.getTime())) return "";
	return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}T${two(d.getHours())}:${two(d.getMinutes())}`;
};
const toZoned = (value: string) => {
	if (!value) return "";
	const zone = -new Date(value).getTimezoneOffset();
	return `${value}:00${zone < 0 ? "-" : "+"}${two(Math.floor(Math.abs(zone) / 60))}:${two(Math.abs(zone) % 60)}`;
};

export function FieldNode({ field }: { field: FieldOf }) {
	const tree = useTree();
	const form = useContext(FormContext);
	const [, act] = useAct();
	const draft = tree.draft(form);
	const { view } = tree;
	const all = useMemo(() => (field.when ? (fieldsOf(nodesOf(view), form) ?? []) : []), [view, form, field.when]);
	const waiting = useRef(0);
	useEffect(() => () => clearTimeout(waiting.current), []);
	if (!visible(field.when, all, draft)) return null;
	const value = valueIn(field, draft);
	const wrong = tree.errors(form)[field.key];
	const set = (next: unknown, settled = true) => {
		tree.fill(form, field.key, next);
		const { change } = field;
		if (!change) return;
		// 打字时停下来再联动，选择和开关马上联动。填得不全也要交，所以不带 form
		clearTimeout(waiting.current);
		waiting.current = window.setTimeout(
			() => void act({ ...change, form: undefined }, { form: { ...draft, [field.key]: next } }),
			settled ? 0 : 500,
		);
	};
	const typed = (next: string) => set(next, false);
	const label = field.required ? `${field.label}（必填）` : field.label;
	const options = (field.options ?? []).map((o) => ({ value: o.value, label: o.label, note: o.note }));
	const text = String(value ?? "");
	const input = () => {
		switch (field.kind) {
			case "long":
				return <Area value={text} onChange={typed} rows={4} placeholder={field.placeholder} />;
			case "number":
				return (
					<Text
						value={text}
						inputMode="decimal"
						placeholder={field.placeholder}
						onChange={(v) => {
							const n = Number(v);
							// 还没写完的留着文字，例如只写了负号
							typed(v.trim() !== "" && Number.isFinite(n) && !v.endsWith(".") ? (n as unknown as string) : v);
						}}
					/>
				);
			case "select":
				return options.length <= 4 && options.every((o) => o.label.length <= 8 && !o.note) && field.required ? (
					<Seg label={field.label} value={text} items={options.map((o) => [o.value, o.label])} onChange={set} />
				) : (
					<Choice
						value={text}
						onChange={set}
						label={field.label}
						options={field.required && text ? options : [{ value: "", label: field.placeholder || "未选择" }, ...options]}
					/>
				);
			case "multi":
				return (
					<Picks
						label={field.label}
						options={options.map((o) => [o.value, o.label])}
						value={Array.isArray(value) ? value.map(String) : []}
						onChange={set}
					/>
				);
			case "date":
				return <Text type="date" value={text} onChange={set} />;
			case "time":
				return <Text type="time" value={text} onChange={set} />;
			case "datetime":
				return <Text type="datetime-local" value={toLocal(value)} onChange={(v) => set(toZoned(v))} />;
			case "color":
				return (
					<span className="field flex h-12 items-center gap-3 px-2">
						<input
							type="color"
							aria-label={field.label}
							value={/^#[0-9a-f]{6}$/i.test(text) ? text : "#ff9dbb"}
							onChange={(e) => typed(e.currentTarget.value)}
							className="h-8 w-14 cursor-pointer rounded-xl bg-transparent"
						/>
						<span className="font-mono text-sm">{text || "未选择"}</span>
					</span>
				);
			case "file":
				return <Uploaded accept={field.accept} value={text} onChange={set} />;
			default:
				return (
					<Text
						type={field.kind === "secret" ? "password" : "text"}
						value={text}
						placeholder={field.placeholder}
						onChange={typed}
					/>
				);
		}
	};
	return (
		<div className="flex min-w-0 flex-col gap-1.5" data-wrong={wrong ? "" : undefined}>
			{field.kind === "boolean" ? (
				<Check label={field.label} help={field.help} note={field.note} value={value === true} onChange={(v) => void set(v)} />
			) : (
				<Field label={label} help={field.help} note={field.note}>
					{input()}
				</Field>
			)}
			{wrong && (
				<p role="alert" className="wrap-anywhere text-bad text-sm">
					{explain(wrong)}
				</p>
			)}
		</div>
	);
}

function Uploaded({ accept, value, onChange }: { accept?: string; value: string; onChange: (id: string) => void }) {
	const tree = useTree();
	const [name, setName] = useState("");
	return (
		<div className="field flex min-h-12 items-center gap-3 py-1.5 pr-1.5 pl-4.5">
			<span className={cn("wrap-anywhere min-w-0 flex-1", !value && "text-mut")}>{value ? name || "选好了" : "还没选文件"}</span>
			<FileButton
				accept={accept}
				onFiles={async ([file]) => {
					if (!file) return;
					const { id } = await tree.upload(file);
					setName(file.name);
					onChange(id);
				}}
			>
				{value ? "换一个" : "选文件"}
			</FileButton>
		</div>
	);
}

export function SearchNode({ param, value, placeholder }: Search) {
	const tree = useTree();
	const now = useParam(param, value);
	const [text, setText] = useState(now);
	const input = useRef<HTMLInputElement>(null);
	const timer = useRef(0);
	useEffect(() => () => clearTimeout(timer.current), []);
	// 返回上一页，或者别处清掉了搜索。正在输入时不改
	useEffect(() => {
		if (document.activeElement !== input.current) setText(now);
	}, [now]);
	const go = (v: string, wait: number) => {
		setText(v);
		clearTimeout(timer.current);
		timer.current = window.setTimeout(() => tree.choose(param, v.trim(), true), wait);
	};
	return (
		<search className="field relative flex h-11 w-full min-w-0 items-center">
			<Icon name="search" size={24} className="ml-3" />
			<input
				ref={input}
				type="text"
				enterKeyHint="search"
				aria-label={placeholder || "搜索"}
				placeholder={placeholder || "搜索"}
				value={text}
				onChange={(e) => go(e.currentTarget.value, 350)}
				onKeyDown={(e) => {
					if (e.key !== "Enter" || e.nativeEvent.isComposing) return;
					e.preventDefault();
					go(text, 0);
				}}
				className="h-full min-w-0 flex-1 bg-transparent px-2.5 text-base md:text-[15px]"
			/>
			{text && (
				<button type="button" aria-label="清空" onClick={() => go("", 0)} className="grid size-11 shrink-0 place-items-center">
					<Icon name="close" size={20} />
				</button>
			)}
		</search>
	);
}

/** 选项多时收进弹出的一列 */
const INLINE = 6;
export function FilterNode({ param, label, value, options, multi }: Filter) {
	const tree = useTree();
	const now = useParam(param, value);
	const [open, setOpen] = useState(false);
	const picked = now ? (multi ? now.split(",") : [now]) : [];
	const toggle = (v: string) => {
		tree.step();
		const on = picked.includes(v);
		if (!multi) setOpen(false);
		tree.choose(param, multi ? (on ? picked.filter((p) => p !== v) : [...picked, v]).join(",") : on ? "" : v);
	};
	const pick = (o: Filter["options"][number], wide = false) => (
		<button
			key={o.value}
			type="button"
			aria-pressed={picked.includes(o.value)}
			onClick={() => toggle(o.value)}
			className={cn(
				"min-h-10 shrink-0 rounded-2xl px-3.5 font-cute transition-colors not-aria-pressed:hover:bg-lilac aria-pressed:bg-pick aria-pressed:text-pick-ink",
				wide ? "flex items-center justify-between gap-4 text-left" : "bg-field whitespace-nowrap",
			)}
		>
			{o.label}
			{o.note && <span className="ml-1.5 text-[13px] opacity-75">{o.note}</span>}
		</button>
	);
	if (options.length <= INLINE)
		return (
			// biome-ignore lint/a11y/useSemanticElements: 一组按钮，不需要 fieldset 的样式
			<div role="group" aria-label={label} className="flex max-w-full gap-1.5 overflow-x-auto [scrollbar-width:none]">
				{options.map((o) => pick(o))}
			</div>
		);
	const names = options.filter((o) => picked.includes(o.value)).map((o) => o.label);
	return (
		<Popover open={open} onOpenChange={setOpen}>
			<PopoverAnchor asChild>
				<button
					type="button"
					aria-expanded={open}
					onClick={() => setOpen(!open)}
					className={cn(
						"flex h-11 max-w-60 items-center gap-2 rounded-2xl px-4 font-cute transition-colors",
						names.length > 0 ? "bg-pick text-pick-ink" : "bg-field hover:bg-lilac",
					)}
				>
					<Glyph name="filter" size={20} />
					<span className="truncate">{names.length > 0 ? names.join("、") : label}</span>
				</button>
			</PopoverAnchor>
			<PopoverContent className="flex max-h-80 min-w-48 flex-col gap-0.5 overflow-y-auto p-1.5">
				{options.map((o) => pick(o, true))}
			</PopoverContent>
		</Popover>
	);
}

const LOOKS = { primary: "primary", plain: "", quiet: "plain", danger: "danger" } as const;
export function ButtonNode({ label, icon, bare, look = "plain", action, disabled, why }: ButtonOf) {
	const [state, act] = useAct();
	return (
		<Button
			kind={LOOKS[look]}
			state={state}
			label={bare ? label : undefined}
			className={cn(
				disabled && "opacity-50",
				bare && "w-11 px-0",
				bare && look === "plain" && "bg-paper [--edge:var(--off-deep)]",
			)}
			// 说得出原因的可以点，点了告诉为什么
			disabled={disabled && !why}
			onClick={() => (disabled ? toast(why ?? "") : void act(action))}
		>
			{bare ? undefined : icon ? (
				<>
					<Glyph name={icon} size={24} className="wiggle" />
					{label}
				</>
			) : (
				label
			)}
			{bare ? <Glyph name={icon} size={26} className="wiggle" /> : undefined}
		</Button>
	);
}

export const MenuNode = ({ label, icon, items }: Menu) => (
	<Actions items={items}>
		<button
			type="button"
			className="press inline-flex h-11 shrink-0 items-center gap-2 rounded-2xl bg-cool px-4 pb-0.75 font-cute font-medium text-lg/none [--edge:var(--cool-edge)]"
		>
			<Glyph name={icon} size={24} />
			{label}
			<svg
				aria-hidden="true"
				viewBox="0 0 12 8"
				className="w-3 fill-none stroke-current opacity-70"
				strokeWidth="2.4"
				strokeLinecap="round"
			>
				<path d="M2 2l4 4 4-4" />
			</svg>
		</button>
	</Actions>
);

/** 滑块先过去，插件没有答应时退回来 */
export function ToggleNode({ label, value, action }: ToggleOf) {
	const [, act] = useAct();
	return <Toggle aria-label={label} value={value} onChange={(on) => act(action, { value: on })} />;
}
