import { useState } from "react";
import { AudienceFields } from "#admin/entities/audience/ui/AudienceFields.tsx";
import type { McpServer } from "#admin/entities/connection/model/types.ts";
import type { Site } from "#admin/entities/site/model/types.ts";
import { useAction } from "#admin/shared/ui/action.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Area, Field, Text } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { type Form, formOf } from "../lib/server.ts";

const EMPTY: McpServer = {
	id: "",
	name: "",
	enabled: true,
	access: "users",
	sites: [],
	people: [],
	rooms: null,
	url: "",
	headers: {},
	command: [],
	env: {},
};

export function AddServer({ sites, onAdd }: { sites: Site[]; onAdd: (form: Form) => Promise<unknown> }) {
	const [form, setForm] = useState(() => formOf(EMPTY));
	const [state, run] = useAction();
	return (
		<Card dotted tape title="添加 MCP 服务" hint="它会多出一批工具。要改数据的，仍然先问本人。">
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
				<ServerFields sites={sites} form={form} onChange={setForm} fresh />
				<Button type="submit" kind="primary" state={state}>
					连接
				</Button>
			</form>
		</Card>
	);
}

export function ServerFields({
	form,
	sites,
	fresh,
	onChange,
}: {
	form: Form;
	sites: Site[];
	fresh?: boolean;
	onChange: (form: Form) => void;
}) {
	const { value } = form;
	const patch = (v: Partial<McpServer>) => onChange({ ...form, value: { ...value, ...v } });
	return (
		<>
			<Seg
				label="连接方式"
				value={form.local ? "command" : "url"}
				onChange={(v) => onChange({ ...form, local: v === "command" })}
				items={[
					["url", "网址"],
					["command", "本机程序"],
				]}
			/>
			<Field label="名称">
				<Text required value={value.name} placeholder="比如：日历" onChange={(name) => patch({ name })} />
			</Field>
			{form.local ? (
				<>
					<Field label="命令" note="每行一个参数，第一行是程序。它能读取 MofuBot 的数据，只运行你信任的程序。">
						<Area required rows={2} value={form.command} onChange={(command) => onChange({ ...form, command })} />
					</Field>
					<Field label="环境变量" note="每行一个，格式为 名称=值。">
						<Area rows={1} value={form.env} onChange={(env) => onChange({ ...form, env })} />
					</Field>
				</>
			) : (
				<>
					<Field label="地址">
						<Text
							type="url"
							required
							value={value.url}
							placeholder="https://example.com/mcp"
							onChange={(url) => patch({ url })}
						/>
					</Field>
					<Field label="请求头" note="没有就不填。每行一个，例如 Authorization: Bearer 密钥。">
						<Area rows={1} value={form.headers} onChange={(headers) => onChange({ ...form, headers })} />
					</Field>
				</>
			)}
			{fresh && (
				<Field label="标识" note="工具名称的前缀，用小写字母，添加后不能改。留空自动生成。">
					<Text value={value.id} placeholder="自动生成" onChange={(id) => patch({ id })} />
				</Field>
			)}
			<AudienceFields value={value} sites={sites} onChange={patch} />
		</>
	);
}
