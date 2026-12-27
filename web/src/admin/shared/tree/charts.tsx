import { useState } from "react";
import { number } from "#common/format.ts";
import { cn } from "../lib/utils.ts";
import { useWidth } from "./layout.tsx";
import type { Chart } from "./types.ts";

/** 依次使用，不循环。深浅两套都检查过相邻两种在色觉障碍下也分得清 */
const COLORS = [
	"#e4588a,#e2618f",
	"#2f8fdd,#4096e2",
	"#b98000,#b88a1e",
	"#7a5bd0,#9278e0",
	"#1fa078,#2fa883",
	"#d9652b,#dc6c36",
].map((pair) => `light-dark(${pair})`);
const OTHER = "light-dark(#8d82a6,#8f86a8)";
const colorAt = (i: number) => COLORS[i] ?? OTHER;

/** 刻度取整，最多五档 */
function ticks(low: number, high: number) {
	const span = high - low || 1;
	const rough = span / 4;
	const unit = 10 ** Math.floor(Math.log10(rough));
	const step = ([1, 2, 5, 10].find((n) => n * unit >= rough) ?? 10) * unit;
	const from = Math.floor(low / step) * step;
	const out: number[] = [];
	for (let v = from; v < high + step * 0.999; v += step) out.push(Number(v.toPrecision(12)));
	return out;
}

const HEIGHT = 220;
const PAD = { top: 10, bottom: 26, left: 46, right: 10 };

export function ChartNode(chart: Chart) {
	const { kind, labels, series, unit = "", summary } = chart;
	const [ref, width] = useWidth<HTMLDivElement>();
	const [at, setAt] = useState<number>();
	const [table, setTable] = useState(false);
	const parts = kind === "pie" ? labels : series.map((s) => s.name);
	const text = (v: number | undefined) => (v === undefined ? "—" : `${number(v)}${unit && ` ${unit}`}`);
	return (
		<figure ref={ref} className="relative flex w-full min-w-0 flex-col gap-2">
			{(parts.length > 1 || kind === "pie") && (
				<ul className="flex flex-wrap gap-x-4 gap-y-1 text-sm">
					{parts.map((name, i) => (
						<li key={i} className="flex min-w-0 items-center gap-1.5">
							<span
								aria-hidden="true"
								className={cn("shrink-0 rounded-[3px]", kind === "line" ? "h-0.75 w-4" : "size-3")}
								style={{ background: colorAt(i) }}
							/>
							<span className="truncate">{name}</span>
							{kind === "pie" && <span className="text-mut tabular-nums">{text(series[0]?.values[i])}</span>}
						</li>
					))}
				</ul>
			)}
			{table ? (
				<div className="max-h-64 overflow-auto rounded-3xl bg-off p-3">
					<table className="w-full text-sm tabular-nums">
						<thead>
							<tr className="text-left text-mut">
								<td />
								{series.map((s, i) => (
									<th key={i} className="px-2 py-1 text-right font-normal">
										{s.name}
									</th>
								))}
							</tr>
						</thead>
						<tbody>
							{labels.map((label, i) => (
								<tr key={i}>
									<th className="px-2 py-1 text-left font-normal">{label}</th>
									{series.map((s, n) => (
										<td key={n} className="px-2 py-1 text-right">
											{text(s.values[i])}
										</td>
									))}
								</tr>
							))}
						</tbody>
					</table>
				</div>
			) : kind === "pie" ? (
				<Pie values={series[0]?.values ?? []} labels={labels} at={at} onAt={setAt} text={text} summary={summary} />
			) : (
				width > 0 && <Plot chart={chart} width={width} at={at} onAt={setAt} text={text} />
			)}
			<figcaption className="flex items-start justify-between gap-3 text-mut text-sm">
				<span className="wrap-anywhere min-w-0">{summary}</span>
				<button
					type="button"
					className="shrink-0 rounded-lg px-1 underline underline-offset-4 hover:text-ink"
					onClick={() => setTable(!table)}
				>
					{table ? "看图" : "看数字"}
				</button>
			</figcaption>
		</figure>
	);
}

interface Hover {
	at: number | undefined;
	onAt: (at: number | undefined) => void;
	text: (v: number | undefined) => string;
}

function Plot({ chart: { kind, labels, series, summary }, width, at, onAt, text }: { chart: Chart; width: number } & Hover) {
	const all = series.flatMap((s) => s.values);
	const marks = ticks(kind === "line" ? Math.min(...all, 0) : Math.min(0, ...all), Math.max(...all, 0) || 1);
	const low = marks[0] ?? 0;
	const high = marks.at(-1) ?? 1;
	const inner = width - PAD.left - PAD.right;
	const y = (v: number) => PAD.top + (HEIGHT - PAD.top - PAD.bottom) * (1 - (v - low) / (high - low || 1));
	const band = inner / Math.max(1, labels.length);
	const x = (i: number) => PAD.left + band * (i + 0.5);
	const each = Math.min(24, Math.max(2, (band * 0.72 - 2 * (series.length - 1)) / series.length));
	// 横轴的字隔几个写一个，免得挤在一起
	const widest = Math.max(...labels.map((l) => [...l].reduce((n, c) => n + (c > "\u2000" ? 13 : 7.5), 0))) + 14;
	const every = Math.max(1, Math.ceil(widest / band));
	const find = (clientX: number, box: DOMRect) =>
		Math.max(0, Math.min(labels.length - 1, Math.floor(((clientX - box.left) * (width / box.width) - PAD.left) / band)));
	const path = (values: number[]) => values.map((v, i) => `${i ? "L" : "M"}${x(i).toFixed(1)} ${y(v).toFixed(1)}`).join("");
	const bar = (v: number, left: number) => {
		const [top, base] = [y(Math.max(v, 0)), y(Math.min(v, 0))];
		const r = Math.min(4, each / 2, Math.abs(base - top));
		// 只有数据那一头是圆的
		return v >= 0
			? `M${left} ${base}V${top + r}Q${left} ${top} ${left + r} ${top}H${left + each - r}Q${left + each} ${top} ${left + each} ${top + r}V${base}Z`
			: `M${left} ${top}V${base - r}Q${left} ${base} ${left + r} ${base}H${left + each - r}Q${left + each} ${base} ${left + each} ${base - r}V${top}Z`;
	};
	return (
		<div className="relative">
			{/* tabIndex 让方向键也能逐个看数字 */}
			<svg
				role="img"
				aria-label={summary}
				viewBox={`0 0 ${width} ${HEIGHT}`}
				width={width}
				height={HEIGHT}
				tabIndex={0}
				className="block max-w-full rounded-2xl"
				onPointerMove={(e) => onAt(find(e.clientX, e.currentTarget.getBoundingClientRect()))}
				onPointerLeave={() => onAt(undefined)}
				onBlur={() => onAt(undefined)}
				onKeyDown={(e) => {
					const by = e.key === "ArrowRight" ? 1 : e.key === "ArrowLeft" ? -1 : 0;
					if (!by) return;
					e.preventDefault();
					onAt(Math.max(0, Math.min(labels.length - 1, (at ?? (by > 0 ? -1 : labels.length)) + by)));
				}}
			>
				{marks.map((v) => (
					<g key={v}>
						<line
							x1={PAD.left}
							x2={width - PAD.right}
							y1={y(v)}
							y2={y(v)}
							stroke="var(--ink)"
							strokeOpacity={v === 0 ? 0.3 : 0.1}
						/>
						<text x={PAD.left - 8} y={y(v) + 4} textAnchor="end" fontSize="12" fill="var(--mut)">
							{number(v)}
						</text>
					</g>
				))}
				{labels.map(
					(label, i) =>
						i % every === 0 && (
							<text key={i} x={x(i)} y={HEIGHT - 7} textAnchor="middle" fontSize="12" fill="var(--mut)">
								{label}
							</text>
						),
				)}
				{at !== undefined && kind !== "bar" && (
					<line x1={x(at)} x2={x(at)} y1={PAD.top} y2={HEIGHT - PAD.bottom} stroke="var(--ink)" strokeOpacity="0.35" />
				)}
				{series.map((s, n) =>
					kind === "bar" ? (
						s.values.map((v, i) => (
							<path
								key={`${n},${i}`}
								d={bar(v, x(i) - (series.length * (each + 2) - 2) / 2 + n * (each + 2))}
								fill={colorAt(n)}
								opacity={at === undefined || at === i ? 1 : 0.45}
							/>
						))
					) : (
						<g key={n}>
							{kind === "area" && s.values.length > 0 && (
								<path
									d={`${path(s.values)}L${x(s.values.length - 1)} ${y(Math.max(low, 0))}L${x(0)} ${y(Math.max(low, 0))}Z`}
									fill={colorAt(n)}
									opacity="0.12"
								/>
							)}
							<path
								d={path(s.values)}
								fill="none"
								stroke={colorAt(n)}
								strokeWidth="2"
								strokeLinejoin="round"
								strokeLinecap="round"
							/>
							{s.values.map(
								(v, i) =>
									(i === at || (at === undefined && i === s.values.length - 1)) && (
										<circle key={i} cx={x(i)} cy={y(v)} r="4.5" fill={colorAt(n)} stroke="var(--card)" strokeWidth="2" />
									),
							)}
						</g>
					),
				)}
			</svg>
			{at !== undefined && (
				<Readout
					left={(x(at) / width) * 100}
					title={labels[at] ?? ""}
					rows={series.map((s, i) => ({ name: s.name, value: text(s.values[at]), color: colorAt(i) }))}
				/>
			)}
		</div>
	);
}

const Readout = ({
	left,
	title,
	rows,
}: {
	left: number;
	title: string;
	rows: { name: string; value: string; color: string }[];
}) => (
	<div
		role="status"
		className="pointer-events-none absolute top-0 z-10 w-max max-w-56 rounded-2xl bg-[light-dark(#43355f,#1d1730)] px-3 py-2 text-sm text-white shadow-[0_10px_20px_-6px_var(--shade)]"
		style={left > 50 ? { right: `calc(${100 - left}% + 12px)` } : { left: `calc(${left}% + 12px)` }}
	>
		<p className="text-white/75">{title}</p>
		{rows.map((r, i) => (
			<p key={i} className="flex items-center gap-2">
				<span aria-hidden="true" className="h-0.75 w-3.5 shrink-0 rounded-full" style={{ background: r.color }} />
				<b className="font-semibold tabular-nums">{r.value}</b>
				<span className="truncate text-white/75">{r.name}</span>
			</p>
		))}
	</div>
);

function Pie({ values, labels, at, onAt, text, summary }: { values: number[]; labels: string[]; summary: string } & Hover) {
	const total = values.reduce((sum, v) => sum + Math.max(0, v), 0);
	let turned = 0;
	const point = (part: number, r: number) => {
		const a = part * 2 * Math.PI - Math.PI / 2;
		return `${(100 + r * Math.cos(a)).toFixed(2)} ${(100 + r * Math.sin(a)).toFixed(2)}`;
	};
	return (
		<div className="relative mx-auto w-full max-w-56">
			<svg role="img" aria-label={summary} viewBox="0 0 200 200" onPointerLeave={() => onAt(undefined)}>
				{values.map((v, i) => {
					const part = total ? Math.max(0, v) / total : 0;
					const from = turned;
					turned += part;
					if (!part) return null;
					// 整个圆不能用一段弧画
					const to = part > 0.9999 ? from + 0.9999 : turned;
					const big = to - from > 0.5 ? 1 : 0;
					return (
						<path
							key={i}
							d={`M${point(from, 94)}A94 94 0 ${big} 1 ${point(to, 94)}L${point(to, 56)}A56 56 0 ${big} 0 ${point(from, 56)}Z`}
							fill={colorAt(i)}
							stroke="var(--card)"
							strokeWidth="2.5"
							opacity={at === undefined || at === i ? 1 : 0.45}
							onPointerEnter={() => onAt(i)}
						/>
					);
				})}
			</svg>
			<div className="pointer-events-none absolute inset-0 grid place-content-center px-14 text-center">
				<span className="font-cute text-xl/6">{text(at === undefined ? total : values[at])}</span>
				{at !== undefined && <span className="truncate text-mut text-sm">{labels[at]}</span>}
			</div>
		</div>
	);
}
