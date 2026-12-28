import { type ComponentProps, createContext, type ReactNode, useContext, useId } from "react";
import { cn } from "../lib/utils.ts";
import { useAhead } from "./action.ts";
import { Switch } from "./base/switch.tsx";
import { Icon } from "./icon.tsx";
import { Tip } from "./tip.tsx";

const FieldContext = createContext<{ id?: string; help?: string }>({});
export const useField = () => {
	const { id, help } = useContext(FieldContext);
	return { id, "aria-describedby": help };
};

/** help 收在名称后面的“?”里。note 显示在外面，只写不看会填错的 */
export function Field({
	label,
	help,
	note,
	children,
}: {
	label: string;
	help?: ReactNode;
	note?: ReactNode;
	children: ReactNode;
}) {
	const id = useId();
	const described = [help && `${id}-help`, note && `${id}-note`].filter(Boolean).join(" ");
	return (
		<div className="flex min-w-0 flex-col gap-1.5">
			<div className="flex items-center gap-1">
				<label htmlFor={id} className="font-cute text-lg/6.5">
					{label}
				</label>
				{help && <Tip id={`${id}-help`}>{help}</Tip>}
			</div>
			<FieldContext value={{ id, help: described || undefined }}>{children}</FieldContext>
			{note && (
				<p id={`${id}-note`} className="wrap-anywhere text-mut text-sm">
					{note}
				</p>
			)}
		</div>
	);
}

export type Value<T> = { value: T; onChange: (value: T) => void };
type TextProps = Value<string> &
	Pick<
		ComponentProps<"input">,
		"placeholder" | "type" | "required" | "aria-label" | "onKeyDown" | "onPaste" | "className" | "inputMode"
	>;

export const Text = ({ onChange, type = "text", className, ...rest }: TextProps) => (
	<input
		{...useField()}
		{...rest}
		type={type}
		autoComplete="off"
		className={cn("field h-12 w-full min-w-0 px-4.5 text-base md:text-[15px]", className)}
		onChange={(e) => onChange(e.currentTarget.value)}
	/>
);
export const Area = ({
	onChange,
	rows = 3,
	...rest
}: Value<string> & Pick<ComponentProps<"textarea">, "rows" | "required" | "placeholder" | "aria-label" | "aria-invalid">) => (
	<textarea
		{...useField()}
		{...rest}
		rows={rows}
		className="field field-sizing-content block w-full resize-none px-4.5 py-3 text-base/relaxed md:text-[15px]/relaxed"
		style={{ minHeight: `calc(${rows}lh + 24px)` }}
		onChange={(e) => onChange(e.currentTarget.value)}
	/>
);

type Saved = { value: boolean /** 返回 Promise 时滑块先过去，转圈到保存结束 */; onChange: (value: boolean) => unknown };

/** 单独一个开关 */
export function Toggle({ value, onChange, ...rest }: Saved & { id?: string; "aria-label"?: string }) {
	const [on, busy, set] = useAhead(value, onChange);
	return <Switch {...rest} checked={on} busy={busy} onCheckedChange={set} />;
}

/** 开关，名称也可以点。help 和 note 与 Field 相同 */
export function Check({ value, onChange, label, help, note }: Saved & { label: string; help?: ReactNode; note?: ReactNode }) {
	const id = useId();
	return (
		<div className="flex min-h-12 items-center gap-1">
			<label htmlFor={id} className={cn("min-w-0 cursor-pointer py-1.5", !help && "flex-1")}>
				<span className="wrap-anywhere">{label}</span>
				{note && <span className="wrap-anywhere block text-mut text-sm">{note}</span>}
			</label>
			{help && <Tip>{help}</Tip>}
			<span className="ml-auto pl-2" />
			<Toggle id={id} value={value} onChange={onChange} />
		</div>
	);
}

/** 平时用不到的设置，默认收起 */
export const Advanced = ({ title = "更多设置", children }: { title?: string; children: ReactNode }) => (
	<details className="group rounded-3xl bg-off [--field:var(--paper)]">
		<summary className="flex list-none items-center gap-2 rounded-3xl px-4.5 py-3 font-cute text-lg/6.5 [&::-webkit-details-marker]:hidden">
			<Icon name="next" size={20} className="transition-transform duration-300 ease-spring group-open:rotate-90" />
			{title}
		</summary>
		<div className="flex flex-col gap-4 px-4.5 pt-1 pb-5">{children}</div>
	</details>
);
