import type { ReactNode } from "react";
import type { PlatformAccount, PlatformKind } from "#admin/entities/platform/model/types.ts";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Check, Field, Text, type Value } from "#admin/shared/ui/field.tsx";
import { Count } from "#admin/shared/ui/number.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";

type Fields = Value<PlatformAccount> & { kind: PlatformKind };

/** 选了谁可以私聊以后会怎样 */
const DIRECT = {
	all: () => "",
	linked: (site: string) => `只回绑定了${site}账号的人。别人来说话，它会告诉他怎么绑定。`,
	none: () => "私聊一律不回，绑定也停。",
};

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

/** 在那里和谁说话。site 是能绑定账号的网站，还没有接上时不能选绑定的人。children 接在“在群里回复”后面 */
export const Manners = ({ kind, value, onChange, site, children }: Fields & { site: string; children?: ReactNode }) => (
	<>
		<div className="flex flex-col gap-1.5">
			<span className="font-cute text-lg/6.5">谁可以私聊</span>
			<Seg
				label="谁可以私聊"
				value={value.direct}
				onChange={(direct) => onChange({ ...value, direct })}
				items={[
					["all", "所有人"],
					...(site || value.direct === "linked" ? [["linked", "绑定的人"] as ["linked", string]] : []),
					["none", "不回复"],
				]}
			/>
			{DIRECT[value.direct](site) && <Hint>{DIRECT[value.direct](site)}</Hint>}
		</div>
		<div>
			{kind.abilities.groups && (
				<>
					<Check label="在群里回复" value={value.groups} onChange={(groups) => onChange({ ...value, groups })} />
					{children}
					<Check label="收集群里的表情" value={value.stickers} onChange={(stickers) => onChange({ ...value, stickers })} />
				</>
			)}
			<Check label="记住聊过的事" value={value.remember} onChange={(remember) => onChange({ ...value, remember })} />
		</div>
		<div>
			<h3 className="font-cute text-lg/6.5">每人每天最多</h3>
			<Count
				label="消息"
				zero="不限"
				step={10}
				max={10_000}
				value={value.day_messages}
				onChange={(day_messages) => onChange({ ...value, day_messages })}
			/>
			{kind.abilities.pictures && (
				<Count
					label="画图"
					zero="不限"
					max={10_000}
					value={value.day_pictures}
					onChange={(day_pictures) => onChange({ ...value, day_pictures })}
				/>
			)}
		</div>
	</>
);
