import { memo } from "react";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Die, tintOf } from "#admin/shared/ui/icon.tsx";
import { LEAVING } from "#admin/shared/ui/leaving.ts";
import { date } from "#common/format.ts";
import type { RoomMemory } from "../model/types.ts";

/** 一件事。指着它时关系图里相关的会亮，所以单独记住，免得整列跟着重画 */
export const Row = memo(function Row({
	memory,
	lit,
	gone,
	onPoint,
	onEdit,
	onForget,
}: {
	memory: RoomMemory;
	lit?: boolean;
	gone: boolean;
	onPoint: (id: string) => void;
	onEdit?: (memory: RoomMemory) => void;
	onForget: (memory: RoomMemory) => Promise<unknown>;
}) {
	const who = memory.person_name || "大家";
	return (
		<li
			data-gone={gone}
			onPointerEnter={(e) => e.pointerType === "mouse" && onPoint(memory.id)}
			onPointerLeave={() => onPoint("")}
			className={cn("flex items-center gap-3 rounded-3xl py-3 pr-2 pl-3.5", tintOf(who), LEAVING, lit && "translate-x-1.5")}
		>
			<Die name={who} round size={40} />
			<div className="min-w-0 flex-1">
				<div className="wrap-anywhere font-cute text-[17px]/6">
					{who} <span className="font-normal font-sans text-mut text-sm">{date(memory.updated_at)}</span>
				</div>
				{memory.persona_name && <p className="wrap-anywhere text-mut text-sm">{`只和${memory.persona_name}在这里的约定`}</p>}
				<p className="wrap-anywhere">{memory.content}</p>
			</div>
			<div className="flex shrink-0">
				{onEdit && <Button kind="plain" icon="edit" label={`编辑：${memory.content}`} onClick={() => onEdit(memory)} />}
				<Button kind="plain" icon="trash" label={`忘掉：${memory.content}`} onClick={() => onForget(memory)} />
			</div>
		</li>
	);
});
