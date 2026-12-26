import type { McpServer } from "#admin/entities/connection/model/types.ts";
import { lines } from "#admin/shared/lib/lines.ts";
import { pairs } from "#admin/shared/lib/pairs.ts";

/** 填写中的 MCP 服务，请求头等按行编辑 */
export interface Form {
	value: McpServer;
	local: boolean;
	headers: string;
	command: string;
	env: string;
}
export const formOf = (value: McpServer): Form => ({
	value,
	local: value.command.length > 0,
	headers: pairs.from(value.headers, ": "),
	command: lines.from(value.command),
	env: pairs.from(value.env, "="),
});
export const serverOf = ({ value, local, headers, command, env }: Form): McpServer =>
	local
		? { ...value, url: "", headers: {}, command: lines.to(command), env: pairs.to(env, "=") }
		: { ...value, headers: pairs.to(headers, ": "), command: [], env: {} };
