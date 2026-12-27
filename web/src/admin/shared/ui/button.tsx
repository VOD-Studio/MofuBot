import { createLink } from "@tanstack/react-router";
import { type ChangeEvent, type ComponentProps, type ReactNode, useRef } from "react";
import { cn } from "../lib/utils.ts";
import { type State, useAction } from "./action.ts";
import { Button as BaseButton } from "./base/button.tsx";
import { ask } from "./feedback.tsx";
import { Icon, type IconName } from "./icon.tsx";

type ButtonProps = {
	onClick?: () => unknown;
	children?: ReactNode;
	kind?: "" | "primary" | "danger" | "plain";
	icon?: IconName;
	/** 只显示图标时的名称 */
	label?: string;
	confirm?: string;
	type?: "button" | "submit";
	disabled?: boolean;
	className?: string;
	form?: string;
	/** 由外面决定加载状态，例如提交表单时 */
	state?: State;
};
const VARIANTS = { "": "cool", primary: "default", danger: "danger", plain: "ghost" } as const;

/** 点击后等待操作结束，期间再点无效 */
export function Button({
	onClick,
	children,
	kind = "",
	icon,
	label,
	confirm,
	type = "button",
	state: given,
	className,
	...rest
}: ButtonProps) {
	const [own, run] = useAction();
	const state = given ?? own;
	return (
		<BaseButton
			{...rest}
			type={type}
			variant={VARIANTS[kind]}
			size={children ? "default" : "icon"}
			aria-label={label}
			aria-busy={state === "busy"}
			title={children ? undefined : label}
			data-state={state}
			className={cn("acting inline-grid", className)}
			onClick={async (event) => {
				if (state === "busy") event.preventDefault();
				else if (onClick && (!confirm || (await ask(confirm, kind === "danger")))) await run(onClick);
			}}
		>
			<span className="label flex items-center gap-2">
				{icon && <Icon name={icon} size={children ? 24 : 26} className="wiggle" />}
				{children}
			</span>
			<span className="spinner" aria-hidden="true" />
			<span className="done" aria-hidden="true">
				<Icon name="check" size={24} />
			</span>
		</BaseButton>
	);
}

/** 样子是按钮的链接 */
export const ButtonLink = createLink(({ kind = "", ...props }: ComponentProps<"a"> & Pick<ButtonProps, "kind">) => (
	<BaseButton asChild variant={VARIANTS[kind]}>
		<a {...props} />
	</BaseButton>
));

/** 样子是按钮、打开别处网页的链接 */
export const ButtonAway = ({ kind = "", ...props }: ComponentProps<"a"> & Pick<ButtonProps, "kind">) => (
	<BaseButton asChild variant={VARIANTS[kind]}>
		<a target="_blank" rel="noreferrer" {...props} />
	</BaseButton>
);

/** 选择文件的按钮 */
export function FileButton({
	accept,
	multiple,
	onFiles,
	...rest
}: Omit<ButtonProps, "onClick" | "state"> & {
	accept?: string;
	multiple?: boolean;
	onFiles: (files: File[]) => Promise<unknown>;
}) {
	const input = useRef<HTMLInputElement>(null);
	const [state, run] = useAction();
	return (
		<>
			<Button {...rest} state={state} onClick={() => input.current?.click()} />
			<input
				ref={input}
				type="file"
				hidden
				accept={accept}
				multiple={multiple}
				onChange={(e: ChangeEvent<HTMLInputElement>) => {
					const files = [...(e.currentTarget.files ?? [])];
					e.currentTarget.value = "";
					if (files.length > 0) void run(() => onFiles(files));
				}}
			/>
		</>
	);
}

/** 白色的小图标按钮，用在有颜色的块里 */
export const Mini = ({ className, ...props }: ButtonProps & { icon: IconName; label: string }) => (
	<Button {...props} kind="plain" className={cn("hover:bg-paper", className)} />
);
