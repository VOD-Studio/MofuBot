import { useEffect, useEffectEvent, useState } from "react";
import { personaOf } from "#admin/entities/persona/lib/library.ts";
import type { PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import { RobotPicker } from "#admin/entities/persona/ui/RobotPicker.tsx";
import { accountOf, blank } from "#admin/entities/platform/lib/platform.ts";
import type { Birth, Platform, PlatformKind } from "#admin/entities/platform/model/types.ts";
import type { Site } from "#admin/entities/site/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { useAction } from "#admin/shared/ui/action.ts";
import { Button, ButtonAway } from "#admin/shared/ui/button.tsx";
import { Hint, Problem } from "#admin/shared/ui/display.tsx";
import { report } from "#admin/shared/ui/feedback.tsx";
import { Advanced, Field, Text, useField } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { Steps, useAdding } from "./adding.tsx";
import { Credentials } from "./PlatformFields.tsx";

/** 加一个 Telegram 机器人：由已经连上的代建，或者自己在 BotFather 建好再贴令牌 */
export function AddTelegram({
	kind,
	sites,
	platforms,
	library,
	robot,
}: {
	kind: PlatformKind;
	sites: Site[];
	platforms: Platform[];
	library: PersonaLibrary;
	robot: string;
}) {
	const { site, home, open, choice } = useAdding(sites, robot);
	// 服务端按同样的顺序挑由谁代建
	const online = platforms
		.filter((p) => p.kind === kind.id && p.status.state === "online" && p.status.bot)
		.sort((a, b) => Number(b.site_id === site?.id) - Number(a.site_id === site?.id) || (a.id < b.id ? -1 : 1));
	const midwife = online[0]?.status.bot?.username;
	const [way, setWay] = useState<"new" | "father">(midwife ? "new" : "father");
	const [value, setValue] = useState(() => ({ ...blank(kind), persona_id: robot }));
	const [name, setName] = useState<string | null>(null);
	const [username, setUsername] = useState("");
	const [birth, setBirth] = useState<(Birth & { base: string }) | null>(null);
	const [state, run] = useAction();
	const called = name ?? personaOf(library, value.persona_id).name;
	const start = async () => {
		// 等到有链接再打开会被浏览器当作弹窗拦下，先开一个空的
		const tab = window.open("about:blank");
		try {
			const base = `sites/${await home()}/births`;
			const made = await api<Birth>("POST", base, {
				username: `${username.trim().replace(/^@/, "").replace(/_bot$/i, "")}_bot`,
				account: { ...accountOf(value), name: called },
			});
			setBirth({ ...made, base });
			if (tab && made.link) tab.location.href = made.link;
		} catch (error) {
			tab?.close();
			throw error;
		}
	};
	const connect = async () => {
		const { platform } = await api<{ platform: Platform }>("PUT", `sites/${await home()}/platforms`, {
			...accountOf(value),
			name: personaOf(library, value.persona_id).name,
		});
		await open(platform.id);
	};
	const only = (secret: boolean) => ({ ...kind, fields: kind.fields.filter((f) => Boolean(f.secret) === secret) });
	return (
		<Card dotted tape title={kind.label} hint={kind.help}>
			{birth ? (
				<Waiting birth={birth} onChange={setBirth} onDone={open} />
			) : (
				<form
					className="flex flex-col gap-4.5"
					onSubmit={(e) => {
						e.preventDefault();
						void run(way === "new" ? start : connect);
					}}
				>
					<Seg
						label="怎么加"
						value={way}
						onChange={setWay}
						items={[
							["new", "直接新建"],
							["father", "用 BotFather"],
						]}
					/>
					{way === "father" ? (
						<>
							<Steps steps={kind.steps} />
							<Credentials kind={only(true)} value={value} onChange={setValue} />
						</>
					) : (
						midwife && (
							<>
								<Field label="名字">
									<Text required value={called} onChange={setName} />
								</Field>
								<Field label="用户名" help="别人在 Telegram 里用它找到机器人，不能和别人的重复，建好以后不能改。">
									<div className="field flex h-12 items-center pr-4.5">
										<Handle value={username} onChange={setUsername} />
										<span className="text-mut">_bot</span>
									</div>
								</Field>
							</>
						)
					)}
					{way === "new" && !midwife ? (
						<Hint>要由一个已经连上的 Telegram 机器人代建，现在还没有。第一个先用 BotFather 建。</Hint>
					) : (
						<>
							<div>
								<h3 className="font-cute text-lg/6.5">由谁接待</h3>
								<RobotPicker
									library={library}
									value={value.persona_id}
									onPick={(persona_id) => setValue({ ...value, persona_id })}
									shown={3}
									className="grid-cols-3"
								/>
							</div>
							{choice}
							{way === "father" && (
								<Advanced>
									<Credentials kind={only(false)} value={value} onChange={setValue} />
								</Advanced>
							)}
							<Button type="submit" kind="primary" state={state}>
								{way === "new" ? "去 Telegram 点确认" : "连接"}
							</Button>
							<Hint>
								{way === "new"
									? `由已经连上的 @${midwife} 代建，你点一次确认就好，令牌会自动拿到。`
									: "已经有机器人的，直接贴它的令牌。第一个机器人只能用这个办法，连上以后两个办法都能用。"}
							</Hint>
						</>
					)}
				</form>
			)}
		</Card>
	);
}

const Handle = ({ value, onChange }: { value: string; onChange: (value: string) => void }) => (
	<input
		{...useField()}
		required
		autoComplete="off"
		autoCapitalize="none"
		spellCheck={false}
		placeholder="例如 my_mofu"
		value={value}
		onChange={(e) => onChange(e.currentTarget.value)}
		className="h-full min-w-0 flex-1 bg-transparent pl-4.5 text-base md:text-[15px]"
	/>
);

/** 等管理员在 Telegram 上点确认 */
function Waiting({
	birth,
	onChange,
	onDone,
}: {
	birth: Birth & { base: string };
	onChange: (birth: (Birth & { base: string }) | null) => void;
	onDone: (id: string) => Promise<unknown>;
}) {
	const { id, base, link, state, other, error } = birth;
	const ask = async (accept: boolean) => {
		const next = await api<Birth>("POST", `${base}/${id}`, { accept });
		onChange({ ...birth, ...next, link, other: next.other, error: next.error });
		if (next.platform) await onDone(next.platform.id);
	};
	const poll = useEffectEvent(() => ask(false));
	useEffect(() => {
		if (state !== "waiting") return;
		let live = true;
		const loop = async () => {
			while (live) {
				await new Promise((resolve) => setTimeout(resolve, 1500));
				if (live) await poll().catch(report);
			}
		};
		void loop();
		return () => {
			live = false;
		};
	}, [state]);
	const again = <Button onClick={() => onChange(null)}>{state === "expired" ? "重新开始" : "取消"}</Button>;
	if (state === "expired")
		return (
			<>
				<Hint>等了 30 分钟还没有确认，这次不算了。</Hint>
				{again}
			</>
		);
	if (state === "other")
		return (
			<>
				<p className="wrap-anywhere">{`刚建好的是 @${other}，和你填的不一样。是你建的吗？`}</p>
				<div className="flex gap-2.5">
					<Button kind="primary" onClick={() => ask(true)}>
						是，接上它
					</Button>
					{again}
				</div>
			</>
		);
	return (
		<>
			<p role="status" className="flex items-center gap-2.5 font-cute text-lg">
				<span className="acting inline-grid" data-state="busy">
					<span className="spinner" aria-hidden="true" />
				</span>
				等你在 Telegram 点确认
			</p>
			<Hint>点了以后这里会自动接上，不用回来填什么。</Hint>
			{error && (
				<>
					<Problem>{`建好了，但还没有接上：${served(error)}`}</Problem>
					<Button onClick={() => ask(true)}>再接一次</Button>
				</>
			)}
			<div className="flex gap-2.5">
				<ButtonAway kind="primary" href={link}>
					打开 Telegram
				</ButtonAway>
				{again}
			</div>
		</>
	);
}
