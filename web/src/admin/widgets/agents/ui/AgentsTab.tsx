import { Suspense, useState } from "react";
import { AudienceFields } from "#admin/entities/audience/ui/AudienceFields.tsx";
import { updateConnections } from "#admin/entities/connection/api/settings.ts";
import type { Connections, ExternalAgent } from "#admin/entities/connection/model/types.ts";
import type { Site } from "#admin/entities/site/model/types.ts";
import { useData } from "#admin/shared/api/query.ts";
import { lines } from "#admin/shared/lib/lines.ts";
import { idFrom, pairs } from "#admin/shared/lib/pairs.ts";
import { useAction } from "#admin/shared/ui/action.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Empty, Hint, Skeleton, Tag } from "#admin/shared/ui/display.tsx";
import { Area, Check, Field, Text } from "#admin/shared/ui/field.tsx";
import { Die } from "#admin/shared/ui/icon.tsx";
import { Strip } from "#admin/shared/ui/list.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { type Tone, toneAt } from "#admin/shared/ui/tone.ts";
import { moment } from "#common/format.ts";
import type { AgentRun } from "../model/types.ts";

const EMPTY: ExternalAgent = {
	id: "",
	name: "",
	enabled: true,
	access: "admins",
	sites: [],
	people: [],
	rooms: null,
	skill: "",
	url: "",
	headers: {},
	command: [],
	env: {},
	dir: "",
};

/** 填写中的智能体，多行的内容按输入的样子保存 */
interface Form {
	value: ExternalAgent;
	remote: boolean;
	command: string;
	env: string;
	headers: string;
}
const formOf = (value: ExternalAgent): Form => ({
	value,
	remote: value.url !== "",
	command: lines.from(value.command),
	env: pairs.from(value.env, "="),
	headers: pairs.from(value.headers, ": "),
});
const agentOf = ({ value, remote, command, env, headers }: Form): ExternalAgent =>
	remote
		? { ...value, headers: pairs.to(headers, ": "), command: [], env: {} }
		: { ...value, url: "", headers: {}, command: lines.to(command), env: pairs.to(env, "=") };

/** 把写代码这类要很多步骤的任务交给别的智能体 */
export function AgentsTab() {
	const { settings } = useData<Connections>("connections");
	const { sites } = useData<{ sites: Site[] }>("sites");
	const { agents } = settings;
	const [editing, setEditing] = useState<{ form: Form; index: number } | null>(null);
	const save = (edit: (now: ExternalAgent[]) => ExternalAgent[]) => updateConnections(({ agents }) => ({ agents: edit(agents) }));
	const add = (form: Form) =>
		save((now) => {
			const value = agentOf(form);
			return [
				...now,
				{
					...value,
					id: idFrom(
						value.name,
						now.map((a) => a.id),
						"agent",
					),
				},
			];
		});
	return (
		<>
			<Columns className="lg:grid-cols-[minmax(0,1fr)_22rem] 2xl:grid-cols-[minmax(0,1fr)_28rem]">
				<Column className="gap-6">
					<Hint>写代码、整理一堆文件这类步骤多的事，可以交给别的智能体去做，开始前会先问本人。</Hint>
					{agents.length === 0 ? (
						<Empty title="还没有接上智能体">支持 Agent Client Protocol 的都能接，比如 Codex、Claude Code 和 Gemini CLI。</Empty>
					) : (
						<ul aria-label="智能体" className="flex flex-col gap-3">
							{agents.map((a, i) => (
								<Strip
									key={a.id}
									tone={a.enabled ? toneAt(i) : "off"}
									media={<Die name={a.name} size={50} />}
									title={a.name}
									hint={a.skill || a.url || a.command.join(" ")}
									actions={
										<>
											{!a.enabled && <Tag tone="paper">已停用</Tag>}
											<Mini icon="edit" label={`设置 ${a.name}`} onClick={() => setEditing({ form: formOf(a), index: i })} />
										</>
									}
								/>
							))}
						</ul>
					)}
					<Card title="交代过的任务">
						<Suspense fallback={<Skeleton className="h-24 w-full rounded-3xl" />}>
							<Runs />
						</Suspense>
					</Card>
				</Column>
				<Column>
					<AddAgent sites={sites} onAdd={add} />
				</Column>
			</Columns>
			{editing && (
				<Dialog
					title={editing.form.value.name}
					onClose={() => setEditing(null)}
					onSave={() => save((now) => now.toSpliced(editing.index, 1, agentOf(editing.form)))}
					actions={
						<Button
							kind="danger"
							icon="trash"
							label="删除"
							confirm={`删除“${editing.form.value.name}”？以前的记录会留着。`}
							onClick={async () => {
								await save((now) => now.toSpliced(editing.index, 1));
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
					<AgentFields sites={sites} form={editing.form} onChange={(form) => setEditing({ ...editing, form })} />
				</Dialog>
			)}
		</>
	);
}

function AddAgent({ sites, onAdd }: { sites: Site[]; onAdd: (form: Form) => Promise<unknown> }) {
	const [form, setForm] = useState(() => formOf(EMPTY));
	const [state, run] = useAction();
	return (
		<Card dotted tape title="添加智能体" hint="它自己不来问的操作拦不住，只接你信任的。">
			<form
				className="flex flex-col gap-4"
				onSubmit={(e) => {
					e.preventDefault();
					void run(async () => {
						await onAdd(form);
						setForm(formOf(EMPTY));
					});
				}}
			>
				<AgentFields sites={sites} form={form} onChange={setForm} />
				<Button type="submit" kind="primary" state={state}>
					连接
				</Button>
			</form>
		</Card>
	);
}

function AgentFields({ form, sites, onChange }: { form: Form; sites: Site[]; onChange: (form: Form) => void }) {
	const { value, remote } = form;
	const patch = (v: Partial<ExternalAgent>) => onChange({ ...form, value: { ...value, ...v } });
	return (
		<>
			<Seg
				label="在哪里运行"
				value={remote ? "url" : "command"}
				onChange={(v) => onChange({ ...form, remote: v === "url" })}
				items={[
					["command", "本机程序"],
					["url", "别的机器"],
				]}
			/>
			<Field label="名称">
				<Text required value={value.name} placeholder="比如：Codex" onChange={(name) => patch({ name })} />
			</Field>
			<Field label="它擅长什么" help="MofuBot 看着这句话决定什么时候交给它。">
				<Text value={value.skill} placeholder="比如：改这个网站的代码" onChange={(skill) => patch({ skill })} />
			</Field>
			{remote ? (
				<>
					<Field label="地址" help="用 WebSocket 转发 Agent Client Protocol 的地址。">
						<Text required value={value.url} placeholder="wss://example.com/acp" onChange={(url) => patch({ url })} />
					</Field>
					<Field label="请求头" note="没有就不填。每行一个，例如 Authorization: Bearer 密钥。">
						<Area rows={1} value={form.headers} onChange={(headers) => onChange({ ...form, headers })} />
					</Field>
				</>
			) : (
				<>
					<Field label="命令" note="每行一个参数，第一行是程序。它能读写服务器上的文件，只运行你信任的程序。">
						<Area
							required
							rows={2}
							value={form.command}
							placeholder={"npx\n@agentclientprotocol/codex-acp"}
							onChange={(command) => onChange({ ...form, command })}
						/>
					</Field>
					<Field label="环境变量" note="每行一个，格式为 名称=值，比如它要用的密钥。">
						<Area rows={1} value={form.env} onChange={(env) => onChange({ ...form, env })} />
					</Field>
				</>
			)}
			<Field label="在哪个文件夹里工作" help={remote ? "那台机器上的绝对路径。" : "留空使用 MofuBot 的工作区。"}>
				<Text value={value.dir} placeholder="/srv/project" onChange={(dir) => patch({ dir })} />
			</Field>
			<AudienceFields value={value} sites={sites} noRooms onChange={patch} />
		</>
	);
}

const STATUS: Record<AgentRun["status"], { tone: Tone; label: string }> = {
	running: { tone: "lemon", label: "正在做" },
	done: { tone: "mint", label: "做完了" },
	failed: { tone: "pink", label: "没做成" },
	stopped: { tone: "lilac", label: "停下了" },
};

function Runs() {
	const { runs } = useData<{ runs: AgentRun[] }>(
		"connections/runs",
		({ runs }) => runs.some((r) => r.status === "running") && 3000,
	);
	if (runs.length === 0) return <Hint>还没有交代过任务。</Hint>;
	return (
		<ul className="flex flex-col gap-3">
			{runs.map((r) => (
				<li key={r.id} className="rounded-3xl bg-lilac px-4 py-3">
					<div className="flex items-center gap-2">
						<span className="min-w-0 flex-1 truncate font-cute text-lg/6.5">{r.agent}</span>
						<Tag tone={STATUS[r.status].tone}>{STATUS[r.status].label}</Tag>
					</div>
					<p className="text-mut text-sm">
						{r.owner}，{moment(r.started_at)}
					</p>
					<p className="wrap-anywhere mt-1.5 whitespace-pre-wrap">{r.task}</p>
					{(r.result || r.steps.length > 0) && (
						<details className="mt-1.5">
							<summary className="w-fit cursor-pointer rounded-lg font-cute text-mut">做了 {r.steps.length} 件事</summary>
							{r.steps.length > 0 && (
								<ol className="wrap-anywhere mt-1 list-decimal pl-5 text-sm">
									{r.steps.map((s, i) => (
										<li key={i}>
											{s.title}
											{s.status === "failed" && "（失败）"}
										</li>
									))}
								</ol>
							)}
							<p className="wrap-anywhere mt-2 whitespace-pre-wrap text-[15px]">{r.result}</p>
						</details>
					)}
				</li>
			))}
		</ul>
	);
}
