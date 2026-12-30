import { useState } from "react";
import { updateConnections } from "#admin/entities/connection/api/settings.ts";
import type { Connections, McpServer, WebAccess } from "#admin/entities/connection/model/types.ts";
import type { Site } from "#admin/entities/site/model/types.ts";
import { useData } from "#admin/shared/api/query.ts";
import { idFrom } from "#admin/shared/lib/pairs.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Problem, Tag } from "#admin/shared/ui/display.tsx";
import { Check } from "#admin/shared/ui/field.tsx";
import { Die } from "#admin/shared/ui/icon.tsx";
import { Strip } from "#admin/shared/ui/list.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { type Form, formOf, serverOf } from "../lib/server.ts";
import { FilesCard } from "./Files.tsx";
import { AddServer, ServerFields } from "./Server.tsx";
import { WebCard, WebDialog } from "./Web.tsx";

export function ToolsTab() {
	const data = useData<Connections>("connections", ({ settings, status }) => {
		const waiting = settings.servers.some((s) => {
			if (!s.enabled) return false;
			const st = status.find((v) => v.id === s.id);
			return !st?.connected && !st?.error;
		});
		return waiting && 3000;
	});
	const { sites } = useData<{ sites: Site[] }>("sites");
	const [editing, setEditing] = useState<Form | null>(null);
	const [web, setWeb] = useState<WebAccess | null>(null);
	const { settings } = data;
	const flip = (patch: Partial<WebAccess>) => updateConnections(({ web }) => ({ web: { ...web, ...patch } }));
	const saveServer = (id: string, value: McpServer | null) =>
		updateConnections(({ servers }) => ({
			servers: value
				? servers.map((server) => (server.id === id ? value : server))
				: servers.filter((server) => server.id !== id),
		}));
	return (
		<>
			<Columns className="lg:grid-cols-[minmax(0,1fr)_22rem] 2xl:grid-cols-[minmax(0,1fr)_28rem]">
				<Column className="gap-3.5">
					<WebCard data={data} flip={flip} onEdit={() => setWeb(settings.web)} />
					<FilesCard sites={sites} />
					{settings.servers.length > 0 && (
						<ul aria-label="MCP 服务" className="flex flex-col gap-3">
							{settings.servers.map((s) => {
								const status = data.status.find((v) => v.id === s.id);
								const state = !s.enabled
									? "已停用"
									: status?.connected
										? `${status.tools.length} 个工具`
										: status?.error
											? "没连上"
											: "连接中";
								return (
									<Strip
										key={s.id}
										tone={!s.enabled ? "off" : status?.connected ? "mint" : status?.error ? "pink" : "lemon"}
										media={<Die name={s.name} size={50} />}
										title={s.name}
										hint={status?.connected ? status.tools.join("，") || "没有提供工具" : s.url || s.command.join(" ")}
										actions={
											<>
												<Tag tone={!s.enabled ? "paper" : status?.connected ? "mint" : status?.error ? "pink" : "lemon"}>
													{state}
												</Tag>
												<Mini icon="edit" label={`设置 ${s.name}`} onClick={() => setEditing(formOf(s))} />
											</>
										}
									>
										{s.enabled && status?.error && <Problem>{status.error}</Problem>}
									</Strip>
								);
							})}
						</ul>
					)}
				</Column>
				<Column>
					<AddServer
						sites={sites}
						onAdd={(form) =>
							updateConnections(({ servers }) => ({
								servers: [
									...servers,
									{
										...serverOf(form),
										id:
											form.value.id ||
											idFrom(
												form.value.name,
												servers.map((s) => s.id),
												"mcp",
											),
									},
								],
							}))
						}
					/>
				</Column>
			</Columns>
			{web && (
				<WebDialog
					value={web}
					data={data}
					sites={sites}
					onClose={() => setWeb(null)}
					onSave={(web) => updateConnections(() => ({ web }))}
				/>
			)}
			{editing && (
				<Dialog
					title={editing.value.name}
					onClose={() => setEditing(null)}
					onSave={() => saveServer(editing.value.id, serverOf(editing))}
					actions={
						<Button
							kind="danger"
							icon="trash"
							label="删除"
							confirm={`删除“${editing.value.name}”？`}
							onClick={async () => {
								await saveServer(editing.value.id, null);
								setEditing(null);
							}}
						/>
					}
				>
					<Check
						label="启用"
						value={editing.value.enabled}
						onChange={(enabled) => setEditing({ ...editing, value: { ...editing.value, enabled } })}
					/>
					<ServerFields sites={sites} form={editing} onChange={setEditing} />
				</Dialog>
			)}
		</>
	);
}
