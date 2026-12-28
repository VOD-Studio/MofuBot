import { refresh, useData } from "#admin/shared/api/query.ts";
import { Mini } from "#admin/shared/ui/button.tsx";
import { Hint, Problem, Tag } from "#admin/shared/ui/display.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import type { Tone } from "#admin/shared/ui/tone.ts";
import { moment, number } from "#common/format.ts";

interface DiagnosticBreaker {
	failures: number;
	open: boolean;
	open_until?: string;
}

interface DiagnosticState {
	plugin: string;
	scope_kind: string;
	site_id?: string;
	persona_id?: string;
	room_id?: string;
	summary?: string;
	activity?: string;
	wake_state?: string;
	physical_tags?: string[];
	updated_at: string;
	valid_until: string;
	frequency_factor?: number;
	silence_mode?: string;
	silence_reason?: string;
	voice_style?: string;
}

interface DiagnosticSchedule {
	id: string;
	scope_kind: string;
	site_id?: string;
	room_id?: string;
	kind: string;
	expr: string;
	timezone: string;
	misfire: string;
	next_run_at: string;
	last_run_at?: string;
	last_error?: string;
}

interface DiagnosticNotify {
	plugin: string;
	category?: string;
	status: string;
	reason?: string;
	site_id?: string;
	room_id?: string;
	created_at: string;
}

interface PluginDiagnostics {
	plugin_id: string;
	state: string;
	pid?: number;
	error?: string;
	restarts: number;
	p95_ms?: number;
	recent_errors: string[];
	granted: string[];
	hooks: string[];
	events: string[];
	services: string[];
	breaker?: DiagnosticBreaker;
	states: DiagnosticState[];
	private_user_states: number;
	schedules: DiagnosticSchedule[];
	notifications: DiagnosticNotify[];
	subscriptions: number;
	opt_outs: number;
}

const STATE_LABEL: Record<string, { label: string; tone: Tone }> = {
	running: { label: "运行中", tone: "mint" },
	starting: { label: "启动中", tone: "lemon" },
	stopped: { label: "已停用", tone: "off" },
	failed: { label: "启动失败", tone: "pink" },
};

const SCOPE_LABEL: Record<string, string> = {
	persona: "角色级",
	site: "网站级",
	room: "聊天室级",
	user: "个人级",
	plugin: "插件级",
};

const NOTIFY_STATUS: Record<string, { label: string; tone: Tone }> = {
	sent: { label: "已送达", tone: "mint" },
	suppressed: { label: "已抑制", tone: "lemon" },
	failed: { label: "发送失败", tone: "pink" },
};

const NOTIFY_REASON: Record<string, string> = {
	quiet_hours: "安静时段",
	opted_out: "对方已退订",
	daily_limit: "已达今日上限",
	blocked: "命中屏蔽词",
	duplicate: "幂等去重",
	site_not_found: "网站不存在",
	room_offline: "聊天室未连接",
};

/** 单个插件的 6 维脱敏运行诊断：进程与熔断、活跃角色状态、定时任务、主动通知账本 */
export function Diagnostics({ id }: { id: string }) {
	const path = `plugins/${id}/diagnostics`;
	const d = useData<PluginDiagnostics>(path);
	const status = STATE_LABEL[d.state] ?? { label: d.state, tone: "off" as Tone };
	return (
		<div className="flex flex-col gap-6">
			<Card
				tone="off"
				title="运行状态"
				hint="实时展示进程状态、熔断保护与登记能力，不含私聊与个人原文。"
				actions={<Mini icon="refresh" label="刷新诊断" onClick={() => refresh(path)} />}
			>
				<div className="flex flex-wrap items-center gap-2">
					<Tag tone={status.tone}>{status.label}</Tag>
					{d.pid ? <Tag tone="paper">进程 {d.pid}</Tag> : null}
					{d.p95_ms ? <Tag tone="paper">P95 {number(d.p95_ms)} ms</Tag> : null}
					{d.restarts > 0 && <Tag tone="lemon">重启 {number(d.restarts)} 次</Tag>}
					{d.breaker?.open && (
						<Tag tone="pink">快路径熔断中{d.breaker.open_until ? `，恢复于 ${moment(d.breaker.open_until)}` : ""}</Tag>
					)}
					{d.breaker && !d.breaker.open && d.breaker.failures > 0 && (
						<Tag tone="lemon">快路径连续失败 {number(d.breaker.failures)} 次</Tag>
					)}
					<Tag tone="sky">订阅 {number(d.subscriptions)}</Tag>
					<Tag tone="peach">退订 {number(d.opt_outs)}</Tag>
					{d.private_user_states > 0 && <Tag tone="paper">私密状态 {number(d.private_user_states)} 条（已脱敏）</Tag>}
				</div>
				{d.error && <Problem>{d.error}</Problem>}
				<div className="grid gap-4 pt-1 sm:grid-cols-2 lg:grid-cols-4">
					<CapabilityGroup title="已授权限" items={d.granted} empty="无额外权限" tone="mint" />
					<CapabilityGroup title="对话钩子" items={d.hooks} empty="未注册钩子" tone="sky" />
					<CapabilityGroup title="订阅事件" items={d.events} empty="未订阅事件" tone="lilac" />
					<CapabilityGroup title="公开服务" items={d.services} empty="未公开服务" tone="peach" />
				</div>
			</Card>

			<div className="grid items-start gap-6 lg:grid-cols-2">
				<Card title="活跃角色状态" help="只展示公开角色与群聊状态的有效期及行为影响，私聊与个人状态不在此显示。">
					{d.states.length === 0 ? (
						<Hint>当前没有活跃的公开角色状态。</Hint>
					) : (
						<ul className="flex flex-col gap-3">
							{d.states.map((st, idx) => (
								<li
									key={`${st.scope_kind}-${st.site_id ?? ""}-${st.room_id ?? ""}-${idx}`}
									className="flex flex-col gap-2 rounded-3xl bg-off p-4"
								>
									<div className="flex flex-wrap items-center gap-2">
										<Tag tone="sky">{SCOPE_LABEL[st.scope_kind] ?? st.scope_kind}</Tag>
										{st.wake_state && <Tag tone="lilac">{st.wake_state}</Tag>}
										{st.activity && <Tag tone="paper">{st.activity}</Tag>}
										{st.frequency_factor !== undefined && <Tag tone="lemon">发言倍率 ×{st.frequency_factor}</Tag>}
										{st.silence_mode && <Tag tone="pink">静默：{st.silence_reason || st.silence_mode}</Tag>}
									</div>
									{st.summary && <p className="wrap-anywhere text-sm">{st.summary}</p>}
									{st.voice_style && <p className="wrap-anywhere text-mut text-sm">声音提示：{st.voice_style}</p>}
									<p className="text-mut text-xs">
										更新于 {moment(st.updated_at)}，有效至 {moment(st.valid_until)}
									</p>
								</li>
							))}
						</ul>
					)}
				</Card>

				<Card title="定时任务" help="任务在后台按计划唤醒插件，停用后暂停触发，卸载时自动清理。">
					{d.schedules.length === 0 ? (
						<Hint>还没有登记定时任务。</Hint>
					) : (
						<ul className="flex flex-col gap-3">
							{d.schedules.map((sc) => (
								<li key={sc.id} className="flex flex-col gap-1.5 rounded-3xl bg-off p-4">
									<div className="flex flex-wrap items-center gap-2">
										<code className="font-mono font-semibold text-sm">{sc.id}</code>
										<Tag tone="lemon">{sc.kind}</Tag>
										<Tag tone="paper">{SCOPE_LABEL[sc.scope_kind] ?? sc.scope_kind}</Tag>
									</div>
									<p className="wrap-anywhere text-mut text-sm">
										计划：{sc.expr}（{sc.timezone}，错过策略 {sc.misfire}）
									</p>
									<p className="text-mut text-xs">
										下次执行 {moment(sc.next_run_at)}
										{sc.last_run_at ? `，上次执行 ${moment(sc.last_run_at)}` : ""}
									</p>
									{sc.last_error && <Problem>{sc.last_error}</Problem>}
								</li>
							))}
						</ul>
					)}
				</Card>
			</div>

			<Card title="主动通知记录" hint="仅展示分类、投递结果与抑制原因，不含通知正文与私聊用户。">
				{d.notifications.length === 0 ? (
					<Hint>还没有发过主动通知。</Hint>
				) : (
					<ul className="flex flex-col gap-2">
						{d.notifications.map((n, idx) => {
							const st = NOTIFY_STATUS[n.status] ?? { label: n.status, tone: "off" as Tone };
							const reason = n.reason ? (NOTIFY_REASON[n.reason] ?? n.reason) : "";
							return (
								<li
									key={`${n.created_at}-${idx}`}
									className="flex flex-wrap items-center gap-2 rounded-2xl bg-off px-4 py-2.5 text-sm"
								>
									<Tag tone={st.tone}>{st.label}</Tag>
									{n.category && <Tag tone="paper">{n.category}</Tag>}
									{reason && <span className="wrap-anywhere text-mut">{reason}</span>}
									{n.room_id && <Tag tone="sky">群 {n.room_id}</Tag>}
									<span className="ml-auto text-mut text-xs">{moment(n.created_at)}</span>
								</li>
							);
						})}
					</ul>
				)}
			</Card>

			{d.recent_errors.length > 0 && (
				<Card title="最近错误" hint="持久化保存在插件数据目录中，重启后仍可排查。">
					<ul className="flex flex-col gap-2">
						{d.recent_errors.map((line, idx) => (
							<li key={`${idx}-${line.slice(0, 24)}`} className="wrap-anywhere rounded-2xl bg-off px-4 py-2.5 font-mono text-xs">
								{line}
							</li>
						))}
					</ul>
				</Card>
			)}
		</div>
	);
}

function CapabilityGroup({ title, items, empty, tone }: { title: string; items: string[]; empty: string; tone: Tone }) {
	return (
		<div className="flex min-w-0 flex-col gap-2 rounded-2xl bg-paper p-3.5">
			<h3 className="font-cute text-sm">{title}</h3>
			{items.length === 0 ? (
				<span className="text-mut text-xs">{empty}</span>
			) : (
				<div className="flex flex-wrap gap-1.5">
					{items.map((item) => (
						<Tag key={item} tone={tone}>
							{item}
						</Tag>
					))}
				</div>
			)}
		</div>
	);
}
