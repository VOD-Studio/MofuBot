import { refresh, useData } from "#admin/shared/api/query.ts";
import { Mini } from "#admin/shared/ui/button.tsx";
import { Hint, Tag } from "#admin/shared/ui/display.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import type { Tone } from "#admin/shared/ui/tone.ts";
import { moment, when } from "#common/format.ts";

interface SiteMood {
	text: string;
	at?: string;
	valence?: number;
	arousal?: number;
	intensity?: number;
	source?: string;
}

interface SiteState {
	plugin: string;
	scope_kind: string;
	room_id?: string;
	summary?: string;
	activity?: string;
	wake_state?: string;
	updated_at: string;
	valid_until: string;
	frequency_factor?: number;
	silence_mode?: string;
	silence_reason?: string;
	voice_style?: string;
}

interface DecisionReason {
	plugin: string;
	summary?: string;
	effect?: string;
}

interface SiteDecision {
	room_id: string;
	room_name?: string;
	at: string;
	spoke: boolean;
	why: string;
	source?: string;
	reasons?: DecisionReason[];
}

interface SiteVoiceTrace {
	at: string;
	room_id?: string;
	language: string;
	empathy_mode?: string;
	performance?: string;
	sources?: string[];
	instructions?: string;
	speed?: number;
	events?: string[];
	suppressed?: string[];
}

interface SiteNotify {
	plugin: string;
	category?: string;
	status: string;
	reason?: string;
	room_id?: string;
	created_at: string;
}

interface SiteDiagnostics {
	site_id: string;
	persona_id: string;
	persona_name: string;
	timezone: string;
	chat_enabled: boolean;
	quiet_now: boolean;
	mood: SiteMood;
	states: SiteState[];
	decisions: SiteDecision[];
	voices: SiteVoiceTrace[];
	notifications: SiteNotify[];
}

const MOOD_SOURCE: Record<string, string> = {
	chat: "聊天互动",
	consider: "旁听判断",
	turn: "即时反应",
	baseline: "平时基础",
};

const PERFORMANCE_LABEL: Record<string, { label: string; tone: Tone }> = {
	speech: { label: "说话", tone: "sky" },
	hum: { label: "轻哼", tone: "lilac" },
	short_sing: { label: "短句清唱", tone: "peach" },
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

function moodSourceLabel(src?: string) {
	if (!src) return "";
	if (src.startsWith("plugin:")) return `插件 ${src.slice("plugin:".length)}`;
	return MOOD_SOURCE[src] ?? src;
}

/** 网站级 6 维脱敏运行诊断：公开心情、安静时段、插件角色状态、群聊决策、语音演绎与主动通知 */
export function DiagnosticsTab({ base }: { base: string }) {
	const path = `${base}/diagnostics`;
	const d = useData<SiteDiagnostics>(path);
	const moodSrc = moodSourceLabel(d.mood.source);
	return (
		<div className="flex flex-col gap-6">
			<Card
				tone="off"
				title="当前运行概况"
				hint="仅展示公开群聊与网站级脱敏信息，不含私聊原文、私聊心情与个人数据。"
				actions={<Mini icon="refresh" label="刷新站点诊断" onClick={() => refresh(path)} />}
			>
				<div className="flex flex-wrap items-center gap-2">
					{d.persona_name && <Tag tone="lilac">角色：{d.persona_name}</Tag>}
					<Tag tone={d.chat_enabled ? "mint" : "off"}>{d.chat_enabled ? "群聊已开启" : "群聊已关闭"}</Tag>
					<Tag tone={d.quiet_now ? "lemon" : "mint"}>{d.quiet_now ? "当前安静时段" : "当前正常活跃"}</Tag>
					<Tag tone="paper">时区：{d.timezone}</Tag>
				</div>
				<div className="flex flex-col gap-2 rounded-3xl bg-paper p-4">
					<div className="flex flex-wrap items-center gap-2">
						<span className="font-cute text-base">公开心情</span>
						{moodSrc && <Tag tone="sky">{moodSrc}</Tag>}
						{d.mood.intensity !== undefined && d.mood.intensity > 0 && (
							<Tag tone="peach">强度 {Math.round(d.mood.intensity * 100)}%</Tag>
						)}
						{d.mood.at && <span className="ml-auto text-mut text-xs">{moment(d.mood.at)}</span>}
					</div>
					<p className="wrap-anywhere text-sm">{d.mood.text || "平静如常"}</p>
				</div>
			</Card>

			<div className="grid items-start gap-6 lg:grid-cols-2">
				<Card title="活跃插件状态" help="这些插件正在影响当前角色的行为频率、静默策略或语音表现。">
					{d.states.length === 0 ? (
						<Hint>当前没有生效中的插件角色状态。</Hint>
					) : (
						<ul className="flex flex-col gap-3">
							{d.states.map((st, idx) => (
								<li key={`${st.plugin}-${st.room_id ?? ""}-${idx}`} className="flex flex-col gap-2 rounded-3xl bg-off p-4">
									<div className="flex flex-wrap items-center gap-2">
										<Tag tone="lilac">{st.plugin}</Tag>
										{st.wake_state && <Tag tone="paper">{st.wake_state}</Tag>}
										{st.frequency_factor !== undefined && <Tag tone="lemon">发言倍率 ×{st.frequency_factor}</Tag>}
										{st.silence_mode && <Tag tone="pink">暂不主动：{st.silence_reason || st.silence_mode}</Tag>}
									</div>
									{st.summary && <p className="wrap-anywhere text-sm">{st.summary}</p>}
									{st.voice_style && <p className="wrap-anywhere text-mut text-sm">声音影响：{st.voice_style}</p>}
									<p className="text-mut text-xs">有效至 {moment(st.valid_until)}</p>
								</li>
							))}
						</ul>
					)}
				</Card>

				<Card title="最近群聊决策" help="回答“刚才为什么没插话或为什么开口了”，仅记录公开群聊，重启后清空。">
					{d.decisions.length === 0 ? (
						<Hint>最近还没有公开群聊的决策记录。</Hint>
					) : (
						<ul className="flex flex-col gap-3">
							{d.decisions.map((item, idx) => (
								<li key={`${item.room_id}-${item.at}-${idx}`} className="flex flex-col gap-1.5 rounded-3xl bg-off p-4">
									<div className="flex flex-wrap items-center gap-2">
										<Tag tone={item.spoke ? "mint" : "off"}>{item.spoke ? "开口回复" : "保持沉默"}</Tag>
										<Tag tone="paper">{item.room_name || item.room_id}</Tag>
										{item.source && <Tag tone="sky">{item.source}</Tag>}
										<span className="ml-auto text-mut text-xs">{when(item.at)}</span>
									</div>
									<p className="wrap-anywhere text-sm">{item.why || "按常规策略处理"}</p>
									{item.reasons && item.reasons.length > 0 && (
										<div className="flex flex-wrap gap-1.5 pt-0.5">
											{item.reasons.map((r, rIdx) => (
												<Tag key={`${r.plugin}-${rIdx}`} tone="lemon">
													{r.plugin}：{r.summary || r.effect}
												</Tag>
											))}
										</div>
									)}
								</li>
							))}
						</ul>
					)}
				</Card>
			</div>

			<div className="grid items-start gap-6 lg:grid-cols-2">
				<Card title="最近语音演绎" help="展示每次公开语音的情绪来源、发声形式、音频标签与共情/冷却拦截，不含对话原文。">
					{d.voices.length === 0 ? (
						<Hint>最近还没有公开语音的演绎记录。</Hint>
					) : (
						<ul className="flex flex-col gap-3">
							{d.voices.map((v, idx) => {
								const perf = PERFORMANCE_LABEL[v.performance || "speech"] ?? {
									label: v.performance || "说话",
									tone: "sky" as Tone,
								};
								return (
									<li key={`${v.at}-${idx}`} className="flex flex-col gap-2 rounded-3xl bg-off p-4">
										<div className="flex flex-wrap items-center gap-2">
											<Tag tone={perf.tone}>{perf.label}</Tag>
											<Tag tone="paper">{v.language}</Tag>
											{v.empathy_mode === "comfort" && <Tag tone="pink">安慰优先</Tag>}
											{v.speed ? <Tag tone="paper">语速 ×{v.speed.toFixed(2)}</Tag> : null}
											<span className="ml-auto text-mut text-xs">{when(v.at)}</span>
										</div>
										{v.sources && v.sources.length > 0 && (
											<div className="flex flex-wrap gap-1.5">
												{v.sources.map((src) => (
													<Tag key={src} tone="mint">
														{src}
													</Tag>
												))}
											</div>
										)}
										{v.events && v.events.length > 0 && <p className="text-mut text-xs">声音细节：{v.events.join("、")}</p>}
										{v.suppressed && v.suppressed.length > 0 && (
											<p className="text-mut text-xs">已抑制：{v.suppressed.join("、")}</p>
										)}
										{v.instructions && <p className="wrap-anywhere text-mut text-sm">{v.instructions}</p>}
									</li>
								);
							})}
						</ul>
					)}
				</Card>

				<Card title="主动通知账本" help="展示插件主动推送的送达与拦截原因，不含通知原文与私聊对象。">
					{d.notifications.length === 0 ? (
						<Hint>这个网站还没有插件主动通知记录。</Hint>
					) : (
						<ul className="flex flex-col gap-2.5">
							{d.notifications.map((n, idx) => {
								const st = NOTIFY_STATUS[n.status] ?? { label: n.status, tone: "off" as Tone };
								const reason = n.reason ? (NOTIFY_REASON[n.reason] ?? n.reason) : "";
								return (
									<li
										key={`${n.created_at}-${idx}`}
										className="flex flex-wrap items-center gap-2 rounded-2xl bg-off px-4 py-2.5 text-sm"
									>
										<Tag tone={st.tone}>{st.label}</Tag>
										<Tag tone="lilac">{n.plugin}</Tag>
										{n.category && <Tag tone="paper">{n.category}</Tag>}
										{reason && <span className="wrap-anywhere text-mut">{reason}</span>}
										<span className="ml-auto text-mut text-xs">{when(n.created_at)}</span>
									</li>
								);
							})}
						</ul>
					)}
				</Card>
			</div>
		</div>
	);
}
