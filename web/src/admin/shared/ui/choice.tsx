import { type ComponentProps, type ReactNode, useEffect, useId, useRef, useState } from "react";
import { cn } from "../lib/utils.ts";
import { Popover, PopoverAnchor, PopoverContent } from "./base/popover.tsx";
import {
	Labelled,
	Select,
	SelectContent,
	SelectGroup,
	SelectItem,
	SelectLabel,
	SelectTrigger,
	SelectValue,
} from "./base/select.tsx";
import { Tag } from "./display.tsx";
import { useField, type Value } from "./field.tsx";
import { Icon } from "./icon.tsx";
import { Scroll } from "./scroll.tsx";
import { Seg } from "./segment.tsx";
import type { Tone } from "./tone.ts";

const NONE = "__none";
/** also 是只用于查找的别名 */
/** note 显示在选项右边，窄的地方在名称下面 */
/** facet 是标在名称后面的类别，tone 是它的底色，Combo 里有两类以上时可以只看一类 */
type Option = { value: string; label: string; group?: string; also?: string; note?: ReactNode; facet?: string; tone?: Tone };

/** 下拉选择，选项可以按 group 分组 */
export function Choice({
	value,
	onChange,
	options,
	placeholder,
	label,
	tall,
}: Value<string> & {
	options: Option[];
	placeholder?: string;
	label?: string;
	/** 框高一些，名称太长时换行，选中项的 note 也显示在框里 */
	tall?: boolean;
}) {
	const groups = Map.groupBy(options, (o) => o.group ?? "");
	const note = tall && options.find((o) => o.value === value)?.note;
	return (
		<Select value={placeholder && !value ? "" : value || NONE} onValueChange={(v) => onChange(v === NONE ? "" : v)}>
			<SelectTrigger
				{...useField()}
				aria-label={label}
				className={cn(
					tall &&
						"wrap-anywhere whitespace-normal py-2 text-[17px] data-[size=default]:h-auto data-[size=default]:min-h-13 *:data-[slot=select-value]:line-clamp-none *:data-[slot=select-value]:flex-1",
				)}
			>
				<SelectValue placeholder={placeholder} />
				{note}
			</SelectTrigger>
			<SelectContent>
				{[...groups].map(([group, list]) => (
					<SelectGroup key={group}>
						{group && <SelectLabel>{group}</SelectLabel>}
						{list.map((o) => (
							<SelectItem key={o.value} value={o.value || NONE} note={o.note}>
								{o.label}
							</SelectItem>
						))}
					</SelectGroup>
				))}
			</SelectContent>
		</Select>
	);
}

/**
 * 可以直接填写，也可以从建议里挑的输入框。输入时按空格分开的词筛选，options 里没有的值照样可以提交。
 *
 * 框里显示选项的名称。名称和值不同时，还能筛出选项的文字只当作搜索，不会被存成值
 */
export function Combo({
	value,
	onChange,
	options,
	...rest
}: Value<string> & { options: Option[] } & Pick<ComponentProps<"input">, "required" | "placeholder" | "aria-label">) {
	const listId = useId();
	const input = useRef<HTMLInputElement>(null);
	const list = useRef<HTMLDivElement>(null);
	const [open, setOpen] = useState(false);
	// 正在输入的文字，没有输入时为 null。打开时先列出全部，开始输入才筛选
	const [text, setText] = useState<string | null>(null);
	// 开始输入之前的值
	const before = useRef(value);
	const [active, setActive] = useState(-1);
	const [facet, setFacet] = useState("");
	const facets = [...new Set(options.flatMap((o) => o.facet ?? []))];
	const search = (typed: string) => {
		const words = typed.toLowerCase().split(/\s+/).filter(Boolean);
		return options.filter((o) =>
			words.every((word) => `${o.label} ${o.group ?? ""} ${o.also ?? ""}`.toLowerCase().includes(word)),
		);
	};
	const groups = Map.groupBy(
		search(text ?? "").filter((o) => !facet || o.facet === facet),
		(o) => o.group ?? "",
	);
	const shown = [...groups.values()].flat();
	const visible = open && (shown.length > 0 || facet !== "");
	const show = () => {
		if (open) return;
		setText(null);
		setFacet("");
		setActive(options.findIndex((o) => o.value === value));
		setOpen(true);
	};
	const type = (typed: string) => {
		if (text === null) before.current = value;
		const named = options.some((o) => o.label !== o.value);
		const exact = options.find((o) => o.value === typed || o.label === typed);
		const searching = named && typed.trim() !== "" && !exact && search(typed).length > 0;
		setText(typed);
		setActive(searching ? 0 : -1);
		setOpen(true);
		onChange(searching ? before.current : (exact?.value ?? typed));
	};
	const pick = (option: Option) => {
		onChange(option.value);
		setText(null);
		setOpen(false);
	};
	const reveal = (block: ScrollLogicalPosition) =>
		list.current?.querySelector(`[data-index="${active}"]`)?.scrollIntoView({ block });
	// 新版浏览器的 scrollIntoView 返回 Promise，不能当作清理函数交出去
	useEffect(() => {
		void reveal("nearest");
	}, [active]);
	return (
		<Popover open={visible} onOpenChange={setOpen}>
			<PopoverAnchor asChild>
				<div className="field flex items-center pr-1.5">
					<input
						{...useField()}
						{...rest}
						ref={input}
						role="combobox"
						aria-expanded={visible}
						aria-controls={listId}
						aria-autocomplete="list"
						aria-activedescendant={visible && active >= 0 ? `${listId}-${active}` : undefined}
						autoComplete="off"
						spellCheck={false}
						value={text ?? options.find((o) => o.value === value)?.label ?? value}
						className="h-12 min-w-0 flex-1 bg-transparent pl-4.5 text-base md:text-[15px]"
						onClick={show}
						onBlur={() => {
							setOpen(false);
							setText(null);
						}}
						onChange={(e) => type(e.currentTarget.value)}
						onKeyDown={(e) => {
							const option = shown[active];
							if (e.key === "ArrowDown" || e.key === "ArrowUp") {
								e.preventDefault();
								if (!visible) show();
								else setActive((active + (e.key === "ArrowDown" ? 1 : active < 0 ? 0 : -1) + shown.length) % shown.length);
							} else if (e.key === "Enter" && visible && option && !e.nativeEvent.isComposing) {
								e.preventDefault();
								pick(option);
							}
						}}
					/>
					{options.length > 0 && (
						<button
							type="button"
							tabIndex={-1}
							aria-label="展开选项"
							// 焦点留在输入框里
							onPointerDown={(e) => e.preventDefault()}
							onClick={() => {
								input.current?.focus();
								if (open) setOpen(false);
								else show();
							}}
							className="grid size-9 shrink-0 place-items-center rounded-xl"
						>
							<Icon
								name="next"
								size={18}
								className={cn("rotate-90 transition-transform duration-300 ease-spring", visible && "-rotate-90")}
							/>
						</button>
					)}
				</div>
			</PopoverAnchor>
			<PopoverContent
				className={cn(
					"w-(--radix-popover-trigger-width) min-w-[min(18rem,calc(100vw-2rem))] p-1.5",
					facets.length > 1 && "[--above:3.75rem]",
				)}
				onOpenAutoFocus={(e) => {
					e.preventDefault();
					reveal("center");
				}}
				onCloseAutoFocus={(e) => e.preventDefault()}
				collisionPadding={12}
				// 点输入框本身不算点了外面
				onInteractOutside={(e) => input.current?.parentElement?.contains(e.target as Node) && e.preventDefault()}
			>
				{facets.length > 1 && (
					// biome-ignore lint/a11y/noStaticElementInteractions: 只为了把焦点留在输入框里
					<div className="pb-1.5" onMouseDown={(e) => e.preventDefault()}>
						<Seg
							label="只看"
							value={facet}
							items={[["", "全部"], ...facets.map((f): [string, string] => [f, f])]}
							onChange={(next) => {
								setFacet(next);
								setActive(-1);
								list.current?.scrollTo({ top: 0 });
							}}
						/>
					</div>
				)}
				{/* 弹窗打开时会拦下它外面的滚动，列表自己处理 */}
				<Scroll
					viewport={list}
					id={listId}
					role="listbox"
					aria-label="选项"
					className="@container max-h-[min(24rem,calc(var(--radix-popover-content-available-height)-var(--above,0rem)-1rem))] overflow-hidden rounded-[18px]"
					onWheel={(e) => e.stopPropagation()}
					onTouchMove={(e) => e.stopPropagation()}
					onPointerDown={(e) => e.pointerType === "mouse" && e.preventDefault()}
				>
					{shown.length === 0 && <p className="px-3 py-2.5 text-mut">没有符合的</p>}
					{[...groups].map(([group, items]) => (
						// biome-ignore lint/a11y/useSemanticElements: 选项分组没有对应的元素
						<div key={group} role="group" aria-label={group || undefined}>
							{group && <div className="px-3 pt-2.5 pb-1 font-cute text-mut text-sm">{group}</div>}
							{items.map((o) => {
								const index = shown.indexOf(o);
								return (
									// biome-ignore lint/a11y/useKeyWithClickEvents: 键盘操作由输入框处理
									// biome-ignore lint/a11y/useFocusableInteractive: 焦点始终在输入框里
									<div
										key={o.value}
										id={`${listId}-${index}`}
										data-index={index}
										role="option"
										aria-selected={o.value === value}
										onClick={() => pick(o)}
										className={cn(
											"wrap-anywhere flex min-h-11 items-center gap-3 rounded-2xl px-3 py-2 text-[15px] transition-colors",
											o.value === value ? "bg-sun text-plum" : index === active ? "bg-lilac" : "hover:bg-lilac",
										)}
									>
										<Labelled note={o.note}>
											{o.label}
											{o.facet && (
												<Tag tone={o.tone} className="ml-2 align-middle text-ink">
													{o.facet}
												</Tag>
											)}
										</Labelled>
									</div>
								);
							})}
						</div>
					))}
				</Scroll>
			</PopoverContent>
		</Popover>
	);
}
