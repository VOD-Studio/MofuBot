import {
	createHashHistory,
	createRootRoute,
	createRoute,
	createRouter,
	Navigate,
	type RouteComponent,
	redirect,
	useRouter,
} from "@tanstack/react-router";
import { ConnectionsPage } from "#admin/pages/connections/ui/ConnectionsPage.tsx";
import { MaintenancePage } from "#admin/pages/maintenance/ui/MaintenancePage.tsx";
import { ModelsPage } from "#admin/pages/models/ui/ModelsPage.tsx";
import { PersonasPage } from "#admin/pages/personas/ui/PersonasPage.tsx";
import { PluginsPage } from "#admin/pages/plugins/ui/PluginsPage.tsx";
import { SitePage } from "#admin/pages/site/ui/SitePage.tsx";
import { SitesPage } from "#admin/pages/sites/ui/SitesPage.tsx";
import { SongsPage } from "#admin/pages/songs/ui/SongsPage.tsx";
import { StickersPage } from "#admin/pages/stickers/ui/StickersPage.tsx";
import { USAGE } from "#admin/pages/usage/model/types.ts";
import { UsagePage } from "#admin/pages/usage/ui/UsagePage.tsx";
import { VoicesPage } from "#admin/pages/voices/ui/VoicesPage.tsx";
import { queryClient, read, refresh } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Empty, Loading, Skeleton } from "#admin/shared/ui/display.tsx";
import { Page } from "#admin/shared/ui/page.tsx";
import { Layout } from "./Layout.tsx";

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

/** 登记一个页面。data 是它需要的数据，点击之前就开始读取 */
const page = <const P extends string>(path: P, component: RouteComponent, ...data: string[]) =>
	createRoute({
		getParentRoute: () => root,
		path,
		component,
		loader: () => Promise.all(data.map((path) => queryClient.prefetchQuery(read(path)))).then(() => undefined),
	});

const routeTree = root.addChildren([
	createRoute({
		getParentRoute: () => root,
		path: "/",
		beforeLoad: () => {
			throw redirect({ to: "/sites", replace: true });
		},
	}),
	page("/sites", SitesPage, "sites"),
	page("/sites/$site/{-$tab}", SitePage, "sites"),
	page("/models", ModelsPage, "models", "connections"),
	page("/personas", PersonasPage, "personas", "sites"),
	page("/stickers", StickersPage, "stickers"),
	page("/voices", VoicesPage, "voices", "models"),
	page("/songs", SongsPage, "songs", "personas"),
	page("/connections", ConnectionsPage, "connections", "sites"),
	page("/plugins", PluginsPage, "plugins", "sites"),
	page("/usage", UsagePage, USAGE),
	page("/maintenance", MaintenancePage, "logs", "status"),
]);

/** 后台嵌在任意路径下，也没有服务端路由，因此页面地址写在 # 之后 */
export function makeRouter() {
	// 旧地址没有斜杠，例如 #sites
	if (/^#[^/]/.test(location.hash)) history.replaceState(null, "", `#/${location.hash.slice(1)}`);
	return createRouter({
		routeTree,
		history: createHashHistory(),
		scrollRestoration: true,
		defaultPreload: "intent",
		// 是否需要重新读取由查询缓存决定
		defaultPreloadStaleTime: 0,
		defaultPendingMs: 180,
		defaultPendingComponent: Pending,
		defaultErrorComponent: Failed,
	});
}

declare module "@tanstack/react-router" {
	interface Register {
		router: ReturnType<typeof makeRouter>;
	}
}
