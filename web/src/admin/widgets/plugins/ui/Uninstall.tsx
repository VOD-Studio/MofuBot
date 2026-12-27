import { useQuery } from "@tanstack/react-query";
import type { Plugin } from "#admin/entities/plugin/model/types.ts";
import { download } from "#admin/shared/api/client.ts";
import { change, read } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Skeleton } from "#admin/shared/ui/display.tsx";
import { number } from "#common/format.ts";
import { Ask } from "./Ask.tsx";

/** 插件存了多少，没有存过时都是 0 */
export interface Stored {
	records: number;
	people: number;
	rooms: number;
}
export const useStored = (id: string, on = true) =>
	useQuery({ ...read<Stored>(`plugins/${id}/data`), enabled: on, meta: { quiet: true } });

/** 卸载之前说清会删掉什么 */
export function Uninstall({
	plugin: { manifest },
	onClose,
	onDone,
}: {
	plugin: Plugin;
	onClose: () => void;
	onDone: () => void;
}) {
	const { id, name } = manifest;
	const { data, isPending } = useStored(id);
	const records = data?.records ?? 0;
	const whose = [data?.people && `${number(data.people)} 个人`, data?.rooms && `${number(data.rooms)} 个聊天室`]
		.filter(Boolean)
		.join("、");
	return (
		<Ask
			title={`卸载 ${name}？`}
			no="留着"
			yes="卸载"
			danger
			onYes={async () => {
				await change("DELETE", `plugins/${id}`);
				onDone();
			}}
			onClose={onClose}
		>
			{isPending ? (
				<Skeleton className="h-6 w-4/5 rounded-xl" />
			) : (
				<p>
					{records === 0
						? "它的设置会一起删掉。"
						: `它的设置和 ${number(records)} 条记录会一起删掉，删了找不回来。${whose && `里面有 ${whose}的。`}`}
				</p>
			)}
			{records > 0 && (
				<div>
					<Button onClick={() => download(`plugins/${id}/data/export`)}>先下载一份</Button>
				</div>
			)}
		</Ask>
	);
}
