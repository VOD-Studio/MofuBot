import { type ComponentProps, createContext, type ReactNode, useContext, useId } from "react";
import { cn } from "../lib/utils.ts";
import { useAhead } from "./action.ts";
import { Switch } from "./base/switch.tsx";
import { Icon } from "./icon.tsx";

const FieldContext = createContext<{ id?: string; help?: string }>({});
export const useField = () => {
	const { id, help } = useContext(FieldContext);
	return { id, "aria-describedby": help };
};

export function Field({ label, help, children }: { label: string; help?: ReactNode; children: ReactNode }) {
	const id = useId();
	return (
		<div className="flex min-w-0 flex-col gap-1.5">
			<label htmlFor={id} className="w-fit font-cute text-lg/6.5">
				{label}
			</label>
			<FieldContext value={{ id, help: help ? `${id}-help` : undefined }}>{children}</FieldContext>
			{help && (
				<p id={`${id}-help`} className="wrap-anywhere text-mut text-sm">
					{help}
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
}: Value<string> & Pick<ComponentProps<"textarea">, "rows" | "required" | "placeholder" | "maxLength" | "aria-label">) => (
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

/** 开关，整行都可以点 */
export function Check({ value, onChange, label, help }: Saved & { label: string; help?: ReactNode }) {
	const id = useId();
	return (
		<div className="flex min-h-12 items-center gap-4">
			<label htmlFor={id} className="min-w-0 flex-1 cursor-pointer py-1.5">
				<span className="wrap-anywhere">{label}</span>
				{help && <span className="wrap-anywhere block text-mut text-sm">{help}</span>}
			</label>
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
