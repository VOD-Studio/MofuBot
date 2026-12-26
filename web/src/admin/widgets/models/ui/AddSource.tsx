import { useState } from "react";
import type { ModelConfig, Provider } from "#admin/entities/model/model/types.ts";
import { change } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { useAction } from "#admin/shared/ui/action.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Text } from "#admin/shared/ui/field.tsx";
import { Thumb } from "#admin/shared/ui/segment.tsx";
import { tidyAddress } from "../lib/address.ts";
import { pasteKeys, splitKeys } from "../lib/keys.ts";
import { CUSTOM, SHOWN } from "./Sources.tsx";

/** bare 时不带标题和底色，放在别的色块里 */
export function AddSource({ data, bare, onAdded }: { data: ModelConfig; bare?: boolean; onAdded: (id: string) => void }) {
	const [chosen, setChosen] = useState(data.vendors[0]?.id ?? "");
	const [key, setKey] = useState("");
	const [address, setAddress] = useState("");
	const [state, run] = useAction();
	const vendor = data.vendors.find((v) => v.id === chosen);
	const kind = data.kinds.find((k) => CUSTOM + k.id === chosen);
	const first = data.vendors.slice(0, SHOWN);
	const elsewhere = !first.some((v) => v.id === chosen);
	// 换服务商时清掉密钥，免得发给另一家
	const adding: Partial<Provider> = {
		kind: vendor?.kind ?? kind?.id,
		base_url: vendor?.base_url ?? tidyAddress(address, kind?.id ?? ""),
	};
	const keys = splitKeys(key).length;
	// 已经有同一个来源时，密钥加进去，不另外添加
	const same = keys > 0 && data.providers.find((p) => plain(p) && sourceOf(p, data.kinds) === sourceOf(adding, data.kinds));
	const pick = (id: string) => {
		setChosen(id);
		setKey("");
	};
	return (
		<form
			className={cn("flex flex-col gap-3", !bare && "sheet-dots rounded-4xl p-5")}
			onSubmit={(e) => {
				e.preventDefault();
				void run(async () => {
					if (same) {
						const { keys: now = [] } = await change<Provider>("PUT", "providers", { ...same, add_keys: key });
						const more = now.length - (same.keys?.length ?? 0);
						toast(more > 0 ? `已经加进“${same.name}”，现在有 ${now.length} 个密钥` : `“${same.name}”里已经有这个密钥了`);
						setKey("");
						setAddress("");
						return;
					}
					const saved = await change<Provider>("PUT", "providers", { ...adding, api_key: key, enabled: true });
					setKey("");
					setAddress("");
					onAdded(saved.id);
				});
			}}
		>
			{!bare && <h2 className="font-cute text-[22px]/7.5">添加来源</h2>}
			{/* biome-ignore lint/a11y/useSemanticElements: 一组按钮，不需要 fieldset 的样式 */}
			<div role="group" aria-label="服务商" className="relative grid grid-cols-2 gap-1.5 font-cute text-base">
				<Thumb className="rounded-2xl bg-sun" />
				{first.map((v) => (
					<button
						key={v.id}
						type="button"
						aria-pressed={v.id === chosen}
						onClick={() => pick(v.id)}
						className="relative h-11 truncate rounded-2xl px-1.5 transition-colors not-aria-pressed:hover:bg-paper aria-pressed:text-plum"
					>
						{v.label}
					</button>
				))}
				<div
					data-on={elsewhere}
					className="relative [&>button]:h-11 [&>button]:justify-center [&>button]:gap-1 [&>button]:rounded-2xl [&>button]:bg-transparent [&>button]:px-1.5 data-[on=true]:[&>button]:text-plum"
				>
					<Choice
						label="更多服务商"
						placeholder="更多"
						value={elsewhere ? chosen : ""}
						onChange={pick}
						options={[
							...data.vendors.slice(SHOWN).map((v) => ({ value: v.id, label: v.label })),
							...data.kinds.map((k) => ({ value: CUSTOM + k.id, label: k.label, group: "其他服务，自己填写地址" })),
						]}
					/>
				</div>
			</div>
			{kind && (
				<Text
					type="text"
					inputMode="url"
					aria-label="接口地址"
					required={!kind.default_base_url}
					placeholder={kind.default_base_url ?? "接口地址，https://"}
					value={address}
					onChange={setAddress}
				/>
			)}
			<div className="field flex items-center gap-1.5 py-1.75 pr-2 pl-4.5">
				<input
					type="password"
					autoComplete="off"
					aria-label="密钥"
					required={Boolean(vendor?.key_url)}
					placeholder={vendor && !vendor.key_url ? "不需要密钥" : "粘贴密钥"}
					value={key}
					onChange={(e) => setKey(e.currentTarget.value)}
					onPaste={(e) => pasteKeys(e, key, setKey)}
					className="h-11 min-w-0 flex-1 bg-transparent text-base"
				/>
				<Button type="submit" kind="primary" state={state}>
					添加
				</Button>
			</div>
			<p className="min-h-10 text-mut text-sm">
				{(vendor?.note ?? kind?.help) && <span className="block">{vendor?.note ?? kind?.help}</span>}
				{same
					? `已经有“${same.name}”，密钥会加进去，一个用不了时自动换下一个。`
					: `密钥只发给${vendor ? ` ${vendor.label}` : "这个地址"}，加密保存。模型会自动试用并配好。有多个密钥可以一起粘贴。`}
				{vendor?.key_url && (
					<a href={vendor.key_url} target="_blank" rel="noreferrer" className="rounded-md underline underline-offset-4">
						去申请密钥
					</a>
				)}
			</p>
		</form>
	);
}

/** 停用的，或者另外设置过请求头和选项的来源，和新添加的不是同一个 */
const plain = ({ enabled, headers, options }: Provider) => enabled && Object.keys({ ...headers, ...options }).length === 0;

/** 来源的种类和地址 */
export const sourceOf = ({ kind, base_url }: Partial<Provider>, kinds: ModelConfig["kinds"]) =>
	`${kind} ${(base_url || kinds.find((k) => k.id === kind)?.default_base_url || "").replace(/\/+$/, "")}`;
