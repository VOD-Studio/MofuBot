import { useRef, useState } from "react";
import { AudienceFields } from "#admin/entities/audience/ui/AudienceFields.tsx";
import type { CommandButton, CustomCommand } from "#admin/entities/connection/model/types.ts";
import type { Site } from "#admin/entities/site/model/types.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Area, Check, Field, Text } from "#admin/shared/ui/field.tsx";
import { draftOf, MAX_BUTTONS } from "../model/commands.ts";

type ButtonRow = CommandButton & { key: number };

export function CommandDialog({
	command,
	sites,
	onClose,
	onSave,
	onDelete,
}: {
	command?: CustomCommand;
	sites: Site[];
	onClose: () => void;
	onSave: (draft: CustomCommand) => Promise<unknown>;
	onDelete?: () => Promise<unknown>;
}) {
	const nextKey = useRef(1);
	const [draft, setDraft] = useState(() => draftOf(command));
	const [buttons, setButtons] = useState<ButtonRow[]>(() =>
		draftOf(command).buttons.map((b) => ({ ...b, key: nextKey.current++ })),
	);
	const patch = (next: Partial<CustomCommand>) => setDraft((current) => ({ ...current, ...next }));
	const patchButton = (key: number, next: Partial<CommandButton>) =>
		setButtons((list) => list.map((item) => (item.key === key ? { ...item, ...next } : item)));
	const removeButton = (key: number) => setButtons((list) => list.filter((item) => item.key !== key));
	const addButton = () => {
		if (buttons.length < MAX_BUTTONS) {
			setButtons((list) => [...list, { key: nextKey.current++, text: "", url: "" }]);
		}
	};

	return (
		<Dialog
			title={command ? "编辑自定义指令" : "添加自定义指令"}
			onClose={onClose}
			onSave={() => onSave({ ...draft, buttons: buttons.map(({ text, url }) => ({ text, url })) })}
			actions={
				command &&
				onDelete && (
					<Button
						kind="danger"
						icon="trash"
						label="删除"
						confirm={`删除指令“/${command.name}”？`}
						onClick={async () => {
							await onDelete();
							onClose();
						}}
					/>
				)
			}
		>
			<Field
				label="指令名"
				help="最多 32 个字符，以小写英文字母开头，只能包含小写字母、数字和下划线。保存后会自动同步到 Telegram 菜单。"
				note="无需填写开头的 /，例如填写 download 即通过 /download 触发。"
			>
				<Text required placeholder="download" value={draft.name} onChange={(name) => patch({ name })} />
			</Field>
			<Field label="简短说明" note="会显示在 /help 列表和 Telegram 输入 / 时的命令提示里。">
				<Text
					required
					placeholder="查看最新下载链接与镜像"
					value={draft.description}
					onChange={(description) => patch({ description })}
				/>
			</Field>
			<Field label="回复内容" note="支持 **加粗**、`代码`、[文字](https://...)、> 引用块 和 >> 折叠块。">
				<div className="[&>textarea]:max-h-80">
					<Area
						required
						rows={5}
						placeholder="填写触发该指令时发送的文字内容"
						value={draft.reply}
						onChange={(reply) => patch({ reply })}
					/>
				</div>
			</Field>
			<div className="flex flex-col gap-2">
				<div className="flex items-center justify-between gap-2">
					<span className="font-cute text-lg/6.5">链接按钮</span>
					<Button icon="add" disabled={buttons.length >= MAX_BUTTONS} onClick={addButton}>
						添加按钮
					</Button>
				</div>
				<p className="text-mut text-sm">Telegram 中会显示为消息下方的可点按钮，其他渠道会自动附在正文后面。</p>
				{buttons.length > 0 && (
					<ul className="flex flex-col gap-2.5">
						{buttons.map((item, index) => (
							<li key={item.key} className="flex flex-col gap-2 rounded-3xl bg-off p-3 sm:flex-row sm:items-center">
								<Text
									placeholder="按钮文字（如：下载正式版）"
									aria-label={`第 ${index + 1} 个按钮文字`}
									className="sm:w-44 sm:shrink-0"
									value={item.text}
									onChange={(text) => patchButton(item.key, { text })}
								/>
								<Text
									type="url"
									placeholder="https://..."
									aria-label={`第 ${index + 1} 个按钮链接`}
									value={item.url}
									onChange={(url) => patchButton(item.key, { url })}
								/>
								<Mini icon="trash" label={`删除第 ${index + 1} 个按钮`} onClick={() => removeButton(item.key)} />
							</li>
						))}
					</ul>
				)}
			</div>
			<Check
				label="隐藏网页链接预览"
				note="避免在 Telegram 里展开杂乱的网页预览卡片。"
				value={draft.no_preview}
				onChange={(no_preview) => patch({ no_preview })}
			/>
			<Check label="启用" value={draft.enabled} onChange={(enabled) => patch({ enabled })} />
			<AudienceFields value={draft} sites={sites} onChange={patch} />
		</Dialog>
	);
}
