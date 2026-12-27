import { refresh, useData } from "#admin/shared/api/query.ts";
import { Mini } from "#admin/shared/ui/button.tsx";
import { Code } from "#admin/shared/ui/copy.tsx";
import { Card } from "#admin/shared/ui/page.tsx";

/** 插件最近写的日志，新的在上面 */
export function Logs({ id }: { id: string }) {
	const { lines } = useData<{ lines: string[] }>(`plugins/${id}/logs`);
	return (
		<Card
			title="最近的日志"
			help="只留最近的，重启后清空。"
			actions={<Mini icon="refresh" label="刷新日志" onClick={() => refresh(`plugins/${id}/logs`)} />}
		>
			<Code>{lines.toReversed().join("\n") || "还没有日志。"}</Code>
		</Card>
	);
}
