import { useState } from "react";
import { Toaster as Sonner, toast as sonner } from "sonner";
import { Unauthorized } from "../api/client.ts";
import { served } from "../i18n/i18n.ts";
import {
	AlertDialog,
	AlertDialogAction,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
} from "./base/alert-dialog.tsx";

let expired: () => void = () => {};
export const onExpired = (handler: () => void) => {
	expired = handler;
};
/** 回到登录页 */
export const expire = () => expired();

export function toast(message: string, error = false) {
	if (error) sonner.error(message, { duration: 8000 });
	else sonner(message);
}

/** 统一处理失败：凭据失效时回到登录页，其余显示原因 */
export function report(error: unknown) {
	if (error instanceof Unauthorized) expired();
	toast(served(error instanceof Error ? error.message : String(error)), true);
}

interface Question extends Partial<Titled> {
	text: string;
	danger: boolean;
	answer: (yes: boolean) => void;
}
/** 自己写标题和同意按钮的问题 */
export interface Titled {
	title: string;
	text?: string;
	/** 同意的按钮，写清做什么 */
	label: string;
}
let show: (question: Question) => void = () => {};
/** 在页面里询问是否继续，danger 表示不能撤销 */
export const ask = (question: string | Titled, danger = false) =>
	new Promise<boolean>((answer) =>
		show(typeof question === "string" ? { text: question, danger, answer } : { text: "", ...question, danger, answer }),
	);

export let announce: (text: string) => void = () => {};

/** 提示与确认框，整个后台只放一份 */
export function Overlays() {
	const [question, setQuestion] = useState<Question | null>(null);
	const [spoken, setSpoken] = useState("");
	show = setQuestion;
	announce = setSpoken;
	const answer = (yes: boolean) => {
		question?.answer(yes);
		setQuestion(null);
	};
	return (
		<>
			<p role="status" className="sr-only">
				{spoken}
			</p>
			<Sonner
				position="bottom-center"
				offset={{ bottom: 28 }}
				mobileOffset={{ bottom: 112, left: 0, right: 0 }}
				toastOptions={{
					unstyled: true,
					classNames: {
						toast:
							"inset-x-0 mx-auto flex w-fit max-w-[min(32rem,calc(100vw-2rem))] items-center gap-2 rounded-3xl bg-sun px-5 py-3 font-cute text-lg/snug text-plum shadow-[0_0_0_4px_#fff,0_12px_22px_var(--shade)]",
						error: "!bg-[#ffc9da]",
						icon: "hidden",
					},
				}}
			/>
			<AlertDialog open={question !== null} onOpenChange={(open) => !open && answer(false)}>
				<AlertDialogContent className="max-h-[90dvh] overflow-y-auto">
					<AlertDialogHeader>
						<AlertDialogTitle className="wrap-anywhere">{question?.title ?? "确认一下"}</AlertDialogTitle>
						<AlertDialogDescription className="wrap-anywhere">{question?.text}</AlertDialogDescription>
					</AlertDialogHeader>
					<AlertDialogFooter>
						<AlertDialogCancel>取消</AlertDialogCancel>
						<AlertDialogAction variant={question?.danger ? "danger" : "default"} onClick={() => answer(true)}>
							{question?.label ?? "继续"}
						</AlertDialogAction>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>
		</>
	);
}
