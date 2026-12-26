import { useState } from "react";
import type { Connections, McpServer, WebAccess } from "#admin/entities/connection/model/types.ts";
import type { Site } from "#admin/entities/site/model/types.ts";
import { amend, change, useData } from "#admin/shared/api/query.ts";
import { idFrom } from "#admin/shared/lib/pairs.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Problem, Tag } from "#admin/shared/ui/display.tsx";
import { Check } from "#admin/shared/ui/field.tsx";
import { Die } from "#admin/shared/ui/icon.tsx";
import { Strip } from "#admin/shared/ui/list.tsx";
import { Page } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { type Form, formOf, serverOf } from "../lib/server.ts";
import { AgentsCard } from "./Agents.tsx";
import { FilesCard } from "./Files.tsx";
import { AddServer, ServerFields } from "./Server.tsx";
import { WebCard, WebDialog } from "./Web.tsx";

export function ConnectionsPage() {
	const data = useData<Connections>("connections", ({ settings, status }) => {
		const waiting = settings.servers.some((s) => s.enabled && !status.find((v) => v.id === s.id)?.connected);
		return waiting && 3000;
	});
	const { sites } = useData<{ sites: Site[] }>("sites");
	const [editing, setEditing] = useState<{ form: Form; index: number } | null>(null);
	const [web, setWeb] = useState<WebAccess | null>(null);
	const { settings } = data;
	const save = (patch: Partial<Connections["settings"]>) => change("PUT", "connections", { ...settings, ...patch });
	const flip = (patch: Partial<WebAccess>) =>
		amend<Connections>("connections", ({ settings: now }) => ({ ...now, web: { ...now.web, ...patch } }));
	const saveServer = (index: number, value: McpServer | null) =>
		save({ servers: settings.servers.toSpliced(index, 1, ...(value ? [value] : [])) });
	return (
		<Page title="连接">
			<Columns className="lg:grid-cols-[minmax(0,1fr)_22rem] 2xl:grid-cols-[minmax(0,1fr)_28rem]">
				<Column className="gap-3.5">
					<WebCard data={data} flip={flip} onEdit={() => setWeb(settings.web)} />
					<FilesCard sites={sites} />
					{settings.servers.length > 0 && (
						<ul aria-label="MCP 服务" className="flex flex-col gap-3">
							{settings.servers.map((s, i) => {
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
												<Mini icon="edit" label={`设置 ${s.name}`} onClick={() => setEditing({ form: formOf(s), index: i })} />
											</>
										}
									>
										{s.enabled && status?.error && <Problem>{status.error}</Problem>}
									</Strip>
								);
							})}
						</ul>
					)}
					<AgentsCard agents={settings.agents} sites={sites} onSave={(agents) => save({ agents })} />
				</Column>
				<Column>
					<AddServer
						sites={sites}
						onAdd={(form) =>
							save({
								servers: [
									...settings.servers,
									{
										...serverOf(form),
										id:
											form.value.id ||
											idFrom(
												form.value.name,
												settings.servers.map((s) => s.id),
												"mcp",
											),
									},
								],
							})
						}
					/>
				</Column>
			</Columns>
			{web && <WebDialog value={web} data={data} sites={sites} onClose={() => setWeb(null)} onSave={(web) => save({ web })} />}
			{editing && (
				<Dialog
					title={editing.form.value.name}
					onClose={() => setEditing(null)}
					onSave={() => saveServer(editing.index, serverOf(editing.form))}
					actions={
						<Button
							kind="danger"
							icon="trash"
							label="删除"
							confirm={`删除“${editing.form.value.name}”？`}
							onClick={async () => {
								await saveServer(editing.index, null);
								setEditing(null);
							}}
						/>
					}
				>
					<Check
						label="启用"
						value={editing.form.value.enabled}
						onChange={(enabled) =>
							setEditing({ ...editing, form: { ...editing.form, value: { ...editing.form.value, enabled } } })
						}
					/>
					<ServerFields sites={sites} form={editing.form} onChange={(form) => setEditing({ ...editing, form })} />
				</Dialog>
			)}
		</Page>
	);
}
