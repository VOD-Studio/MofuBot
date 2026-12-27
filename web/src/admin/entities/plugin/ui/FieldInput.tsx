import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Check, Field, Text, type Value } from "#admin/shared/ui/field.tsx";
import { Decimal } from "#admin/shared/ui/number.tsx";
import { localField } from "../lib/text.ts";
import type { PluginField, Values } from "../model/types.ts";

/** 插件的一个输入框。saved 表示密钥已经存过 */
export function FieldInput({
	field: given,
	value,
	saved,
	onChange,
}: { field: PluginField; value: Values[string] | undefined; saved?: boolean } & Pick<Value<Values[string]>, "onChange">) {
	const field = localField(given, useLanguage());
	const current = value ?? field.default;
	if (field.type === "boolean")
		return <Check label={field.label} help={field.help} note={field.note} value={Boolean(current)} onChange={onChange} />;
	return (
		<Field label={field.required ? `${field.label}（必填）` : field.label} help={field.help} note={field.note}>
			{field.type === "number" ? (
				<Decimal label={field.label} value={Number(current ?? 0)} onChange={onChange} />
			) : field.type === "select" ? (
				<Choice
					value={String(current ?? "")}
					onChange={onChange}
					options={[
						...(field.required ? [] : [{ value: "", label: "未选择" }]),
						...(field.options ?? []).map((o) => ({ value: o, label: o })),
					]}
				/>
			) : (
				<Text
					type={field.type === "secret" ? "password" : "text"}
					value={String(current ?? "")}
					placeholder={saved ? "已保存，留空不改，填 - 清除" : ""}
					onChange={onChange}
				/>
			)}
		</Field>
	);
}
