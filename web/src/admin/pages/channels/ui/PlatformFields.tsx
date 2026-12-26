import type { PlatformAccount, PlatformKind } from "#admin/entities/platform/model/types.ts";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Check, Field, Text, type Value } from "#admin/shared/ui/field.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";

type Fields = Value<PlatformAccount> & { kind: PlatformKind };

/** 连接时要填的，和平台有关 */
export const Credentials = ({ kind, value, onChange }: Fields) =>
	kind.fields.map((f) => (
		<Field key={f.id} label={f.optional ? `${f.label}（可以不填）` : f.label} help={f.help}>
			<Text
				type={f.secret ? "password" : "text"}
				required={!f.optional}
				value={value.config[f.id] ?? ""}
				onChange={(v) => onChange({ ...value, config: { ...value.config, [f.id]: v } })}
			/>
		</Field>
	));

export const Name = ({ kind, value, onChange }: Fields) => (
	<Field label="名称" help={kind.key ? "说明消息从哪里来，它聊天时会知道。" : "只有你看得到，用来区分多个账号。"}>
		<Text required value={value.name} onChange={(name) => onChange({ ...value, name })} />
	</Field>
);

/** 在那里和谁说话 */
export const Manners = ({ kind, value, onChange }: Fields) => (
	<>
		<div className="flex flex-col gap-1.5">
			<span className="font-cute text-lg/6.5">谁可以私聊</span>
			<Seg
				label="谁可以私聊"
				value={value.direct}
				onChange={(direct) => onChange({ ...value, direct })}
				items={[
					["all", "所有人"],
					["linked", "绑定过的人"],
					["none", "不回私聊"],
				]}
			/>
			<Hint>在网站上私聊它，发送 /bind 拿到验证码，再到这里私聊发给它，就绑好了。</Hint>
		</div>
		{kind.abilities.groups && (
			<Check label="在群里说话" value={value.groups} onChange={(groups) => onChange({ ...value, groups })} />
		)}
	</>
);
