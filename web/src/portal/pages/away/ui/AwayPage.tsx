import { useState } from "react";
import { Glyph } from "#admin/shared/tree/glyph.tsx";
import { Button, ButtonAway } from "#admin/shared/ui/button.tsx";
import { Back, Notice } from "#portal/shared/Bar.tsx";
import { embedded, go, returning } from "#portal/shared/location.ts";
import { type App, type Me, useTitle } from "#portal/shared/me.ts";
import { home } from "#portal/shared/session.ts";
import { telegramLaunch } from "#portal/shared/telegram.ts";

function requestClose() {
	if (window.parent === window) return;
	try {
		window.parent.postMessage({ type: "mofubot:portal:close" }, "*");
	} catch {
		// 宿主不可达时忽略
	}
}

/** 没有登录，或者会话过期了 */
export function SignedOut({ hash }: { hash: string }) {
	const [from] = useState(home.get);
	const inEmbed = embedded();
	return (
		<Notice title="要重新打开一下">
			<p className="text-mut">登录只在一段时间内有效。从网站的聊天窗口，或者聊天软件里给你的链接重新打开就行。</p>
			{inEmbed ? (
				<Button kind="primary" onClick={requestClose}>
					关闭
				</Button>
			) : (
				!telegramLaunch() &&
				from && (
					<ButtonAway kind="primary" target="_self" href={returning(from.url, hash)}>
						{`回到 ${from.name}`}
					</ButtonAway>
				)
			)}
		</Notice>
	);
}

/** 登录了，但读不到，例如已经不在聊天室里 */
export const Stuck = ({ text, onRetry }: { text: string; onRetry: () => unknown }) => (
	<Notice title="现在打不开">
		<p className="wrap-anywhere text-mut">{text}</p>
		<Button icon="refresh" onClick={onRetry}>
			再试一次
		</Button>
	</Notice>
);

/** 地址里没有写哪个应用，或者那个应用已经没有了。列出现在能打开的 */
export function Apps({ me, missing }: { me: Me; missing: boolean }) {
	const inEmbed = embedded();
	return (
		<Notice title={missing ? "这个应用收起来了" : `${me.robot.name} 的应用`} name={me.robot.name}>
			{missing && <p className="text-mut">它可能停用了，或者没有开放给你。</p>}
			{me.apps.length > 0 ? (
				<ul className="grid w-full grid-cols-3 gap-1 sm:grid-cols-4">
					{me.apps.map((app) => (
						<li key={`${app.plugin}/${app.id}`}>
							<Item app={app} room={me.room?.id} />
						</li>
					))}
				</ul>
			) : (
				!missing && <p className="text-mut">现在还没有能打开的应用。</p>
			)}
			{!inEmbed && <Back me={me} />}
		</Notice>
	);
}

function Item({ app, room }: { app: App; room?: string }) {
	const title = useTitle(app);
	return (
		<button
			type="button"
			onClick={() =>
				go({ plugin: app.plugin, ui: app.id, room: app.audience === "room" ? room : undefined, route: { path: "/", query: {} } })
			}
			className="flex w-full flex-col items-center gap-1.5 rounded-3xl px-1 py-3 transition-colors hover:bg-off"
		>
			<Glyph name={app.icon || "plugin"} size={52} className="wiggle" />
			<span className="line-clamp-2 font-cute text-base/5">{title}</span>
		</button>
	);
}
