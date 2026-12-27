import { useEffect, useState } from "react";
import { served } from "../i18n/i18n.ts";
import { cn } from "../lib/utils.ts";
import { Button } from "../ui/button.tsx";
import { Skeleton } from "../ui/display.tsx";
import { Face } from "../ui/icon.tsx";
import { Glyph } from "./glyph.tsx";
import { SURFACES } from "./layout.tsx";
import { Nodes } from "./nodes.tsx";
import { useAct } from "./screen.ts";
import type { Empty, Failed, Job, Loading, Progress, Stat, Tone } from "./types.ts";

export const StatNode = ({ value, label, note, tone }: Stat) => (
	<div className={cn("flex min-w-0 flex-col gap-0.5", tone && `rounded-3xl px-4.5 py-3.5 ${SURFACES[tone]}`)}>
		<span className="text-mut text-sm">{label}</span>
		<span className="wrap-anywhere font-cute text-[28px]/8.5">{value}</span>
		{note && <span className="text-mut text-sm">{note}</span>}
	</div>
);

const FILLS: Record<Tone, string> = {
	mint: "bg-[#54cfa5]",
	lemon: "bg-[#ffcf3f]",
	lilac: "bg-[#a98cf5]",
	pink: "bg-[#ff86aa]",
	sky: "bg-[#5fb2fb]",
	muted: "bg-[#a99bc9]",
	danger: "bg-bad",
};
const CLOCK = /^(?:(\d+):)?(\d{1,2}):(\d{2})$/;
/** 写成 1:23 的时间往后走 seconds 秒 */
function later(text: string | undefined, seconds: number) {
	const [, h, m, s] = CLOCK.exec(text ?? "") ?? [];
	if (s === undefined) return text;
	const total = Number(h ?? 0) * 3600 + Number(m) * 60 + Number(s) + Math.floor(seconds);
	const two = (n: number) => String(n).padStart(2, "0");
	const minutes = Math.floor(total / 60);
	return minutes < 60 ? `${minutes}:${two(total % 60)}` : `${Math.floor(minutes / 60)}:${two(minutes % 60)}:${two(total % 60)}`;
}

export function ProgressNode({ value, label, start, end, seconds = 0, tone = "pink" }: Progress) {
	// 收到新的进度就从那里重新走
	const [passed, setPassed] = useState(0);
	useEffect(() => {
		setPassed(0);
		if (!seconds) return;
		const from = performance.now();
		const timer = setInterval(() => setPassed((performance.now() - from) / 1000), 500);
		return () => clearInterval(timer);
	}, [value, seconds, start]);
	const at = Math.min(1, value + (seconds ? passed / seconds : 0));
	const left = (1 - value) * seconds;
	return (
		<div className="flex w-full min-w-0 flex-col gap-1.5">
			<div
				role="progressbar"
				aria-label={label}
				aria-valuemin={0}
				aria-valuemax={100}
				aria-valuenow={Math.round(at * 100)}
				className="h-2.5 overflow-hidden rounded-full bg-[color-mix(in_oklab,var(--ink)_10%,transparent)]"
			>
				<span
					className={cn("block h-full rounded-full transition-[width] duration-500 ease-linear", FILLS[tone])}
					style={{ width: `${at * 100}%` }}
				/>
			</div>
			{(start || end) && (
				<div className="flex justify-between gap-3 text-mut text-xs tabular-nums">
					<span>{later(start, Math.min(passed, left))}</span>
					<span>{end}</span>
				</div>
			)}
		</div>
	);
}

export function EmptyNode({ title, text, icon, children }: Empty) {
	return (
		<div className="flex flex-col items-center gap-2.5 px-4 py-10 text-center">
			{icon ? <Glyph name={icon} size={68} className="rotate-6" /> : <Face name="" className="size-18 rotate-6" />}
			<p className="font-cute text-xl/7">{title}</p>
			{text && <p className="wrap-anywhere max-w-md text-mut">{text}</p>}
			{children && children.length > 0 && (
				<div className="mt-1 flex flex-wrap justify-center gap-2">
					<Nodes nodes={children} />
				</div>
			)}
		</div>
	);
}

/** 出错的一块，其他的照常显示 */
export function Broken({ title, text, onRetry }: { title: string; text?: string; onRetry?: () => unknown }) {
	return (
		<div
			role="alert"
			className="flex flex-wrap items-center gap-x-4 gap-y-3 rounded-3xl bg-pink px-5 py-4 [--field:var(--paper)]"
		>
			<Glyph name="alert" tone="danger" size={26} />
			<div className="min-w-0 flex-1 basis-44">
				<p className="wrap-anywhere font-cute text-lg/6.5">{title}</p>
				{text && <p className="wrap-anywhere text-sm">{served(text)}</p>}
			</div>
			{onRetry && (
				<Button icon="refresh" onClick={onRetry}>
					再试一次
				</Button>
			)}
		</div>
	);
}
export function FailedNode({ title, text, retry }: Failed) {
	const [, act] = useAct();
	return <Broken title={title} text={text} onRetry={retry && (() => act(retry))} />;
}

export const LoadingNode = ({ lines = 3 }: Loading) => (
	<div role="status" aria-label="正在读取" className="flex w-full flex-col gap-2.5">
		{Array.from({ length: lines }, (_, i) => (
			<Skeleton key={i} className={cn("h-5 rounded-xl", i === lines - 1 && lines > 1 && "w-3/5")} />
		))}
	</div>
);

export function JobNode({ label, value, note, state = "running", stop }: Job) {
	const [stopping, act] = useAct();
	return (
		<div className="flex min-w-0 flex-col gap-2 rounded-3xl bg-off px-4.5 py-3.5 [--field:var(--paper)]">
			<div className="flex min-h-8 items-center gap-2.5">
				{state === "running" ? (
					<span className="spinner" aria-hidden="true" />
				) : (
					<Glyph name={state === "done" ? "check" : "alert"} tone={state === "done" ? "mint" : "danger"} size={24} />
				)}
				<span className="wrap-anywhere min-w-0 flex-1 font-cute text-[17px]/6">{label}</span>
				{stop && state === "running" && (
					<Button kind="plain" state={stopping} onClick={() => void act(stop)}>
						停下
					</Button>
				)}
			</div>
			{state === "running" && (
				<div
					role="progressbar"
					aria-label={label}
					aria-valuenow={value < 0 ? undefined : Math.round(value * 100)}
					className="h-2.5 overflow-hidden rounded-full bg-[color-mix(in_oklab,var(--ink)_10%,transparent)]"
				>
					<span
						className={cn("striped block h-full rounded-full", value < 0 ? "packing w-full" : "transition-[width] duration-500")}
						style={value < 0 ? undefined : { width: `${value * 100}%` }}
					/>
				</div>
			)}
			{note && <p className={cn("wrap-anywhere text-sm", state === "failed" ? "text-bad" : "text-mut")}>{note}</p>}
		</div>
	);
}
