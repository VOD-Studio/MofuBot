import { useState } from "react";
import type { Model } from "#admin/entities/model/model/types.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Decimal } from "#admin/shared/ui/number.tsx";
import { yuan } from "#common/format.ts";
import { NO_PRICE, type Price, pickPrice } from "../lib/price.ts";

const prices = () =>
	[
		["price_input", "输入"],
		["price_cached", "缓存"],
		["price_output", "输出"],
	] as const;

/**
 * 不按 token 收费的模型，价格存在 price_input 里，除以 per 得到显示的价格。
 * 说话存的是每百万计费字符的价格，一个汉字算两个字符；唱歌存的是每百万首的价格。
 */
export const UNITS = {
	speech: { label: "念一万个汉字", per: 50 },
	song: { label: "唱一首", per: 1_000_000 },
};
export type Unit = (typeof UNITS)[keyof typeof UNITS];
export const unitOf = (use: string | undefined, speaks?: boolean) =>
	speaks ? UNITS.speech : use === "song" || use === "cover" ? UNITS.song : undefined;

/** 价格。价目表里有时直接显示，不用填写；价格都为 0 表示交给价目表 */
export function Prices({
	value,
	listed,
	unit,
	reference,
	pending,
	onChange,
}: {
	value: Partial<Model>;
	listed?: Price;
	/** 价目表里是其他服务的价格 */
	reference?: boolean;
	/** 价目表还在下载 */
	pending?: boolean;
	/** 不按 token 收费 */
	unit?: Unit;
	onChange: (price: Partial<Price>) => void;
}) {
	const known = Boolean(listed && listed.price_input + listed.price_output > 0);
	const own = !value.price_listed && Boolean(value.price_input || value.price_output);
	const [editing, setEditing] = useState(own);
	const price = known && !editing ? listed : value;
	const rows = unit ? ([["price_input", unit.label]] as const) : prices();
	const scale = unit?.per ?? 1;
	return (
		<div className="flex flex-col gap-1.5">
			<div className="flex h-9 items-center justify-between gap-3">
				<h3 className="font-cute text-lg/6.5">价格</h3>
				<button
					type="button"
					aria-pressed={editing}
					onClick={() => {
						setEditing(!editing);
						onChange(editing ? NO_PRICE : { ...NO_PRICE, ...(known && pickPrice(listed as Price)) });
					}}
					className="h-9 rounded-[14px] bg-off px-3 font-cute text-[15px] transition-colors hover:bg-lilac"
				>
					{editing ? "用价目表的" : "自己填"}
				</button>
			</div>
			<div className={cn("grid gap-2.5 rounded-3xl bg-off p-3 [--field:var(--paper)]", !unit && "grid-cols-3")}>
				{rows.map(([key, label]) => (
					<div key={key} className="flex min-w-0 flex-col items-center gap-1">
						<span className="text-mut text-sm">{label}</span>
						{editing ? (
							<Decimal
								label={`${label}价格`}
								value={(value[key] ?? 0) / scale}
								onChange={(v) => onChange({ [key]: v * scale })}
							/>
						) : (
							<span className={cn("flex h-11 items-center font-cute text-xl", !price?.[key] && "text-base text-mut")}>
								{price?.[key] ? yuan(price[key] / scale) : key === "price_cached" && price?.price_input ? "同输入" : "—"}
							</span>
						)}
					</div>
				))}
			</div>
			<Hint>
				{unit
					? "费用由服务商扣，这里只是估算，1 美元 = 7 元。"
					: editing
						? "每百万 token 的价格，单位是元。“缓存”是命中缓存的输入，留空时和输入相同。"
						: known
							? reference
								? "每百万 token。来源没有公开标价，这是其他服务最常见的价格，仅供参考。"
								: "每百万 token，来自公开价目表，每天更新。"
							: pending
								? "正在下载价目表，稍等就有价格。"
								: value.model
									? "公开价目表里没有这个模型，费用不计入统计。"
									: "选好模型就会带出来，不用填。"}
			</Hint>
		</div>
	);
}
