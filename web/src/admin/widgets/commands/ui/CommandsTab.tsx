import { useState } from "react";
import { updateCommands } from "#admin/entities/connection/api/settings.ts";
import type { Connections, CustomCommand } from "#admin/entities/connection/model/types.ts";
import type { Site } from "#admin/entities/site/model/types.ts";
import { useData } from "#admin/shared/api/query.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { Empty, Hint, Tag } from "#admin/shared/ui/display.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Strip } from "#admin/shared/ui/list.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { type CommandEdit, editCommands, MAX_COMMANDS } from "../model/commands.ts";
import { CommandDialog } from "./CommandDialog.tsx";

type DialogState = { kind: "add" } | { kind: "edit"; command: CustomCommand };

export function CommandsTab() {
	const { settings } = useData<Connections>("connections");
	const { sites } = useData<{ sites: Site[] }>("sites");
	const [dialog, setDialog] = useState<DialogState | null>(null);
	const close = () => setDialog(null);
	const commands = settings.commands ?? [];
	const full = commands.length >= MAX_COMMANDS;
	const save = (edit: CommandEdit) => updateCommands((list) => editCommands(list, edit));

	return (
		<>
			<Card
				title="自定义指令"
				hint="配置常用的斜杠指令（如 /download、/rules），直接返回固定文案与链接按钮，不消耗模型额度。"
				actions={
					<Button kind="primary" icon="add" disabled={full} onClick={() => setDialog({ kind: "add" })}>
						添加指令
					</Button>
				}
			>
				{full && <Hint>{`最多保存 ${MAX_COMMANDS} 条自定义指令。`}</Hint>}
				{commands.length > 0 ? (
					<ul aria-label="自定义指令" className="flex flex-col gap-3">
						{commands.map((command) => (
							<Strip
								key={command.name}
								tone={command.enabled ? "sky" : "off"}
								media={<Icon name="bolt" size={44} />}
								title={`/${command.name}`}
								hint={command.description}
								actions={
									<>
										{command.buttons.length > 0 && <Tag tone="paper">{`${command.buttons.length} 个按钮`}</Tag>}
										<Tag tone="paper">{command.enabled ? "已启用" : "已停用"}</Tag>
										<Mini icon="edit" label={`设置 /${command.name}`} onClick={() => setDialog({ kind: "edit", command })} />
									</>
								}
							/>
						))}
					</ul>
				) : (
					<Empty title="还没有自定义指令">可以添加 /download、/rules 等快捷指令，并附上下载链接或文档按钮。</Empty>
				)}
			</Card>
			{dialog?.kind === "add" && <CommandDialog sites={sites} onClose={close} onSave={(draft) => save({ kind: "add", draft })} />}
			{dialog?.kind === "edit" && (
				<CommandDialog
					command={dialog.command}
					sites={sites}
					onClose={close}
					onSave={(draft) => save({ kind: "edit", name: dialog.command.name, draft })}
					onDelete={() => save({ kind: "remove", name: dialog.command.name })}
				/>
			)}
		</>
	);
}
