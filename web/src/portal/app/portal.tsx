import { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { Unauthorized } from "#admin/shared/api/client.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { Loading } from "#admin/shared/ui/display.tsx";
import { Overlays, onExpired, report } from "#admin/shared/ui/feedback.tsx";
import { AppPage } from "#portal/pages/app/ui/AppPage.tsx";
import { Apps, SignedOut, Stuck } from "#portal/pages/away/ui/AwayPage.tsx";
import { arrival, spotOf, useHash } from "#portal/shared/location.ts";
import { useMe } from "#portal/shared/me.ts";
import { exchange, token } from "#portal/shared/session.ts";
import "@fontsource-variable/fredoka/index.css";
import "@fontsource-variable/nunito/index.css";
import "@fontsource/zcool-kuaile/index.css";
import "./style.css";

/** 登录码只能用一次，马上从地址里去掉 */
async function enter() {
	const found = arrival(location.hash);
	if (!found) return;
	history.replaceState(null, "", `#${found.to}`);
	dispatchEvent(new Event("hashchange"));
	await exchange(found.code);
}

function Portal() {
	useLanguage();
	const hash = useHash();
	const [signedIn, setSignedIn] = useState(Boolean(token.get()));
	useEffect(() => {
		onExpired(() => {
			token.set("");
			setSignedIn(false);
		});
		// 已经打开的标签页又收到一个新的登录链接
		const again = () => {
			if (arrival(location.hash)) enter().then(() => location.reload(), report);
		};
		addEventListener("hashchange", again);
		return () => removeEventListener("hashchange", again);
	}, []);
	return (
		<>
			{signedIn ? <Signed hash={hash} onExpired={() => setSignedIn(false)} /> : <SignedOut hash={hash} />}
			<Overlays />
		</>
	);
}

function Signed({ hash, onExpired }: { hash: string; onExpired: () => void }) {
	const spot = spotOf(hash);
	const { me, failure, load } = useMe(spot?.room);
	const expired = failure instanceof Unauthorized;
	useEffect(() => {
		if (!expired) return;
		token.set("");
		onExpired();
	}, [expired, onExpired]);
	if (expired) return null;
	if (failure) return <Stuck text={failure.message} onRetry={load} />;
	if (!me)
		return (
			<main className="mx-auto max-w-[1560px] px-4.5 pt-24 lg:px-11">
				<Loading rows={3} />
			</main>
		);
	const app = me.apps.find(
		(a) => a.plugin === spot?.plugin && a.id === spot.ui && (a.audience === "room") === (spot.room !== undefined),
	);
	if (!app || !spot) return <Apps me={me} missing={Boolean(spot)} />;
	return <AppPage key={`${app.plugin}/${app.id}~${spot.room ?? ""}`} me={me} app={app} spot={spot} />;
}

export function start() {
	history.scrollRestoration = "manual";
	document.title = "MofuBot";
	const show = () => createRoot(document.getElementById("app") as HTMLElement).render(<Portal />);
	enter().then(show, (error) => {
		show();
		setTimeout(() => report(error)); // 提示要等界面出现后才能显示
	});
}
