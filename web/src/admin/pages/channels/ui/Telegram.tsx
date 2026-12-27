import { useState } from "react";
import type { PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import { RobotPicker } from "#admin/entities/persona/ui/RobotPicker.tsx";
import { assign } from "#admin/entities/place/api/assign.ts";
import type { Place } from "#admin/entities/place/model/usePlaces.ts";
import { accountOf } from "#admin/entities/platform/lib/platform.ts";
import type { MenuCommand, Platform, PlatformAccount, PlatformKind } from "#admin/entities/platform/model/types.ts";
import { said } from "#admin/entities/plugin/lib/text.ts";
import { siteName } from "#admin/entities/site/model/types.ts";
import { change, useData } from "#admin/shared/api/query.ts";
import { served, useLanguage } from "#admin/shared/i18n/i18n.ts";
import { useSettled } from "#admin/shared/ui/action.ts";
import { Button, ButtonAway } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint, Problem } from "#admin/shared/ui/display.tsx";
import { Check, Toggle } from "#admin/shared/ui/field.tsx";
import { Face } from "#admin/shared/ui/icon.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Column } from "#admin/shared/ui/scroll.tsx";
import { Credentials, Manners, Name } from "./PlatformFields.tsx";
import { Links, Recent, Reconnect, Remove } from "./PlatformParts.tsx";

type Props = { place: Place; platform: Platform; kind: PlatformKind };

/** 一个 Telegram 账号，改了就生效，不用保存 */
export function Telegram({ place, platform, kind, library }: Props & { library: PersonaLibrary }) {
	const base = `sites/${place.site.id}/platforms`;
	const path = `${base}/${platform.id}`;
	const save = (part: Partial<PlatformAccount>) => change("PUT", base, { ...accountOf(platform), ...part });
	const [draft, setDraft] = useSettled<PlatformAccount>(({ direct, groups, stickers, remember, day_messages, day_pictures }) =>
		save({ direct, groups, stickers, remember, day_messages, day_pictures }),
	);
	const { bot, state, error } = platform.status;
	return (
		<>
			<Column className="gap-4">
				{state === "error" && <Reconnect path={base} platform={platform} kind={kind} error={error} />}
				<Looks place={place} platform={platform} onFollow={(on) => save({ profile: on ? "on" : "off" })} />
				<Links path={`${path}/links`} platform={platform} place={place} />
			</Column>
			<Column className="gap-7">
				<Card title="在这里的规矩">
					<Manners kind={kind} value={draft ?? platform} onChange={setDraft} site={place.site.hello.name}>
						{bot && (
							<Check
								label="群里的话都看得到"
								note={
									bot.reads_all
										? "能自己接话。刚打开时，要把它移出群再拉回来才生效；它是群管理员就不用。"
										: "只看得到 @ 它、回复它和发给它的命令，不会自己接话。"
								}
								value={bot.reads_all}
								onChange={(on) => change("PUT", `${path}/reads-all`, { on })}
							/>
						)}
					</Manners>
				</Card>
				<Card title="由谁接待" help="点一下就换，不用保存。换人以后，它在这里的记忆还在。">
					<RobotPicker library={library} value={place.robot.id} onPick={(robot) => assign(place, robot)} shown={3} />
				</Card>
			</Column>
			<Column className="gap-3.5 lg:max-xl:col-span-2">
				<Menu path={`${path}/menu`} own={bot?.own_menu} hidden={platform.hidden} onHide={(hidden) => save({ hidden })} />
				{bot && platform.groups && (
					<Card
						tone="lemon"
						title="把它拉进群"
						hint="在 Telegram 里选一个群"
						actions={<ButtonAway href={`https://t.me/${bot.username}?startgroup=true`}>打开</ButtonAway>}
					/>
				)}
				<Connection path={path} base={base} platform={platform} kind={kind} />
				<Recent id={platform.id} />
				<Hint>记忆、内容和功能都用“{siteName(place.site)}”的。</Hint>
				<Remove path={path} name={place.name} />
			</Column>
		</>
	);
}

/** 别人在 Telegram 上看到的资料卡 */
function Looks({ place, platform, onFollow }: Omit<Props, "kind"> & { onFollow: (on: boolean) => unknown }) {
	const { bot } = platform.status;
	const follow = platform.profile === "on";
	const [name, avatar] = follow || !bot ? [place.robot.name, place.robot.avatar] : [bot.name, bot.avatar];
	return (
		<Card
			dotted
			tape
			title="在 Telegram 上的样子"
			help={
				<>
					<p>名字、头像和简介可以跟着机器人，换了机器人，这里几秒内跟着换。</p>
					<p>用户名是建的时候定的，改不了。</p>
				</>
			}
		>
			<div className="overflow-hidden rounded-[26px] bg-paper">
				<div className="h-14.5 bg-[#8fcdff]" />
				<div className="flex flex-col items-center px-4.5 pb-4 text-center">
					<Face src={avatar} name={name} className="-mt-9.5 mb-1.5 size-19" />
					<span className="wrap-anywhere font-cute text-[21px]/7">{name}</span>
					{bot && <span className="text-mut text-sm">@{bot.username}</span>}
					{bot?.about && <p className="wrap-anywhere mt-2 text-sm/relaxed">{bot.about}</p>}
				</div>
			</div>
			{follow && bot?.problem && <Problem>{`还没有换成功，过一会儿会再试：${served(bot.problem)}`}</Problem>}
			<Check label="资料跟着机器人" value={follow} onChange={onFollow} />
		</Card>
	);
}

/** 先显示几条，插件多时后面的卡片不会被挤到很远 */
const SHOWN = 8;
/** Telegram 只接受这样的命令名 */
const LISTABLE = /^[a-z0-9_]{1,32}$/;

function Menu({
	path,
	own,
	hidden,
	onHide,
}: {
	path: string;
	own?: boolean;
	hidden: string[];
	onHide: (hidden: string[]) => unknown;
}) {
	const language = useLanguage();
	const commands = useData<{ commands: MenuCommand[] }>(path).commands.filter((c) => LISTABLE.test(c.name));
	const [all, setAll] = useState(false);
	const rest = commands.length - SHOWN;
	return (
		<Card
			tone="off"
			title="输入 / 时的菜单"
			help={
				<>
					<p>装了、停了插件会自动更新。</p>
					<p>关掉的只是不显示，命令照样能用。</p>
				</>
			}
		>
			{own ? (
				<>
					<Hint>你在 BotFather 自己写过菜单，这里不去改它。</Hint>
					<Button confirm="换成这里的菜单？你在 BotFather 写的那份会删掉。" onClick={() => change("DELETE", path)}>
						换成这里的菜单
					</Button>
				</>
			) : (
				<>
					<ul className="flex flex-col gap-1">
						{(all || rest < 2 ? commands : commands.slice(0, SHOWN)).map((c) => (
							<li key={c.name} className="flex min-h-13 items-center gap-2.5">
								<span className="min-w-0 flex-1">
									<span className="block truncate font-cute text-[17px]/6">/{c.name}</span>
									<span className="flex text-mut text-sm">
										<span className="truncate">{said(language, c.description, c.locales).replace(/[。.]$/, "")}</span>
										<span className="max-w-1/2 shrink-0 truncate">{`，${c.source || "自带"}`}</span>
									</span>
								</span>
								<Toggle
									aria-label={`在菜单里显示 /${c.name}`}
									value={!hidden.includes(c.name)}
									onChange={(on) => onHide(on ? hidden.filter((name) => name !== c.name) : [...hidden, c.name])}
								/>
							</li>
						))}
					</ul>
					{rest > 1 && (
						<Button kind="plain" className="-my-2 self-start" onClick={() => setAll(!all)}>
							{all ? "收起" : `还有 ${rest} 条`}
						</Button>
					)}
				</>
			)}
		</Card>
	);
}

/** 令牌、接口地址和后台里的名称 */
function Connection({ path, base, platform, kind }: Omit<Props, "place"> & { path: string; base: string }) {
	const [draft, setDraft] = useState<PlatformAccount | null>(null);
	return (
		<>
			<Card
				tone="off"
				title="令牌"
				hint="泄露了就换一把，旧的马上失效"
				actions={<Button onClick={() => setDraft(accountOf(platform))}>更换</Button>}
			/>
			{draft && (
				<Dialog
					title="连接"
					onClose={() => setDraft(null)}
					onSave={() => change("PUT", base, { ...accountOf(platform), name: draft.name, config: draft.config })}
				>
					<Name kind={kind} value={draft} onChange={setDraft} />
					{platform.managed ? (
						<div className="flex flex-col items-start gap-2">
							<Hint>它是由另一个机器人代建的，可以直接换，不用去 BotFather。</Hint>
							<Button
								icon="key"
								confirm="换一把令牌？旧的马上失效。"
								onClick={async () => {
									await change("POST", `${path}/token`);
									setDraft(null);
								}}
							>
								换一把令牌
							</Button>
						</div>
					) : (
						<Hint>在 Telegram 里给 @BotFather 发送 /revoke，选中这个机器人，把新的令牌贴到下面。</Hint>
					)}
					<Credentials kind={kind} value={draft} onChange={setDraft} />
				</Dialog>
			)}
		</>
	);
}
