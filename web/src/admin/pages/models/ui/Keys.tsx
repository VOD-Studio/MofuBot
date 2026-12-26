import type { Provider, ProviderKey } from "#admin/entities/model/model/types.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Field, Text } from "#admin/shared/ui/field.tsx";
import { pasteKeys, splitKeys } from "../lib/keys.ts";
import { Sortable } from "./Sortable.tsx";

const TROUBLES: Record<NonNullable<ProviderKey["trouble"]>, string> = {
	limited: "太频繁或额度用完，过一会儿再用",
	broke: "没有余额了",
	refused: "无效或没有权限",
};

/** 来源的密钥：调整先后、移除已有的，或者再加几个，保存后生效 */
export function Keys({ value, onChange }: { value: Provider; onChange: (patch: Partial<Provider>) => void }) {
	const dropped = value.drop_keys ?? [];
	const saved = value.keys ?? [];
	const order = value.key_order ?? [];
	const kept = saved.filter((k) => !dropped.includes(k.id)).sort((a, b) => order.indexOf(a.id) - order.indexOf(b.id));
	const name = (k: ProviderKey) => (k.tail ? `…${k.tail}` : `第 ${saved.indexOf(k) + 1} 个`);
	const added = splitKeys(value.add_keys ?? "").length;
	return (
		<div className="flex flex-col gap-2.5">
			{kept.length > 0 && (
				<Sortable
					label="已保存的密钥"
					items={kept}
					idOf={(k) => k.id}
					nameOf={name}
					onSort={(keys) => onChange({ key_order: keys.map((k) => k.id) })}
				>
					{(k) => (
						<>
							<span className="min-w-0 flex-1">
								<span className="block tabular-nums">{name(k)}</span>
								{k.trouble && <span className="block text-bad text-sm">{TROUBLES[k.trouble]}</span>}
							</span>
							<Button
								kind="plain"
								icon="close"
								label={`移除密钥 ${name(k)}`}
								onClick={() => onChange({ drop_keys: [...dropped, k.id] })}
							/>
						</>
					)}
				</Sortable>
			)}
			<Field
				label={kept.length > 0 ? "再加密钥" : "密钥"}
				help={
					added > 1
						? `会加进 ${added} 个密钥。`
						: "可以一次粘贴多个。平时只用第一个，它限流、没有余额或失效时自动换下一个。加密保存，之后只显示末尾几位。"
				}
			>
				<Text
					type="password"
					value={value.add_keys ?? ""}
					onChange={(add_keys) => onChange({ add_keys })}
					onPaste={(e) => pasteKeys(e, value.add_keys ?? "", (add_keys) => onChange({ add_keys }))}
				/>
			</Field>
		</div>
	);
}
