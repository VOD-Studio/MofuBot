import {
	createHashHistory,
	createRootRoute,
	createRoute,
	createRouter,
	lazyRouteComponent,
	Navigate,
	redirect,
	useRouter,
} from "@tanstack/react-router";
import type { FunctionComponent } from "react";
import { tabNeeds } from "#admin/pages/site/model/tabs.ts";
import { USAGE } from "#admin/pages/usage/model/types.ts";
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

type Load = () => Promise<FunctionComponent>;
/** 打开时才下载的页面。路由只在地址变化时重新显示它，换语言要另外通知 */
function localized(load: Load) {
	const Shown = lazyRouteComponent(async () => ({ default: await load() }));
	const Localized = () => {
		useLanguage();
		return <Shown />;
	};
	// 路由靠它提前下载，和数据一起等
	return Object.assign(Localized, { preload: Shown.preload });
}

/** 登记一个页面。data 是它需要的数据，点击之前就开始读取 */
const page = <const P extends string>(path: P, load: Load, ...data: string[]) =>
	createRoute({
		getParentRoute: () => root,
		path,
		component: localized(load),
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
	page("/sites", () => import("#admin/pages/sites/ui/SitesPage.tsx").then((m) => m.SitesPage), "sites", "models"),
	createRoute({
		getParentRoute: () => root,
		path: "/sites/$site/{-$tab}",
		component: localized(() => import("#admin/pages/site/ui/SitePage.tsx").then((m) => m.SitePage)),
		loader: async ({ params }) => {
			// 栏目有自己的占位，不用等它，标题和其他栏目一直在
			void prepare(tabNeeds(params.site, params.tab));
			await prepare(["sites"]);
		},
	}),
	page("/models", () => import("#admin/pages/models/ui/ModelsPage.tsx").then((m) => m.ModelsPage), "models", "connections"),
	page(
		"/personas",
		() => import("#admin/pages/personas/ui/PersonasPage.tsx").then((m) => m.PersonasPage),
		"personas",
		"sites",
		"models",
		"stickers",
	),
	page("/stickers", () => import("#admin/pages/stickers/ui/StickersPage.tsx").then((m) => m.StickersPage), "stickers"),
	page("/voices", () => import("#admin/pages/voices/ui/VoicesPage.tsx").then((m) => m.VoicesPage), "voices", "models"),
	page("/songs", () => import("#admin/pages/songs/ui/SongsPage.tsx").then((m) => m.SongsPage), "songs", "personas", "covers"),
	page(
		"/connections",
		() => import("#admin/pages/connections/ui/ConnectionsPage.tsx").then((m) => m.ConnectionsPage),
		"connections",
		"sites",
		"files",
	),
	page("/plugins", () => import("#admin/pages/plugins/ui/PluginsPage.tsx").then((m) => m.PluginsPage), "plugins", "sites"),
	page("/usage", () => import("#admin/pages/usage/ui/UsagePage.tsx").then((m) => m.UsagePage), USAGE),
	page(
		"/maintenance",
		() => import("#admin/pages/maintenance/ui/MaintenancePage.tsx").then((m) => m.MaintenancePage),
		"logs",
		"status",
	),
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
