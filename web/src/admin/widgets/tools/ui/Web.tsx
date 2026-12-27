import { useState } from "react";
import { roomsOf } from "#admin/entities/audience/model/audience.ts";
import { AudienceFields } from "#admin/entities/audience/ui/AudienceFields.tsx";
import type { Connections, WebAccess } from "#admin/entities/connection/model/types.ts";
import type { Site } from "#admin/entities/site/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Check, Field, Text } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";

export function WebCard({
	data: { settings, search_kinds },
	flip,
	onEdit,
}: {
	data: Connections;
	flip: (patch: Partial<WebAccess>) => Promise<unknown>;
	onEdit: () => void;
}) {
	const { web } = settings;
	const kind = search_kinds.find((k) => k.id === web.search);
	const first = search_kinds.find((k) => !k.needs_key);
	return (
		<Card
			tone="lilac"
			icon="web"
			title="联网"
			hint={kind ? `用${kind.label}搜索` : web.read ? "只读网页，不搜索" : "现在不能上网"}
			actions={
				<>
					{kind && (
						<Button
							onClick={async () => {
								const found = await api<{ service: string; results: number }>("POST", "connections/search");
								toast(`能用，由 ${found.service} 找到 ${found.results} 条`);
							}}
						>
							测一下
						</Button>
					)}
					<Mini icon="edit" label="设置联网" onClick={onEdit} />
				</>
			}
		>
			<div className="grid grid-cols-1 gap-x-9 sm:grid-cols-2 2xl:grid-cols-3">
				<Check
					label="搜索"
					value={web.search !== ""}
					onChange={(on) => flip({ search: on ? (first?.id ?? "") : "", base_url: "", api_key: "" })}
				/>
				<Check label="读网页" value={web.read} onChange={(read) => flip({ read })} />
				{web.read && <Check label="读网页里的图" value={web.images} onChange={(images) => flip({ images })} />}
				<Check label="聊天室里也能联网" value={roomsOf(web) !== "off"} onChange={(on) => flip({ rooms: on ? ["*"] : [] })} />
			</div>
			<Hint>读过外面的内容之后，要改数据的操作都会先问本人。</Hint>
		</Card>
	);
}

export function WebDialog({
	value,
	data,
	sites,
	onClose,
	onSave,
}: {
	value: WebAccess;
	data: Connections;
	sites: Site[];
	onClose: () => void;
	onSave: (web: WebAccess) => Promise<unknown>;
}) {
	const [web, setWeb] = useState(value);
	const kind = data.search_kinds.find((k) => k.id === web.search);
	return (
		<Dialog title="联网" onClose={onClose} onSave={() => onSave(web)}>
			<Field label="用什么搜索" help={kind?.help}>
				<Choice
					value={web.search}
					onChange={(search) => setWeb({ ...web, search, base_url: "", api_key: "" })}
					options={[{ value: "", label: "不搜索" }, ...data.search_kinds.map((k) => ({ value: k.id, label: k.label }))]}
				/>
			</Field>
			{kind && kind.id !== "auto" && (
				<Field label="地址" help={kind.default_base_url && "留空使用默认地址。"}>
					<Text value={web.base_url} placeholder={kind.default_base_url} onChange={(base_url) => setWeb({ ...web, base_url })} />
				</Field>
			)}
			{kind?.needs_key && (
				<Field label="密钥">
					<Text type="password" value={web.api_key} onChange={(api_key) => setWeb({ ...web, api_key })} />
				</Field>
			)}
			<Field label="浏览器地址" help="有了它就能给网页截图，也能读要运行脚本才有内容的网页。没有就不填。">
				<Text value={web.browser} placeholder="http://browser:9222" onChange={(browser) => setWeb({ ...web, browser })} />
			</Field>
			<AudienceFields value={web} sites={sites} onChange={(v) => setWeb({ ...web, ...v })} />
		</Dialog>
	);
}
