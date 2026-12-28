import type { ReactNode } from "react";
import { cn } from "../lib/utils.ts";
import { useAction } from "./action.ts";
import { Dialog as BaseDialog, DialogContent, DialogTitle } from "./base/dialog.tsx";
import { Button } from "./button.tsx";
import { Scroll } from "./scroll.tsx";
import { Tip } from "./tip.tsx";

/** 表单对话框，手机上从底部升起。没有 onSave 时只用来查看 */
export function Dialog({
	title,
	help,
	onClose,
	onSave,
	saveLabel = "保存",
	saveDisabled,
	actions,
	children,
}: {
	title: string;
	/** 收在标题后面“?”里的说明 */
	help?: ReactNode;
	onClose: () => void;
	onSave?: () => Promise<unknown>;
	saveLabel?: string;
	saveDisabled?: boolean;
	/** 放在底部左侧的操作，例如删除 */
	actions?: ReactNode;
	children: ReactNode;
}) {
	const [state, run] = useAction();
	return (
		<BaseDialog open onOpenChange={(open) => !open && onClose()}>
			{/* 填写时误点外面不会丢掉内容 */}
			<DialogContent
				aria-describedby={undefined}
				onInteractOutside={(e) => onSave && e.preventDefault()}
				// 用键盘调整顺序时，Esc 只取消这次移动
				onEscapeKeyDown={(e) => document.querySelector("[data-dragging]") && e.preventDefault()}
			>
				<form
					className="flex min-h-0 flex-col"
					// 用 Tab 切换时浏览器不一定把整个控件滚到可见处，较高的输入框和绕回第一项时尤其如此
					onKeyUp={(e) => e.key === "Tab" && e.target instanceof HTMLElement && e.target.scrollIntoView({ block: "nearest" })}
					onSubmit={(event) => {
						event.preventDefault();
						event.stopPropagation();
						if (saveDisabled) return;
						void run(async () => {
							await onSave?.();
							onClose();
						});
					}}
				>
					<div className="flex items-center gap-1 px-6 pt-6 pr-18 pb-3">
						<DialogTitle>{title}</DialogTitle>
						{help && <Tip>{help}</Tip>}
					</div>
					<Scroll inner="flex flex-col gap-4.5 px-6 pt-1.5 pb-5">{children}</Scroll>
					<footer className="flex flex-wrap justify-end gap-2.5 px-6 pt-3 pb-[max(--spacing(6),env(safe-area-inset-bottom))]">
						{actions && <div className="mr-auto flex gap-2">{actions}</div>}
						{onSave && <Button onClick={onClose}>取消</Button>}
						<Button type="submit" kind="primary" state={state} disabled={saveDisabled}>
							{onSave ? saveLabel : "好"}
						</Button>
					</footer>
				</form>
			</DialogContent>
		</BaseDialog>
	);
}

/**
 * 铺满页面内容区的对话框，手机上铺满屏幕。标题只给读屏，看得见的标题和关闭按钮由 children 自己放。
 * onEscape 返回 true 时，这次 Esc 已经用掉，不关闭
 */
export const FullDialog = ({
	title,
	open,
	onClose,
	onEscape,
	children,
}: {
	title: string;
	open: boolean;
	onClose: () => void;
	onEscape?: () => boolean;
	children: ReactNode;
}) => (
	<BaseDialog open={open} onOpenChange={(next) => !next && onClose()}>
		<DialogContent
			aria-describedby={undefined}
			showCloseButton={false}
			onEscapeKeyDown={(e) => onEscape?.() && e.preventDefault()}
			// 左边让出后台的导航，其余三边和页面的白底隔开一点
			className="max-sm:inset-0 max-sm:max-h-none max-sm:rounded-none sm:inset-0 sm:max-h-none sm:max-w-none sm:translate-none sm:rounded-none md:top-7.5 md:right-7.5 md:bottom-7.5 md:left-52.5 md:w-auto md:rounded-[34px]"
		>
			<DialogTitle className="sr-only">{title}</DialogTitle>
			{children}
		</DialogContent>
	</BaseDialog>
);

/** 有改动时出现的保存按钮，跟随滚动，手机上停在底部导航之上 */
export const SaveBar = ({ dirty, onSave, wide }: { dirty: boolean; onSave: () => Promise<unknown>; wide?: boolean }) => (
	<div
		className={cn(
			"pointer-events-none sticky bottom-28 z-10 flex justify-end transition-[opacity,translate,visibility] duration-300 md:bottom-8",
			wide &&
				"mt-auto items-center gap-2 rounded-[22px] bg-lemon py-2.5 pr-2.5 pl-4.5 shadow-[0_10px_22px_-12px_var(--shade)] md:bottom-4",
			// 保存成功后先让按钮打完勾再收起
			!dirty && "invisible translate-y-3 opacity-0 delay-700",
		)}
	>
		{wide && <span className="pointer-events-auto min-w-0 flex-1">改了还没保存</span>}
		<Button kind="primary" className={cn("pointer-events-auto", !wide && "min-w-36")} onClick={onSave}>
			保存
		</Button>
	</div>
);
