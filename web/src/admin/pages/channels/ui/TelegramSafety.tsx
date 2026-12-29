import type { Platform } from "#admin/entities/platform/model/types.ts";
import { change } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { when } from "#common/format.ts";

const reasons: Record<string, string> = {
	authorization: "凭据验证失败，请到 BotFather 核对令牌。",
	connection: "接口没有正常响应，请检查地址、网络和反向代理。",
	conflict: "收消息的连接冲突，请检查是否有其他程序也在使用这个机器人。",
	rate: "请求过于频繁，请降低发送频率。",
	recipient: "对方无法接收私信，可能还没打开过对话或已屏蔽机器人。",
	permission: "群权限不足或机器人已离群，请核对成员和管理员权限。",
	refused: "Telegram 拒绝了请求，请核对目标和机器人权限。",
};

export function TelegramSafety({ path, platform }: { path: string; platform: Platform }) {
	const { paused, alerts = [] } = platform;
	const unread = alerts.filter((a) => !a.seen);
	const history = alerts.filter((a) => a.seen);
	const rows = (list: typeof alerts) => (
		<ul className="flex flex-col gap-3">
			{list.map((a) => (
				<li key={a.kind} className="flex min-w-0 flex-col items-start gap-1.5 wrap-anywhere">
					<p>{reasons[a.kind] ?? "请求没有成功，请检查消息和目标。"}</p>
					<p className="text-mut text-sm">{`${when(a.at)} · ${a.hits} 次`}</p>
					<code className="max-w-full text-mut text-xs">
						{[a.method, a.status || null, a.detail].filter(Boolean).join(" · ")}
					</code>
					{!a.seen && <Button onClick={() => change("PUT", `${path}/alerts/${a.kind}/seen`, { hits: a.hits })}>标为已读</Button>}
				</li>
			))}
		</ul>
	);
	return (
		<Card
			title={paused ? "已紧急暂停" : "发送与群管理"}
			tone={paused ? "pink" : unread.length ? "lemon" : "off"}
			actions={
				<Button
					kind={paused ? "primary" : "danger"}
					confirm={paused ? "恢复这个机器人的消息发送和群管理？" : undefined}
					onClick={() => change("PUT", `${path}/pause`, { on: !paused })}
				>
					{paused ? "恢复" : "紧急暂停"}
				</Button>
			}
		>
			<Hint>暂停后不再回复、主动发送、删消息或新增处罚。仍可查看连接和解除限制，暂停期间收到的消息不会补回。</Hint>
			{unread.length > 0 && (
				<div role="status" className="flex flex-col gap-3">
					{rows(unread)}
					<Hint>接口报错不代表机器人被封。账号限制和申诉以 Telegram 的 Abuse Notifications 为准。</Hint>
				</div>
			)}
			{history.length > 0 && (
				<details>
					<summary className="cursor-pointer text-mut text-sm open:mb-3">已读告警</summary>
					{rows(history)}
				</details>
			)}
		</Card>
	);
}
