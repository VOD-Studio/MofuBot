import { useNavigate } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import type { PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import type { Settings, Site } from "#admin/entities/site/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { change, refresh, useData } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Combo } from "#admin/shared/ui/choice.tsx";
import { Copyable } from "#admin/shared/ui/copy.tsx";
import { Dialog, SaveBar } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { report, toast } from "#admin/shared/ui/feedback.tsx";
import { Check, Field } from "#admin/shared/ui/field.tsx";
import { Face } from "#admin/shared/ui/icon.tsx";
import { Count } from "#admin/shared/ui/number.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { pickTone, toneAt } from "#admin/shared/ui/tone.ts";
import { type Zone, zones } from "../lib/zones.ts";
import { Colors, Preview } from "./Appearance.tsx";
import { Prompts } from "./Prompts.tsx";
import { Transfer } from "./Transfer.tsx";

const PROCESS_HELP = {
	off: "只看到最后的回答。",
	steps: "看得到用了多久、查了什么、找到哪些网页，不含思考的内容。",
	full: "还能点开看它怎么想的。同一个群里的人都看得到，其中可能提到人设和它记得的事。",
};

export function SettingsTab({ base, site }: { base: string; site: Site }) {
	const navigate = useNavigate();
	const language = useLanguage();
	const saved = useData<Settings>(`${base}/settings`);
	const library = useData<PersonaLibrary>("personas");
	const [draft, setDraft] = useState<Partial<Settings>>({});
	const [key, setKey] = useState("");
	const [places, setPlaces] = useState<Zone[]>([{ value: saved.timezone, label: saved.timezone, group: "" }]);
	// 等页面显示出来再读取
	useEffect(() => {
		const timer = setTimeout(() => setPlaces(zones()), 300);
		return () => clearTimeout(timer);
	}, [language]);
	const value = { ...saved, ...draft };
	const patch = (v: Partial<Settings>) => setDraft((current) => ({ ...current, ...v }));
	const { widget, limits } = value;
	const personas = [library.default, ...library.presets, ...library.personas];
	const duty = library.on_duty[site.id];
	const [picked, setPicked] = useState("");
	const persona = personas.find((p) => p.id === (picked || duty?.persona)) ?? library.default;
	const appoint = async (id: string) => {
		if (picked || id === duty?.persona) return;
		setPicked(id);
		try {
			await change("PUT", `${base}/persona`, { persona_id: id });
			toast("换好了，下一句话就用新的人设");
		} catch (error) {
			report(error);
		} finally {
			setPicked("");
		}
	};
	const limit = (name: keyof Settings["limits"]) => ({
		value: limits[name],
		zero: "不限",
		onChange: (v: number) => patch({ limits: { ...limits, [name]: v } }),
	});
	return (
		<>
			<div className="grid grid-cols-1 gap-x-8 gap-y-9 md:max-xl:grid-cols-2 xl:grid-cols-3">
				<Card title="谁来当值">
					<ul aria-label="人设" className="grid grid-cols-2 gap-3 2xl:grid-cols-[repeat(auto-fill,minmax(8.5rem,1fr))] pt-2.5">
						{personas.map((p, i) => (
							<li key={p.id}>
								<button
									type="button"
									aria-pressed={p === persona}
									aria-busy={p.id === picked}
									onClick={() => void appoint(p.id)}
									className={cn(
										"flex h-31 w-full flex-col items-center justify-center gap-1.5 rounded-[28px] px-3",
										pickTone(toneAt(i), p === persona),
									)}
								>
									<Face src={p.avatar} name={p.name} className="wiggle size-15" />
									<span className="max-w-full truncate font-cute text-base/6">{p.name}</span>
								</button>
							</li>
						))}
					</ul>
					<Hint>
						{duty?.mood.text ? `点一下就换，不用保存。现在的心情：${duty.mood.text}。` : "点一下就换，不用保存。现在心情平静。"}
					</Hint>
					<div>
						<Check
							label="名字和头像跟着人设"
							help="换人设时，网站上聊天账号的名字和头像一起换。人设没有头像时保留原来的。"
							value={value.follow_persona}
							onChange={(follow_persona) => patch({ follow_persona })}
						/>
						<Check
							label="保留长期记忆"
							help="聊天窗口按登录用户，聊天室按聊天室，互不相通。"
							value={value.memory}
							onChange={(memory) => patch({ memory })}
						/>
						<Count
							label="对话保留"
							unit="天"
							zero="一直"
							value={value.retention_days}
							onChange={(retention_days) => patch({ retention_days })}
						/>
					</div>
					<Field label="时区">
						<Combo value={value.timezone} onChange={(timezone) => patch({ timezone })} options={places} />
					</Field>
				</Card>
				<Card title="网站角落的聊天窗口">
					<Check label="在网站上显示" value={widget.enabled} onChange={(enabled) => patch({ widget: { ...widget, enabled } })} />
					<Preview widget={widget} name={persona.name} avatar={persona.avatar} />
					<div>
						<Colors value={widget.color} onChange={(color) => patch({ widget: { ...widget, color } })} />
						<div className="flex min-h-13 items-center justify-between gap-3">
							<span>位置</span>
							<Seg
								label="窗口位置"
								value={widget.position}
								onChange={(position) => patch({ widget: { ...widget, position } })}
								items={[
									["left", "左下角"],
									["right", "右下角"],
								]}
							/>
						</div>
						<Check label="没登录也能聊" value={value.guests_allowed} onChange={(guests_allowed) => patch({ guests_allowed })} />
					</div>
					<Field
						label="嵌入代码"
						help={`放在页面末尾。允许嵌入的来源由网站登记：${(site.hello.origins ?? []).join("，") || "还没有登记"}`}
					>
						<Copyable
							text={`<script src="${new URL("../widget.js", location.href).href}" data-site="${site.id}" defer></script>`}
							label="复制代码"
						/>
					</Field>
				</Card>
				<Card title="回答时展示什么">
					<Field label="思考和查找的过程" help={PROCESS_HELP[value.process]}>
						<Seg
							label="过程展示到哪一步"
							value={value.process}
							onChange={(process) => patch({ process })}
							items={[
								["off", "不展示"],
								["steps", "只看步骤"],
								["full", "步骤和思考"],
							]}
						/>
					</Field>
					<Check
						label="长回答边写边显示"
						help="聊天窗口里逐字出现。聊天室里短句仍写完再分条发，长的写在同一条里。"
						value={value.stream}
						onChange={(stream) => patch({ stream })}
					/>
				</Card>
				<div className="flex flex-col gap-6 md:max-xl:col-span-2">
					<Card tone="lemon" tape title="每天最多" hint="访客按来源地址算，后四项整个网站合计。" className="gap-1.5">
						<Count label="访客消息" {...limit("guest_messages")} />
						<Count label="登录用户消息" {...limit("user_messages")} />
						<Count label="token" step={100_000} {...limit("tokens")} />
						<Count label="画图" {...limit("pictures")} />
						<Count label="语音" {...limit("voices")} />
						<Count label="唱歌" {...limit("songs")} />
					</Card>
					<Prompts base={base} />
					<Transfer base={base} />
					<div className="grid grid-cols-2 gap-2.5">
						<Button
							confirm="换掉之后旧密钥立即失效，网站要填上新密钥才能连接。继续？"
							onClick={async () => setKey((await api<{ key: string }>("POST", `${base}/key`)).key)}
						>
							换密钥
						</Button>
						<Button onClick={() => change("PATCH", base, { enabled: !site.enabled })}>{site.enabled ? "停用" : "启用"}</Button>
						<Button
							kind="danger"
							icon="trash"
							className="col-span-2"
							confirm={`删除“${site.name}”以及它的内容、对话和记录？此操作不能撤销。`}
							onClick={async () => {
								await api("DELETE", base);
								await navigate({ to: "/sites", replace: true });
								await refresh();
							}}
						>
							删除网站
						</Button>
					</div>
				</div>
			</div>
			<SaveBar
				dirty={Object.keys(draft).length > 0}
				onSave={async () => {
					await change<Settings>("PUT", `${base}/settings`, { ...(await api<Settings>("GET", `${base}/settings`)), ...draft });
					setDraft({});
				}}
			/>
			{key && (
				<Dialog title="新的密钥" onClose={() => setKey("")}>
					<p>只显示这一次。放在网站服务端的配置里，不要写进页面。</p>
					<Copyable text={key} label="复制密钥" />
				</Dialog>
			)}
		</>
	);
}
