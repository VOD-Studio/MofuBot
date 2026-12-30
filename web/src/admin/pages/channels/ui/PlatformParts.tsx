import { useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import type { Place } from "#admin/entities/place/model/usePlaces.ts";
import { accountOf } from "#admin/entities/platform/lib/platform.ts";
import type { Platform, PlatformKind } from "#admin/entities/platform/model/types.ts";
import type { LogEntry } from "#admin/entities/service/model/types.ts";
import { siteName } from "#admin/entities/site/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { change, refresh, useData } from "#admin/shared/api/query.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { useAction } from "#admin/shared/ui/action.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { Hint, Problem } from "#admin/shared/ui/display.tsx";
import { Field, Text } from "#admin/shared/ui/field.tsx";
import { Die } from "#admin/shared/ui/icon.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { when } from "#common/format.ts";

/** 连不上时说明原因。令牌或密钥失效的话，在这里换一把就重新连接 */
export function Reconnect({
	path,
	platform,
	kind,
	error,
}: {
	path: string;
	platform: Platform;
	kind: PlatformKind;
	error: string;
}) {
	const [value, setValue] = useState("");
	const [state, run] = useAction();
	const secret = kind.fields.find((f) => f.secret);
	return (
		<Card tone="pink" tape title="没连上">
			<Problem>{error}</Problem>
			{secret && (
				<form
					className="flex flex-col gap-3.5"
					onSubmit={(e) => {
						e.preventDefault();
						void run(async () => {
							await change("PUT", path, { ...accountOf(platform), config: { ...platform.config, [secret.id]: value } });
							setValue("");
						});
					}}
				>
					<Field label={`换一个${secret.label}`} help="失效或者重置过时，把新的粘贴到这里。">
						<Text required type="password" value={value} onChange={setValue} />
					</Field>
					<Button type="submit" kind="primary" state={state}>
						重新连接
					</Button>
				</form>
			)}
		</Card>
	);
}

/** 最近几次连上和断开 */
export function Recent({ id }: { id: string }) {
	const { entries } = useData<{ entries: LogEntry[] }>(`logs?account=${id}&limit=5`, () => 10_000);
	if (entries.length === 0) return null;
	return (
		<Card title="最近的连接">
			<ul className="flex flex-col gap-1.5 text-mut text-sm">
				{entries.map((e) => (
					<li key={e.at} className="wrap-anywhere">
						{when(e.at)} {e.level === "info" ? "连上了" : "断开了"}
						{e.about?.error && ` · ${served(e.about.error)}`}
					</li>
				))}
			</ul>
		</Card>
	);
}

/** 绑定了网站账号的人。还没有接上网站时没有账号可绑，不显示 */
export function Links({ path, platform, place }: { path: string; platform: Platform; place: Place }) {
	const { name: site, link_url: page } = place.site.hello;
	const { links } = platform;
	if (!site && links.length === 0) return null;
	const how = page
		? `不用你操作，他们私聊它发 /bind，或在${site}的绑定页里挑 ${place.type} 就行。`
		: `不用你操作，他们在${site}私聊它发 /bind 拿验证码，再到 ${place.type} 发给它。`;
	return (
		<Card
			tone="off"
			title={`绑定了${siteName(place.site)}`}
			help={
				<>
					<p>{`他们把 ${place.type} 绑到了自己的${siteName(place.site)}账号。私聊时，它会想起他们在网站上说过的事，跟网站上是哪个机器人接待无关；在群里不用。`}</p>
					{platform.direct !== "none" && site && <p className="mt-2">{how}</p>}
				</>
			}
		>
			{links.length === 0 && <Hint>还没有人绑定。</Hint>}
			<ul className="flex flex-col gap-3">
				{links.map((l) => (
					<li key={l.person} className="flex items-center gap-3">
						<Die name={l.owner_name || l.name || l.person} round size={40} />
						<span className="min-w-0 flex-1">
							<span className="block truncate">{l.owner_name || `网站用户 ${l.owner.replace(/^user:/, "")}`}</span>
							<span className="block truncate text-mut text-sm">
								{`${place.type} 上是 ${l.handle ? `@${l.handle}` : l.name || l.person}，${when(l.created_at)}`}
							</span>
						</span>
						<Mini
							icon="close"
							label={`解除 ${l.owner_name || l.name || l.person} 的绑定`}
							confirm={`解除“${l.owner_name || l.name || l.person}”的绑定？`}
							onClick={() => change("DELETE", `${path}?person=${encodeURIComponent(l.person)}`)}
						/>
					</li>
				))}
			</ul>
		</Card>
	);
}

export function Remove({ path, name }: { path: string; name: string }) {
	const navigate = useNavigate();
	return (
		<Button
			kind="danger"
			icon="trash"
			confirm={`删除“${name}”？它在那里的聊天记录和记忆会一起删除。`}
			onClick={async () => {
				await api("DELETE", path);
				await navigate({ to: "/channels", replace: true });
				await refresh("platforms", "sites", "personas");
			}}
		>
			删除这个地方
		</Button>
	);
}
