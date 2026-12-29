import { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import { Unauthorized } from "#admin/shared/api/client.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { Loading } from "#admin/shared/ui/display.tsx";
import { Overlays, onExpired, report } from "#admin/shared/ui/feedback.tsx";
import { AppPage } from "#portal/pages/app/ui/AppPage.tsx";
import { Apps, SignedOut, Stuck } from "#portal/pages/away/ui/AwayPage.tsx";
import { arrival, embedded, initialTheme, spotOf, useHash } from "#portal/shared/location.ts";
import { embedOriginOf, type Me, useMe } from "#portal/shared/me.ts";
import { exchange, token } from "#portal/shared/session.ts";
import { telegramReady } from "#portal/shared/telegram.ts";
import "@fontsource-variable/fredoka/index.css";
import "@fontsource-variable/nunito/index.css";
import "@fontsource/zcool-kuaile/index.css";
import "./style.css";

function applyScheme(theme: string) {
	document.documentElement.style.colorScheme = theme === "light" || theme === "dark" ? theme : "";
	dispatchEvent(new Event("mofubot:theme"));
}

/** 通知外层宿主容器画面已经准备好 */
function notifyReady(targetOrigin: string) {
	if (!embedded() || window.parent === window) return;
	try {
		window.parent.postMessage({ type: "mofubot:portal:ready" }, targetOrigin);
	} catch {
		// 宿主关闭或不可达时忽略
	}
}

let entering: AbortController | undefined;

/** 登录码只能用一次，马上从地址里去掉 */
async function enter(found = arrival(location.hash)) {
	if (!found) return;
	entering?.abort();
	const attempt = new AbortController();
	entering = attempt;
	token.set("");
	history.replaceState(null, "", `${location.pathname}${location.search}#${found.to}`);
	dispatchEvent(new Event("hashchange"));
	try {
		const session = await exchange(found.code, attempt.signal);
		if (!attempt.signal.aborted) token.set(session);
	} catch (error) {
		if (!attempt.signal.aborted) throw error;
	} finally {
		if (entering === attempt) entering = undefined;
	}
}

function Portal() {
	useLanguage();
	const hash = useHash();
	const [signedIn, setSignedIn] = useState(Boolean(token.get()));
	const allowedOriginsRef = useRef<string[]>([]);
	useEffect(() => {
		onExpired(() => {
			token.set("");
			setSignedIn(false);
		});
		// 已经打开的标签页又收到一个新的登录链接
		const again = () => {
			const found = arrival(location.hash);
			if (!found) return;
			setSignedIn(false);
			void enter(found).then(() => setSignedIn(Boolean(token.get())), report);
		};
		const onMessage = (e: MessageEvent) => {
			if (!embedded() || e.source !== window.parent) return;
			const allowed = allowedOriginsRef.current;
			if (allowed.length === 0 || !allowed.includes(e.origin)) return;
			if (e.data?.type === "mofubot:portal:theme" && typeof e.data.theme === "string") {
				applyScheme(e.data.theme);
			}
		};
		addEventListener("hashchange", again);
		addEventListener("message", onMessage);
		return () => {
			removeEventListener("hashchange", again);
			removeEventListener("message", onMessage);
		};
	}, []);
	useEffect(() => {
		if (!signedIn) {
			allowedOriginsRef.current = [];
			notifyReady("*");
		}
	}, [signedIn]);
	return (
		<>
			{signedIn ? (
				<Signed
					hash={hash}
					onExpired={() => setSignedIn(false)}
					onVerified={(me) => {
						allowedOriginsRef.current = me.site.origins ?? [];
						const origin = embedOriginOf(me);
						if (origin) notifyReady(origin);
					}}
				/>
			) : (
				<SignedOut hash={hash} />
			)}
			<Overlays />
		</>
	);
}

function Signed({ hash, onExpired, onVerified }: { hash: string; onExpired: () => void; onVerified: (me: Me) => void }) {
	const spot = spotOf(hash);
	const { me, failure, load } = useMe(spot?.room);
	const expired = failure instanceof Unauthorized;
	const inEmbed = embedded();
	const wantSite = inEmbed ? new URLSearchParams(location.search).get("site") : null;
	const siteMismatch = Boolean(inEmbed && me && (!wantSite || me.site.id !== wantSite));
	const verifiedRef = useRef(onVerified);
	verifiedRef.current = onVerified;
	useEffect(() => {
		if (!expired) return;
		token.set("");
		onExpired();
	}, [expired, onExpired]);
	useEffect(() => {
		if (me && !siteMismatch) verifiedRef.current(me);
		else if (failure || siteMismatch) notifyReady("*");
	}, [me, failure, siteMismatch]);
	if (expired) return null;
	if (failure) return <Stuck text={failure.message} onRetry={load} />;
	if (!me)
		return (
			<main className="mx-auto max-w-[1560px] px-4.5 pt-24 lg:px-11">
				<Loading rows={3} />
			</main>
		);
	if (siteMismatch) return <SignedOut hash={hash} />;
	const app = me.apps.find(
		(a) => a.plugin === spot?.plugin && a.id === spot.ui && (a.audience === "room") === (spot.room !== undefined),
	);
	if (!app || !spot) return <Apps me={me} missing={Boolean(spot)} />;
	return <AppPage key={`${app.plugin}/${app.id}~${spot.room ?? ""}`} me={me} app={app} spot={spot} />;
}

export function start() {
	history.scrollRestoration = "manual";
	document.title = "MofuBot";
	if (embedded()) {
		const theme = initialTheme();
		if (theme) applyScheme(theme);
	}
	const show = () => {
		createRoot(document.getElementById("app") as HTMLElement).render(<Portal />);
		telegramReady();
	};
	enter().then(show, (error) => {
		show();
		setTimeout(() => report(error)); // 提示要等界面出现后才能显示
	});
}
