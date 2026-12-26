import { QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { Login } from "#admin/pages/login/ui/LoginPage.tsx";
import { signIn, token } from "#admin/shared/api/client.ts";
import { queryClient } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { Overlays, onExpired, report } from "#admin/shared/ui/feedback.tsx";
import { makeRouter } from "./router.tsx";
import "@fontsource-variable/fredoka/index.css";
import "@fontsource-variable/nunito/index.css";
import "@fontsource/zcool-kuaile/index.css";
import "./style.css";

function App() {
	useLanguage();
	const [router] = useState(makeRouter);
	const [signedIn, setSignedIn] = useState(Boolean(token.get()));
	useEffect(
		() =>
			onExpired(() => {
				token.set("");
				queryClient.clear();
				setSignedIn(false);
			}),
		[],
	);
	return (
		<QueryClientProvider client={queryClient}>
			{signedIn ? <RouterProvider router={router} /> : <Login done={() => setSignedIn(true)} />}
			<Overlays />
		</QueryClientProvider>
	);
}

export function start() {
	const show = () => createRoot(document.getElementById("app") as HTMLElement).render(<App />);
	signIn().then(show, (error) => {
		show();
		setTimeout(() => report(error)); // 提示要等界面出现后才能显示
	});
}
