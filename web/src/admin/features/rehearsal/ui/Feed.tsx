import { type ReactNode, useLayoutEffect, useRef, useState } from "react";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Scroll } from "#admin/shared/ui/scroll.tsx";
import { Voice } from "#admin/shared/ui/voice.tsx";
import type { Rehearsal } from "../model/types.ts";

/** 它说的话。mine 时靠右，用在聊天室里 */
export function Said({ texts, sticker, pictures, files, voice, voice_text, mine, why }: Partial<Rehearsal> & { mine?: boolean }) {
	return (
		<div className={cn("pop flex min-w-0 flex-col gap-1.5", mine ? "items-end pl-12" : "items-start")}>
			{texts?.map((text, i) => (
				<p key={i} className={cn("bubble", mine && "mine")}>
					{text}
				</p>
			))}
			{voice && <Voice src={voice} text={voice_text} mine={mine} />}
			{pictures?.map((src) => (
				<img key={src} src={src} alt="它画的图" className="max-h-56 rounded-3xl" />
			))}
			{files?.map((f, i) => (
				<a
					key={`${f.name}-${i}`}
					href={f.data}
					download={f.name}
					className={cn("bubble flex items-center gap-2 underline-offset-4 hover:underline", mine && "mine")}
				>
					<span>📎</span>
					<span className="truncate">{f.name}</span>
				</a>
			))}
			{sticker && (
				// 自己的表情是服务内的路径，插件给的是完整地址
				<img src={sticker.startsWith("/") ? `..${sticker}` : sticker} alt="表情" className="size-28 object-contain" />
			)}
			{why && <p className="text-right text-mut text-sm">{why}</p>}
		</div>
	);
}

export const Typing = ({ children }: { children: ReactNode }) => (
	<p role="status" className="pop flex items-center gap-2 text-mut text-sm">
		<span aria-hidden="true" className="typing">
			<i />
			<i />
			<i />
		</span>
		{children}
	</p>
);

/** 可以滚动的对话。newest 变化时滚到最下面，正在往上翻看时不打扰 */
export function Feed({ label, newest, children }: { label: string; newest: unknown; children: ReactNode }) {
	const box = useRef<HTMLDivElement>(null);
	const following = useRef(true);
	useLayoutEffect(() => {
		if (box.current && following.current) box.current.scrollTop = box.current.scrollHeight;
	}, [newest]);
	return (
		<Scroll
			viewport={box}
			role="log"
			aria-label={label}
			// 里面没有可以聚焦的内容，自己不能聚焦时 Safari 里用键盘滚不动
			tabIndex={0}
			onScroll={(el) => {
				following.current = el.scrollHeight - el.scrollTop - el.clientHeight < 80;
			}}
			className="grow basis-0"
			inner="flex flex-col gap-3.5 px-2.5 py-3"
		>
			{children}
		</Scroll>
	);
}

/** 对话底部的输入框 */
export function Say({
	placeholder,
	busy,
	onSend,
}: {
	placeholder: string;
	busy: boolean;
	onSend: (text: string) => Promise<boolean>;
}) {
	const [text, setText] = useState("");
	const send = async () => {
		const said = text.trim();
		if (!said || busy) return;
		setText("");
		// 没有发成功时放回输入框，方便重发
		if (!(await onSend(said))) setText(said);
	};
	return (
		<form
			className="field flex shrink-0 items-center gap-1.5 py-2 pr-2 pl-5"
			onSubmit={(e) => {
				e.preventDefault();
				e.stopPropagation();
				void send();
			}}
		>
			<input
				aria-label={placeholder}
				placeholder={placeholder}
				autoComplete="off"
				value={text}
				onChange={(e) => setText(e.currentTarget.value)}
				className="h-11 min-w-0 flex-1 bg-transparent text-base"
			/>
			<Button type="submit" kind="primary" icon="send" label="发送" state={busy ? "busy" : ""} />
		</form>
	);
}
