import {
	createHashHistory,
	createRootRoute,
	createRoute,
	createRouter,
	Navigate,
	redirect,
	useRouter,
} from "@tanstack/react-router";
import type { ComponentType } from "react";
import { ConnectionsPage } from "#admin/pages/connections/ui/ConnectionsPage.tsx";
import { MaintenancePage } from "#admin/pages/maintenance/ui/MaintenancePage.tsx";
import { ModelsPage } from "#admin/pages/models/ui/ModelsPage.tsx";
import { PersonasPage } from "#admin/pages/personas/ui/PersonasPage.tsx";
import { PluginsPage } from "#admin/pages/plugins/ui/PluginsPage.tsx";
import { SitePage, tabNeeds } from "#admin/pages/site/ui/SitePage.tsx";
import { SitesPage } from "#admin/pages/sites/ui/SitesPage.tsx";
import { SongsPage } from "#admin/pages/songs/ui/SongsPage.tsx";
import { StickersPage } from "#admin/pages/stickers/ui/StickersPage.tsx";
import { USAGE } from "#admin/pages/usage/model/types.ts";
import { UsagePage } from "#admin/pages/usage/ui/UsagePage.tsx";
import { VoicesPage } from "#admin/pages/voices/ui/VoicesPage.tsx";
import { prepare, refresh } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Empty, Loading, Skeleton } from "#admin/shared/ui/display.tsx";
import { Page } from "#admin/shared/ui/page.tsx";
import { Layout, PAGES } from "./Layout.tsx";

const Pending = () => (
	<main className="flex min-w-0 flex-1 flex-col gap-6 max-md:m-2.5 max-md:mb-32 max-md:rounded-[34px] max-md:bg-card max-md:p-4 md:my-4 md:mr-4 md:overflow-hidden md:rounded-[38px] md:bg-card md:px-8 md:pt-6.5">
		<div className="flex justify-between">
			<Skeleton className="h-11 w-40 rounded-2xl" />
			<Skeleton className="h-11 w-28 rounded-2xl" />
		</div>
		<Loading tall />
	</main>
);

/** 页面读取失败时显示，重试成功后回到原来的页面 */
function Failed({ reset }: { reset: () => void }) {
	useLanguage();
	const router = useRouter();
	return (
		<Page title="没有读到">
			<Empty>
				<p className="mb-4">可能是网络断了，或者服务正在重启。</p>
				<Button
					kind="primary"
					onClick={async () => {
						await refresh();
						await router.invalidate();
						reset();
					}}
				>
					再试一次
				</Button>
			</Empty>
		</Page>
	);
}

const root = createRootRoute({ component: Layout, notFoundComponent: () => <Navigate to="/sites" replace /> });

/** 路由只在地址变化时重新显示页面，换语言要另外通知 */
const localized = (Shown: ComponentType) => () => {
	useLanguage();
	return <Shown />;
};

/** 登记一个页面。data 是它需要的数据，点击之前就开始读取 */
const page = <const P extends string>(path: P, component: ComponentType, ...data: string[]) =>
	createRoute({
		getParentRoute: () => root,
		path,
		component: localized(component),
		loader: async () => void (await prepare(data)),
	});

const routeTree = root.addChildren([
	createRoute({
		getParentRoute: () => root,
		path: "/",
		beforeLoad: () => {
			throw redirect({ to: "/sites", replace: true });
		},
	}),
	page("/sites", SitesPage, "sites", "models"),
	createRoute({
		getParentRoute: () => root,
		path: "/sites/$site/{-$tab}",
		component: localized(SitePage),
		loader: async ({ params }) => {
			// 栏目有自己的占位，不用等它，标题和其他栏目一直在
			void prepare(tabNeeds(params.site, params.tab));
			await prepare(["sites"]);
		},
	}),
	page("/models", ModelsPage, "models", "connections"),
	page("/personas", PersonasPage, "personas", "sites", "models", "stickers"),
	page("/stickers", StickersPage, "stickers"),
	page("/voices", VoicesPage, "voices", "models"),
	page("/songs", SongsPage, "songs", "personas", "covers"),
	page("/connections", ConnectionsPage, "connections", "sites", "files"),
	page("/plugins", PluginsPage, "plugins", "sites"),
	page("/usage", UsagePage, USAGE),
	page("/maintenance", MaintenancePage, "logs", "status"),
]);

/** 后台嵌在任意路径下，也没有服务端路由，因此页面地址写在 # 之后 */
export function makeRouter() {
	// 旧地址没有斜杠，例如 #sites
	if (/^#[^/]/.test(location.hash)) history.replaceState(null, "", `#/${location.hash.slice(1)}`);
	const router = createRouter({
		routeTree,
		history: createHashHistory(),
		scrollRestoration: true,
		defaultPreload: "intent",
		// 是否需要重新读取由查询缓存决定
		defaultPreloadStaleTime: 0,
		// 很快就能读完时留在原来的页面，不闪一下占位
		defaultPendingMs: 400,
		defaultPendingComponent: Pending,
		defaultErrorComponent: Failed,
	});
	// 第一页显示后，趁空闲把其他页面也读好，点过去时直接显示
	const stop = router.subscribe("onRendered", () => {
		stop();
		setTimeout(async () => {
			for (const { to } of PAGES) await router.preloadRoute({ to }).catch(() => undefined);
		}, 1_000);
	});
	return router;
}

declare module "@tanstack/react-router" {
	interface Register {
		router: ReturnType<typeof makeRouter>;
	}
}
