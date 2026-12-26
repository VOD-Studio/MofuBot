import { useState } from "react";
import type { ModelConfig, Task, Tested } from "#admin/entities/model/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { refresh, useData } from "#admin/shared/api/query.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { report, toast } from "#admin/shared/ui/feedback.tsx";
import { Card, Page } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { missingTasks, passed, type Tests, tested } from "../model/tasks.ts";
import type { Detected } from "../model/types.ts";
import { Sources } from "./Sources.tsx";
import { TaskDialog, TaskTile, WebTile } from "./Tasks.tsx";

export function ModelsPage() {
	const data = useData<ModelConfig>("models");
	const [task, setTask] = useState<Task | null>(null);
	const [tests, setTests] = useState<Tests>({});
	const [detecting, setDetecting] = useState(false);
	const missing = missingTasks(data);
	const usable = data.providers.filter((p) => p.enabled);
	const detect = async (ids: string[]) => {
		setDetecting(true);
		try {
			let left: string[] = [];
			for (const id of ids) {
				left = (await api<Detected>("POST", `providers/${id}/detect`)).missing.map(served);
				if (left.length === 0) break;
			}
			toast(left.length === 0 ? "每一项都有模型了" : `还缺${left.join("、")}，可以再加一个提供它们的来源`);
		} finally {
			setDetecting(false);
			await refresh();
		}
	};
	const testAll = async () => {
		const ids = new Set(Object.entries(data.routes).flatMap(([id, list]) => (tested({ id }) ? list : [])));
		const results = await Promise.all(
			[...ids].map(async (id) => {
				const result = await api<Tested>("POST", `models/${id}/test`).then(
					(found) => ({ ok: true, text: passed(found) }),
					(error) => ({ ok: false, text: error instanceof Error ? error.message : String(error) }),
				);
				setTests((now) => ({ ...now, [id]: result }));
				return result;
			}),
		);
		const failed = results.filter((r) => !r.ok);
		toast(failed.length === 0 ? "都能用。画图和唱歌要收费，没有测" : `${failed.length} 个模型没有通过，打开对应的任务看原因`);
	};
	return (
		<Page title="模型" actions={data.models.length > 0 && <Button onClick={testAll}>测一遍</Button>}>
			<Columns className="lg:grid-cols-[minmax(0,1fr)_22rem] 2xl:grid-cols-[minmax(0,1fr)_26rem]">
				<Column label="任务分配" className="gap-4">
					<Card
						tone="lemon"
						tape
						className="py-3! pr-3!"
						title={
							<span role="status" className="text-[19px]">
								{detecting
									? "正在逐个试用模型，可能要一两分钟"
									: usable.length === 0
										? "先添加一个来源，模型会自动选好"
										: missing.length > 0
											? `${missing.map((t) => t.label).join("、")}还缺模型`
											: "全部配好啦"}
							</span>
						}
						actions={
							usable.length > 0 && (
								<Button
									kind="primary"
									state={detecting ? "busy" : undefined}
									disabled={missing.length === 0 && !detecting}
									onClick={() => detect(usable.map((p) => p.id))}
								>
									自动配好
								</Button>
							)
						}
					/>
					<ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,21rem),1fr))] gap-3.5">
						{data.tasks.map((t, i) => (
							<li key={t.id} className="enter" style={{ "--i": i }}>
								<TaskTile task={t} data={data} tests={tests} onOpen={() => setTask(t)} />
							</li>
						))}
						<li className="enter" style={{ "--i": data.tasks.length }}>
							<WebTile speed={data.speed.search} />
						</li>
					</ul>
				</Column>
				<Column>
					<Sources data={data} onAdded={(id) => detect([id]).catch(report)} />
				</Column>
			</Columns>
			{task && <TaskDialog task={task} data={data} tests={tests} onClose={() => setTask(null)} />}
		</Page>
	);
}
