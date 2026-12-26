import { useRef, useState } from "react";
import { change } from "#admin/shared/api/query.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Check, Field, Text } from "#admin/shared/ui/field.tsx";
import { Strip } from "#admin/shared/ui/list.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { when } from "#common/format.ts";
import type { Platform, PlatformAccount, PlatformKind } from "../model/types.ts";

export function EditDialog({
	base,
	kind,
	value,
	existing,
	onClose,
	onKey,
	onScan,
}: {
	base: string;
	kind: PlatformKind;
	value: PlatformAccount;
	existing?: Platform;
	onClose: () => void;
	onKey: (name: string, key: string) => void;
	onScan: () => void;
}) {
	const [form, setForm] = useState(value);
	const patch = (v: Partial<PlatformAccount>) => setForm({ ...form, ...v });
	// 关闭对话框之后再显示密钥，否则会被关闭动作一起收掉
	const made = useRef("");
	const path = `${base}/platforms`;
	return (
		<Dialog
			title={existing ? existing.name : kind.key ? "新的对外接口" : `接到 ${kind.label}`}
			saveLabel={existing ? "保存" : kind.key ? "生成密钥" : "连接"}
			onClose={() => (made.current ? onKey(form.name, made.current) : onClose())}
			onSave={async () => {
				const { id, enabled, name, direct, groups, config } = form;
				const body = { id, kind: kind.id, name, enabled, direct, groups, config };
				made.current = (await change<{ key: string }>("PUT", path, body)).key;
			}}
			actions={
				existing && (
					<Button
						kind="danger"
						icon="trash"
						label="删除"
						confirm={`删除“${existing.name}”？它在那里的聊天记录和记忆会一起删除。`}
						onClick={async () => {
							await change("DELETE", `${path}/${existing.id}`);
							onClose();
						}}
					/>
				)
			}
		>
			{existing ? (
				<Check label="启用" value={form.enabled} onChange={(enabled) => patch({ enabled })} />
			) : (
				kind.steps.length > 0 && (
					<ol className="flex flex-col gap-2 rounded-3xl bg-lilac px-4 py-3.5">
						{kind.steps.map((step, i) => (
							<li key={step} className="flex gap-2.5">
								<span className="font-cute text-lg/6 text-plum">{i + 1}</span>
								<span className="wrap-anywhere min-w-0">{step}</span>
							</li>
						))}
					</ol>
				)
			)}
			{existing?.status.hint && existing.enabled && <Hint>{served(existing.status.hint)}</Hint>}
			{kind.fields.map((f) => (
				<Field key={f.id} label={f.optional ? `${f.label}（可以不填）` : f.label} help={f.help}>
					<Text
						type={f.secret ? "password" : "text"}
						required={!f.optional}
						value={form.config[f.id] ?? ""}
						onChange={(v) => patch({ config: { ...form.config, [f.id]: v } })}
					/>
				</Field>
			))}
			<Field label="名称" help={kind.key ? "说明消息从哪里来，它聊天时会知道。" : "只有你看得到，用来区分多个账号。"}>
				<Text required value={form.name} onChange={(name) => patch({ name })} />
			</Field>
			<div className="flex flex-col gap-1.5">
				<span className="font-cute text-lg/6.5">谁可以私聊</span>
				<Seg
					label="谁可以私聊"
					value={form.direct}
					onChange={(direct) => patch({ direct })}
					items={[
						["all", "所有人"],
						["linked", "绑定过的人"],
						["none", "不回私聊"],
					]}
				/>
				<Hint>在网站上私聊它，发送 /bind 拿到验证码，再到这里私聊发给它，就绑好了。</Hint>
			</div>
			{kind.abilities.groups && <Check label="在群里说话" value={form.groups} onChange={(groups) => patch({ groups })} />}
			{existing && kind.scan && <Button onClick={onScan}>重新扫码</Button>}
			{existing && kind.key && (
				<Button
					icon="key"
					confirm="换一把密钥？旧的马上不能用。"
					onClick={async () => {
						const { key } = await change<{ key: string }>("POST", `${path}/${existing.id}/key`);
						onKey(existing.name, key);
					}}
				>
					换一把密钥
				</Button>
			)}
			{existing && existing.links.length > 0 && <Links path={`${path}/${existing.id}/links`} links={existing.links} />}
		</Dialog>
	);
}

function Links({ path, links }: { path: string; links: Platform["links"] }) {
	const [gone, setGone] = useState<string[]>([]);
	return (
		<section className="flex flex-col gap-1.5">
			<h3 className="font-cute text-lg/6.5">绑定过的人</h3>
			<ul className="flex flex-col gap-2">
				{links
					.filter((l) => !gone.includes(l.person))
					.map((l) => (
						<Strip
							key={l.person}
							tone="sky"
							title={l.name || l.person}
							hint={`网站用户 ${l.owner.replace(/^user:/, "")} · ${when(l.created_at)}`}
							actions={
								<Mini
									icon="close"
									label={`解除 ${l.name || l.person} 的绑定`}
									confirm={`解除“${l.name || l.person}”的绑定？`}
									onClick={async () => {
										await change("DELETE", `${path}?person=${encodeURIComponent(l.person)}`);
										setGone([...gone, l.person]);
									}}
								/>
							}
						/>
					))}
			</ul>
		</section>
	);
}
