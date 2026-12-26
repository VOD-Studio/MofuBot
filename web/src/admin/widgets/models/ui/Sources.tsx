import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import type { Model, ModelConfig, Provider } from "#admin/entities/model/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { change } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Die } from "#admin/shared/ui/icon.tsx";
import { Item, List } from "#admin/shared/ui/list.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Scroll } from "#admin/shared/ui/scroll.tsx";
import { yuan } from "#common/format.ts";
import type { KeyBalance } from "../model/types.ts";
import { AddSource, sourceOf } from "./AddSource.tsx";
import { Fate } from "./Cost.tsx";
import { ModelDialog, speechOnly } from "./ModelDialog.tsx";
import { UNITS, unitOf } from "./Prices.tsx";
import { ProviderDialog } from "./ProviderDialog.tsx";

/** 直接显示的服务商数量，其余放进“更多” */
export const SHOWN = 3;
export const CUSTOM = "kind:";

export function Sources({ data, onAdded }: { data: ModelConfig; onAdded: (id: string) => void }) {
	const [chosen, setChosen] = useState("");
	const [editing, setEditing] = useState<Provider | null>(null);
	const [model, setModel] = useState<Partial<Model> | null>(null);
	const provider = data.providers.find((p) => p.id === chosen) ?? data.providers[0];
	const models = data.models.filter((m) => m.provider_id === provider?.id);
	const speaks = speechOnly(data, provider?.id);
	return (
		<div className="flex min-w-0 flex-col gap-4">
			<AddSource data={data} onAdded={onAdded} />
			<List label="已添加的来源">
				{data.providers.map((p) => {
					const count = data.models.filter((m) => m.provider_id === p.id).length;
					const spent = data.spend[p.id] ?? 0;
					return (
						<Item
							key={p.id}
							media={<Die name={p.name} size={42} />}
							title={p.name}
							hint={
								!p.enabled
									? "已停用"
									: p.keys?.some((k) => k.trouble)
										? `${count} 个模型，有密钥用不了`
										: `${count} 个模型${keyCount(p)}${spent > 0 ? "，30 天估算" : ""}`
							}
							end={spent > 0 && <span className="font-cute text-lg">{yuan(spent)}</span>}
							selected={p === provider}
							onClick={() => setChosen(p.id)}
						/>
					);
				})}
			</List>
			{provider && (
				<Card
					key={provider.id}
					tone="off"
					className="gap-2!"
					title={provider.name}
					actions={
						<>
							<Button kind="plain" icon="edit" label={`设置 ${provider.name}`} onClick={() => setEditing(provider)} />
							<Button
								kind="plain"
								icon="add"
								label={`给 ${provider.name} 添加模型`}
								onClick={() => setModel({ provider_id: provider.id })}
							/>
						</>
					}
				>
					<Balance provider={provider} data={data} />
					{provider.twins ? (
						<div className="flex items-center gap-3 rounded-3xl bg-sun/45 py-2 pr-2 pl-4.5">
							<p className="min-w-0 flex-1 text-sm">
								还有 {provider.twins} 个一样的来源，合成一个后，一个密钥用不了会自动换下一个。
							</p>
							<Button
								confirm={`把另外 ${provider.twins} 个一样的来源并进“${provider.name}”？密钥放到一起，重复的模型只留一个，不能撤销。`}
								onClick={() => change("POST", `providers/${provider.id}/merge`)}
							>
								合成一个
							</Button>
						</div>
					) : null}
					{models.length > 0 && (
						<div aria-hidden="true" className="grid grid-cols-[minmax(0,1fr)_4rem_4rem] gap-1.5 text-[13px] text-mut">
							<span>模型</span>
							{speaks ? (
								<span className="col-span-2 text-right">每万字 ¥</span>
							) : (
								<>
									<span className="text-right">输入 ¥</span>
									<span className="text-right">输出 ¥</span>
								</>
							)}
						</div>
					)}
					<Scroll className="-mx-2.5 max-h-80">
						<ul className="flex flex-col gap-1">
							{models.map((m) => (
								<ModelRow key={m.id} model={m} speaks={speaks} onOpen={() => setModel(m)} />
							))}
						</ul>
					</Scroll>
					<Hint>
						{models.length > 0 && speaks
							? "念一万个汉字的估算价格，按 1 美元 = 7 元折算。点开模型可以改。"
							: models.length > 0
								? "每百万 token 的价格，来自社区维护的公开价目表，按 1 美元 = 7 元折算，每天更新；来源没有公开标价时参考其他服务。点开模型可以改。"
								: speaks
									? "还没有模型。点右上角的加号选一个，音色在机器人的“声音”里挑。"
									: "还没有模型。"}
					</Hint>
				</Card>
			)}
			{editing && <ProviderDialog value={editing} data={data} onClose={() => setEditing(null)} />}
			{model && <ModelDialog value={model} data={data} onClose={() => setModel(null)} />}
		</div>
	);
}

/** 密钥数量，只有一个时不提 */
const MONEY: Record<string, (amount: number) => string> = {
	CNY: (v) => `¥${v.toFixed(2)}`,
	USD: (v) => `$${v.toFixed(2)}`,
	credit: (v) => `${Math.floor(v).toLocaleString()} 积分`,
};

/** 来源还剩多少额度。服务商没有提供接口时给出查看的页面 */
function Balance({ provider, data }: { provider: Provider; data: ModelConfig }) {
	const path = `providers/${provider.id}/balance`;
	const {
		data: found,
		isPending,
		isError,
	} = useQuery({
		queryKey: [path],
		queryFn: () => api<{ keys: KeyBalance[] }>("GET", path),
		enabled: provider.has_key,
		staleTime: 60_000,
		meta: { quiet: true },
	});
	if (!provider.has_key) return null;
	const source = sourceOf(provider, data.kinds);
	const vendor = data.vendors.find((v) => sourceOf(v, data.kinds) === source);
	const page = vendor?.billing_url || vendor?.key_url;
	const keys = found?.keys ?? [];
	return (
		<dl aria-busy={isPending} className="flex flex-col gap-1.5 rounded-3xl bg-paper px-4.5 py-2.5 text-sm">
			{keys.length === 0 && (
				<div className="flex min-h-7 items-center justify-between gap-3">
					<dt>余额</dt>
					<dd className="text-right text-mut">
						{isPending ? (
							"…"
						) : page ? (
							<a href={page} target="_blank" rel="noreferrer" className="rounded-md underline underline-offset-4">
								{isError ? "暂时查不到，去它的网站看" : "去它的网站看"}
							</a>
						) : isError ? (
							"暂时查不到"
						) : (
							"它不提供查询"
						)}
					</dd>
				</div>
			)}
			{keys.map((k, i) => (
				<div key={k.id} className="flex min-h-7 items-center justify-between gap-3">
					<dt className="shrink-0 tabular-nums">
						{keys.length === 1 ? "余额" : k.tail ? `密钥 …${k.tail}` : `第 ${i + 1} 个密钥`}
					</dt>
					{k.error ? (
						<dd className="line-clamp-2 wrap-anywhere text-right text-bad" title={k.error}>
							没查到：{k.error}
						</dd>
					) : (
						<dd className={cn("text-right font-cute text-lg/7", k.balances.every((b) => b.amount <= 0) && "text-bad")}>
							{k.balances.map((b) => MONEY[b.unit]?.(b.amount) ?? `${b.amount} ${b.unit}`).join("，")}
						</dd>
					)}
				</div>
			))}
		</dl>
	);
}

const keyCount = ({ has_key, keys = [] }: Provider) =>
	keys.length > 1 ? `，${keys.length} 个密钥` : has_key ? "" : "，没有密钥";

function ModelRow({ model, speaks, onOpen }: { model: Model; speaks: boolean; onOpen: () => void }) {
	const unit = unitOf(model.use, speaks);
	return (
		<li>
			<button
				type="button"
				onClick={onOpen}
				title={model.name}
				className="grid h-11 w-full grid-cols-[minmax(0,1fr)_4rem_4rem] items-center gap-1.5 rounded-[14px] px-2.5 text-left text-sm transition-colors hover:bg-paper"
			>
				<span className="flex min-w-0 items-center gap-1.5">
					<span className="truncate">{model.name}</span>
					<Fate of={model} />
					<span className="sr-only">，设置</span>
				</span>
				{unit ? (
					<span className={cn("col-span-2 text-right tabular-nums", !model.price_input && "text-mut")}>
						{!model.price_input
							? "—"
							: unit === UNITS.song
								? `每首 ${yuan(model.price_input / unit.per).slice(1)}`
								: yuan(model.price_input / unit.per).slice(1)}
					</span>
				) : (
					[model.price_input, model.price_output].map((price, i) => (
						<span key={i} className={cn("text-right tabular-nums", !price && "text-mut")}>
							{price ? yuan(price).slice(1) : "—"}
						</span>
					))
				)}
			</button>
		</li>
	);
}
